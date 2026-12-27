import { describe, expect, it } from 'vitest';

import { createAccount, createCart, createClient, type Product, withPrices } from '../src/index.js';

/** Stands in for Slate, where 123456 signs anyone in. */
function fakeSlate() {
    const calls: string[] = [];
    const sessions = new Set<string>();
    const answer = (status: number, body: unknown = null) =>
        new Response(status === 204 ? null : JSON.stringify(body), { status });
    const account = { email: 'robin@example.com', first_name: 'Robin', addresses: [] };

    const send: typeof fetch = async (input, init) => {
        const path = (input as string).replace('/api/storefront', '');
        const session = new Headers(init?.headers).get('Authorization')?.replace('Bearer ', '');
        calls.push([init?.method, path, session].filter(Boolean).join(' '));

        switch (`${init?.method} ${path}`) {
            case 'POST /account/sign-ins':
                return answer(201, { token: 'asked', can_text: true });
            case 'POST /account/sessions': {
                const { token, code } = JSON.parse(init?.body as string) as Record<string, string>;

                if (token !== 'asked' || code !== '123456') {
                    return answer(422, { message: "That isn't the code.", errors: { code: ['No.'] } });
                }
                sessions.add('secret');

                return answer(201, { token: 'secret', account });
            }
            case 'DELETE /account/sessions':
                sessions.delete(session ?? '');

                return answer(204);
            case 'GET /account/prices?products=1%2C2':
                return answer(200, { data: [{ variant_id: 11, price: 150 }] });
            case 'GET /products':
                return answer(200, { data: [], meta: {} });
        }

        if (path.startsWith('/carts')) {
            return answer(200, { token: 'cart-1', lines: [], completed: false });
        }

        return sessions.has(session ?? '') ? answer(200, account) : answer(401, { message: 'Sign in first.' });
    };

    return { calls, sessions, client: createClient({ fetch: send }) };
}

function memory(...entries: [string, string][]) {
    const values = new Map(entries);

    return {
        values,
        getItem: (key: string) => values.get(key) ?? null,
        setItem: (key: string, value: string) => void values.set(key, value),
        removeItem: (key: string) => void values.delete(key),
    };
}

describe('the account', () => {
    it('signs in with an emailed code, and tells the cart', async () => {
        const { calls, client } = fakeSlate();
        const storage = memory(['slate-cart', 'cart-1']);
        const account = createAccount(client, { storage, cart: createCart(client, { storage }) });

        await account.load();
        expect(account.getState()).toMatchObject({ account: null, ready: true });
        expect(calls).toEqual([]);

        await account.requestCode('robin@example.com');
        expect(account.getState().canText).toBe(true);
        await expect(account.signIn('000000')).rejects.toThrow("That isn't the code.");
        expect(account.getState().error).not.toBeNull();

        await account.signIn('123456');
        expect(account.getState()).toMatchObject({ account: { first_name: 'Robin' }, busy: false, error: null });
        expect(storage.values.get('slate-session')).toBe('secret');
        expect(calls.at(-1)).toBe('PUT /carts/cart-1/customer secret');

        // What is the same for everyone can be cached, so it doesn't say who asks...
        await client.products.list();
        expect(calls.at(-1)).toBe('GET /products');

        await account.signOut();
        expect(account.getState().account).toBeNull();
        expect(storage.values.has('slate-session')).toBe(false);
        expect(calls.at(-1)).toBe('DELETE /carts/cart-1/customer');
    });

    it('shows the prices of a business account', async () => {
        const { calls, client } = fakeSlate();
        client.setSession('secret');

        const prices = await client.account.prices([1, 2]);
        expect(calls).toEqual(['GET /account/prices?products=1%2C2 secret']);

        const product = {
            price_min: 200,
            price_max: 300,
            variants: [
                { id: 11, price: 200, compare_at_price: 250 },
                { id: 12, price: 300, compare_at_price: 350 },
            ],
        } as Product;
        expect(withPrices(product, prices)).toEqual({
            price_min: 150,
            price_max: 300,
            variants: [
                { id: 11, price: 150, compare_at_price: null },
                { id: 12, price: 300, compare_at_price: 350 },
            ],
        });
        expect(product.price_min).toBe(200);
    });

    it('leaves the cart alone when there is none', async () => {
        const { calls, client } = fakeSlate();
        const storage = memory();
        const account = createAccount(client, { storage, cart: createCart(client, { storage }) });
        await account.requestCode('robin@example.com');
        await account.signIn('123456');
        expect(calls.some((call) => call.includes('/carts'))).toBe(false);

        await client.carts.create();
        expect(calls.at(-1)).toBe('POST /carts secret');
    });

    it('forgets a session that has ended', async () => {
        const { client, sessions } = fakeSlate();
        const storage = memory(['slate-session', 'secret']);
        const account = createAccount(client, { storage });

        await account.load();
        expect(account.getState()).toMatchObject({ account: null, ready: true, error: null });
        expect(storage.values.size).toBe(0);

        await account.requestCode('robin@example.com');
        await account.signIn('123456');
        sessions.clear();
        await expect(account.deleteAddress(1)).rejects.toThrow('Sign in first.');
        expect(account.getState().account).toBeNull();
        expect(storage.values.size).toBe(0);
    });
});
