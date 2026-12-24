import type { components, operations } from './api.js';

export type Store = components['schemas']['Store'];
export type Product = components['schemas']['Product'];
export type Variant = components['schemas']['Variant'];
export type Image = components['schemas']['Image'];
export type Medium = components['schemas']['Medium'];
export type Collection = components['schemas']['Collection'];
export type Cart = components['schemas']['Cart'];
export type CartLine = components['schemas']['Line'];
/** What a shopper asked for on a line, such as a name to engrave. */
export type Property = components['schemas']['Property'];
export type Quote = components['schemas']['Quote'];
type Redirect = components['schemas']['Redirect'];
export type Address = components['schemas']['Address'];
export type ProductQuery = NonNullable<operations['listProducts']['parameters']['query']>;

export interface Page<T> {
    data: T[];
    meta: components['schemas']['PageMeta'];
}

export interface ClientOptions {
    /** Where Slate runs, such as https://shop.example.com. Leave it empty when Slate also hosts the site. */
    url?: string;
    fetch?: typeof fetch;
}

/** An answer from Slate that isn't what was asked for. */
export class SlateError extends Error {
    override name = 'SlateError';

    constructor(
        message: string,
        /** The HTTP status, such as 404 or 422. */
        readonly status: number,
        /** Messages by field, for 422. */
        readonly errors: Record<string, string[]> = {},
    ) {
        super(message);
    }
}

export type Client = ReturnType<typeof createClient>;

export function createClient({ url = '', fetch: send = globalThis.fetch }: ClientOptions = {}) {
    const base = `${url.replace(/\/+$/, '')}/api/storefront`;

    async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
        const response = await send(base + path, {
            method,
            headers: {
                Accept: 'application/json',
                ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
            },
            body: body === undefined ? undefined : JSON.stringify(body),
        });
        const answer: unknown = await response.json().catch(() => null);

        if (!response.ok) {
            const problem = (answer ?? {}) as { message?: string; errors?: Record<string, string[]> };

            throw new SlateError(
                problem.message ?? `Slate answered with status ${response.status}`,
                response.status,
                problem.errors,
            );
        }

        return answer as T;
    }

    const part = encodeURIComponent;
    const query = (params: object) => {
        const given = Object.entries(params).filter(([, value]) => value !== undefined && value !== '');

        return given.length === 0 ? '' : `?${new URLSearchParams(given.map(([key, value]) => [key, String(value)]))}`;
    };
    const listProducts = (params: ProductQuery = {}) => call<Page<Product>>('GET', `/products${query(params)}`);
    const listCollections = (params: { page?: number } = {}) =>
        call<Page<Collection>>('GET', `/collections${query(params)}`);

    return {
        store: () => call<Store>('GET', '/store'),
        /** Emails someone who wants news from the store, for them to confirm it. Show the store's signup_text with it. */
        signUp: async (email: string) => {
            await call<null>('POST', '/signups', { email });
        },
        products: {
            list: listProducts,
            get: (handle: string) => call<Product>('GET', `/products/${part(handle)}`),
            /** Every product, for building a static site. */
            all: (params: Omit<ProductQuery, 'page' | 'per_page'> = {}) =>
                every((page) => listProducts({ ...params, page, per_page: 100 })),
        },
        collections: {
            list: listCollections,
            get: (handle: string) => call<Collection>('GET', `/collections/${part(handle)}`),
            all: () => every((page) => listCollections({ page })),
        },
        redirects: {
            /** Where an old address leads now, or null. Ask for pages that your site doesn't have. */
            find: async (path: string): Promise<string | null> => {
                try {
                    return (await call<Redirect>('GET', `/redirects${query({ path })}`)).to;
                } catch (error) {
                    if (error instanceof SlateError && error.status === 404) {
                        return null;
                    }

                    throw error;
                }
            },
        },
        carts: {
            create: () => call<Cart>('POST', '/carts', {}),
            get: (token: string) => call<Cart>('GET', `/carts/${part(token)}`),
            add: (token: string, variantId: number, quantity = 1, properties: Property[] = []) =>
                call<Cart>('POST', `/carts/${part(token)}/items`, { variant_id: variantId, quantity, properties }),
            setQuantity: (token: string, variantId: number, quantity: number, properties: Property[] = []) =>
                call<Cart>('PUT', `/carts/${part(token)}/items`, { variant_id: variantId, quantity, properties }),
            setDiscount: (token: string, code: string) => call<Cart>('PUT', `/carts/${part(token)}/discount`, { code }),
            /** Remembers who is shopping. Only pass true for a box that the shopper ticked. */
            setContact: (token: string, email: string, acceptsMarketing = false) =>
                call<Cart>('PUT', `/carts/${part(token)}/contact`, { email, accepts_marketing: acceptsMarketing }),
            quote: (token: string, to: { address?: Address; shipping_rate_id?: string } = {}) =>
                call<Quote>('POST', `/carts/${part(token)}/quote`, to),
        },
    };
}

async function every<T>(load: (page: number) => Promise<Page<T>>): Promise<T[]> {
    const all: T[] = [];

    for (let page = 1; ; page++) {
        const { data, meta } = await load(page);
        all.push(...data);

        if (page >= meta.last_page) {
            return all;
        }
    }
}
