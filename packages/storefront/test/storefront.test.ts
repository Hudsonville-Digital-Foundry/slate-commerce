import { createElement } from 'react';
import { renderToString } from 'react-dom/server';
import { describe, expect, it } from 'vitest';

import {
    type Cart,
    createCart,
    createClient,
    copyName,
    findVariant,
    formatMoney,
    type Product,
    SlateError,
    splitCopies,
    srcset,
    mediaOf,
    planPrice,
} from '../src/index.js';
import { useCart } from '../src/react.js';

/** Stands in for Slate, with carts that only know what tests look at. */
function fakeSlate() {
    const carts = new Map<string, { quantity: number; completed: boolean }>();
    const calls: string[] = [];

    const send: typeof fetch = async (input, init) => {
        const path = (input as string).replace('https://shop.test/api/storefront', '');
        calls.push(`${init?.method} ${path}`);
        await new Promise((resolve) => setTimeout(resolve, 1));

        const answer = (status: number, body: unknown) => new Response(JSON.stringify(body), { status });

        if (path === '/carts') {
            const token = `cart-${carts.size + 1}`;
            carts.set(token, { quantity: 0, completed: false });

            return answer(201, { token, lines: [], completed: false });
        }

        const token = path.split('/')[2] ?? '';
        const cart = carts.get(token);

        if (!cart) {
            return answer(404, { message: 'Not found' });
        }

        if (init?.method !== 'GET') {
            const { variant_id: variant, quantity } = JSON.parse(init?.body as string) as Record<string, number>;

            if (cart.completed) {
                return answer(422, { message: 'Ordered', errors: { cart: ['This cart was ordered.'] } });
            }

            if (variant === 13) {
                return answer(422, { message: "This product isn't for sale.", errors: { variant_id: ['No.'] } });
            }

            cart.quantity = (init?.method === 'POST' ? cart.quantity : 0) + (quantity ?? 0);
        }

        return answer(200, { token, completed: cart.completed, lines: [{ quantity: cart.quantity }] });
    };

    return { carts, calls, client: createClient({ url: 'https://shop.test/', fetch: send }) };
}

function memory() {
    const values = new Map<string, string>();

    return {
        values,
        getItem: (key: string) => values.get(key) ?? null,
        setItem: (key: string, value: string) => void values.set(key, value),
        removeItem: (key: string) => void values.delete(key),
    };
}

const quantity = (cart: Cart | null) => cart?.lines[0]?.quantity;

describe('the client', () => {
    it('reads the whole blog', async () => {
        const asked: string[] = [];
        const client = createClient({
            fetch: async (input) => {
                const { pathname, searchParams } = new URL(input as string, 'https://shop.test');
                asked.push(pathname);
                const page = Number(searchParams.get('page'));

                return Response.json({ data: [`${searchParams.get('tag')} ${page}`], meta: { page, last_page: 2 } });
            },
        });

        expect(await client.posts.all({ tag: 'News' })).toEqual(['News 1', 'News 2']);
        await client.pages.list();
        expect(asked).toEqual(['/api/storefront/posts', '/api/storefront/posts', '/api/storefront/pages']);
    });

    it('finds redirects', async () => {
        const client = createClient({
            fetch: async (input) => {
                const path = new URL(input as string, 'https://shop.test').searchParams.get('path');
                const status = path === '/old?a=1&b=2' ? 200 : path === '/unknown' ? 404 : 500;

                return new Response(JSON.stringify(status === 200 ? { to: '/new' } : { message: 'No' }), { status });
            },
        });

        expect(await client.redirects.find('/old?a=1&b=2')).toBe('/new');
        expect(await client.redirects.find('/unknown')).toBeNull();
        await expect(client.redirects.find('/broken')).rejects.toMatchObject({ status: 500 });
    });

    it('explains what went wrong', async () => {
        const { client } = fakeSlate();

        await expect(client.carts.get('nope')).rejects.toMatchObject({ name: 'SlateError', status: 404 });
        await expect(client.carts.get('nope')).rejects.toBeInstanceOf(SlateError);
    });

    it('subscribes to a plan, and only mentions one when there is one', async () => {
        const bodies: unknown[] = [];
        const client = createClient({
            fetch: async (_, init) => {
                bodies.push(JSON.parse(init?.body as string));

                return Response.json({});
            },
        });

        await client.carts.add('t', 9, 1, [], 2);
        await client.carts.setQuantity('t', 9, 3);
        expect(bodies).toEqual([
            { variant_id: 9, quantity: 1, properties: [], plan_id: 2 },
            { variant_id: 9, quantity: 3, properties: [] },
        ]);
        expect(planPrice(1995, { percent_off: 1000 })).toBe(1795);
        expect(planPrice(1995)).toBe(1995);
    });

    it('asks for a preview only when it has the link for one', async () => {
        const urls: string[] = [];
        const client = createClient({
            fetch: async (input) => {
                urls.push(input as string);

                return Response.json({});
            },
        });

        await client.products.get('mug');
        await client.products.get('mug', { preview: undefined });
        await client.products.get('mug', { preview: 'a+b=' });
        expect(urls).toEqual([
            '/api/storefront/products/mug',
            '/api/storefront/products/mug',
            '/api/storefront/products/mug?preview=a%2Bb%3D',
        ]);
    });

    it('reads every page and leaves empty filters out', async () => {
        const urls: string[] = [];
        const client = createClient({
            fetch: async (input) => {
                urls.push(input as string);

                return Response.json({ data: [urls.length], meta: { page: urls.length, last_page: 2 } });
            },
        });

        expect(await client.products.all({ tag: 'a b', search: '' })).toEqual([1, 2]);
        expect(urls).toEqual([
            '/api/storefront/products?tag=a+b&page=1&per_page=100',
            '/api/storefront/products?tag=a+b&page=2&per_page=100',
        ]);
    });
});

describe('the cart', () => {
    it('is created once, however fast the shopper clicks', async () => {
        const { client, calls } = fakeSlate();
        const cart = createCart(client, { storage: memory() });

        await Promise.all([cart.add(1), cart.add(1), cart.add(1, 2)]);

        expect(quantity(cart.getState().cart)).toBe(4);
        expect(cart.getState().busy).toBe(false);
        expect(calls.filter((call) => call === 'POST /carts')).toHaveLength(1);
    });

    it('comes back on the next visit', async () => {
        const { client } = fakeSlate();
        const storage = memory();
        await createCart(client, { storage }).add(1, 3);

        const cart = createCart(client, { storage });
        await cart.load();

        expect(quantity(cart.getState().cart)).toBe(3);
    });

    it('starts over after an order', async () => {
        const { client, carts } = fakeSlate();
        const storage = memory();
        const cart = createCart(client, { storage });
        await cart.add(1, 3);
        carts.get('cart-1')!.completed = true;

        await cart.add(1);
        expect(cart.getState().cart).toMatchObject({ token: 'cart-2', lines: [{ quantity: 1 }] });

        carts.get('cart-2')!.completed = true;
        await cart.load();
        expect(cart.getState().cart).toBeNull();
        expect(storage.values.size).toBe(0);
    });

    it('starts over when Slate no longer knows it', async () => {
        const { client, carts } = fakeSlate();
        const cart = createCart(client, { storage: memory() });
        await cart.add(1, 3);
        carts.delete('cart-1');

        await cart.load();
        expect(cart.getState()).toMatchObject({ cart: null, error: null });
    });

    it('keeps its lines when a change is refused', async () => {
        const { client } = fakeSlate();
        const cart = createCart(client, { storage: memory() });
        await cart.add(1);

        await expect(cart.add(13)).rejects.toThrow("This product isn't for sale.");
        expect(cart.getState().error).toBeInstanceOf(SlateError);
        expect(quantity(cart.getState().cart)).toBe(1);

        await cart.add(1);
        expect(cart.getState().error).toBeNull();
    });

    it('renders empty on a server', () => {
        const cart = createCart(fakeSlate().client, { storage: memory() });
        const Count = () => createElement('b', null, useCart(cart).cart?.lines.length ?? 0);

        expect(renderToString(createElement(Count))).toBe('<b>0</b>');
    });
});

it('writes amounts in the currency’s own decimals', () => {
    expect(formatMoney(1250, 'USD', 'en-US')).toBe('$12.50');
    expect(formatMoney(1250, 'JPY', 'en-US')).toBe('¥1,250');
});

it('finds the variant for a choice', () => {
    const product = {
        options: [{ name: 'Size', values: ['S', 'L'] }],
        variants: [
            { id: 1, option_values: ['S'] },
            { id: 2, option_values: ['L'] },
        ],
    } as unknown as Product;

    expect(findVariant(product, { Size: 'L' })?.id).toBe(2);
    expect(findVariant(product, {})).toBeUndefined();
});

describe('splitCopies', () => {
    const variant = (id: number, condition: string, available = true, grader = '') => ({
        id,
        title: `${condition} / Normal`,
        option_values: [condition, 'Normal'],
        available,
        one_of_a_kind: grader !== '',
        card: { condition: '', finish: 'Normal', grader, grade: '9', cert_number: '1' },
    });
    const card = {
        card: { name: 'Lightning Bolt' },
        options: [
            { name: 'Condition', values: ['Near Mint', 'Damaged', 'PSA 9 (1)'] },
            { name: 'Finish', values: ['Normal'] },
        ],
        variants: [variant(1, 'Near Mint'), variant(2, 'Damaged', false), variant(3, 'PSA 9 (1)', true, 'PSA')],
    } as unknown as Product;

    it('lists graded copies by themselves, and leaves out what is sold out', () => {
        const { regular, copies } = splitCopies(card);

        expect(regular.variants.map(({ id }) => id)).toEqual([1]);
        expect(regular.options.map(({ values }) => values)).toEqual([['Near Mint'], ['Normal']]);
        expect(copies.map(copyName)).toEqual(['PSA 9']);
    });

    it('leaves other products whole', () => {
        const shirt = { ...card, card: null, variants: card.variants.slice(0, 2) } as Product;

        expect(splitCopies(shirt)).toEqual({ regular: shirt, copies: [] });
    });
});

describe('srcset', () => {
    it('lists the sizes of an image, if it has any', () => {
        const sources = [
            { url: 'https://cdn.test/a-200.webp', width: 200 },
            { url: 'https://cdn.test/a-400.webp', width: 400 },
        ];

        expect(srcset({ sources })).toBe('https://cdn.test/a-200.webp 200w, https://cdn.test/a-400.webp 400w');
        expect(srcset({ sources: [] })).toBeUndefined();
        expect(srcset({})).toBeUndefined();
    });
});

it('gives a store from before there were videos a gallery', () => {
    const image = { url: 'https://shop.test/mug.jpg', alt: 'A mug', width: null, height: null, sources: [] };

    expect(mediaOf({ images: [image] })).toEqual([{ alt: 'A mug', image, video: null, embed: null }]);
    expect(mediaOf({ images: [image], media: [] })).toEqual([]);
});

describe('createClient', () => {
    it('sends the headers of a server that asks on behalf of a visitor', async () => {
        let sent = new Headers();
        const send: typeof fetch = async (_, init) => {
            sent = new Headers(init?.headers);

            return new Response(JSON.stringify({ name: 'Corner Shop' }));
        };
        const slate = createClient({
            url: 'http://slate:8000',
            headers: { 'X-Forwarded-Host': 'shop.example.com', 'X-Forwarded-For': '203.0.113.9' },
            fetch: send,
        });
        await slate.store();

        expect(sent.get('X-Forwarded-Host')).toBe('shop.example.com');
        expect(sent.get('X-Forwarded-For')).toBe('203.0.113.9');
    });
});
