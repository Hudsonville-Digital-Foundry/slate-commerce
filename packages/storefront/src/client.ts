import type { components, operations } from './api.js';

export type Store = components['schemas']['Store'];
export type Product = components['schemas']['Product'];
export type Variant = components['schemas']['Variant'];
export type Image = components['schemas']['Image'];
export type Medium = components['schemas']['Medium'];
/** Which printing of a trading card a product is. */
export type CardFacts = components['schemas']['CardFacts'];
export type CardGame = components['schemas']['CardGame'];
/** A blog post or a page of the store's site. */
export type Article = components['schemas']['Article'];
/** Something that the store hosts, and when. */
export type Event = components['schemas']['Event'];
export type EventDate = components['schemas']['EventDate'];
export type PostQuery = NonNullable<operations['listPosts']['parameters']['query']>;
export type Collection = components['schemas']['Collection'];
export type Cart = components['schemas']['Cart'];
export type CartLine = components['schemas']['Line'];
/** What a shopper asked for on a line, such as a name to engrave. */
export type Property = components['schemas']['Property'];
export type Quote = components['schemas']['Quote'];
type Redirect = components['schemas']['Redirect'];
export type Address = components['schemas']['Address'];
/** What the published reviews of a product come to. */
export type Rating = components['schemas']['Rating'];
export type Review = components['schemas']['Review'];
export type ReviewPage = components['schemas']['ReviewPage'];
/** A review with its status, for whoever wrote it. */
export type OwnReview = components['schemas']['OwnReview'];
export type ReviewQuery = NonNullable<operations['listReviews']['parameters']['query']>;
export type ReviewInput = operations['submitReview']['requestBody']['content']['application/json'];
/** A customer's points, and what they can get for them. */
export type Rewards = components['schemas']['Rewards'];
export type Texts = components['schemas']['Texts'];
/** Where a customer gets codes to sign in with by text. */
export type CodePhone = components['schemas']['CodePhone'];
export type Account = components['schemas']['Account'];
export type Profile = Pick<Account, 'first_name' | 'last_name' | 'phone' | 'accepts_marketing'>;
/** The business account that a customer buys for. */
export type Company = components['schemas']['Company'];
/** Which copies of a product will do. Any, when it is empty. */
export type CopyWish = Omit<
    operations['askForCopy']['requestBody']['content']['application/json'],
    'email' | 'product_id'
>;
/** What a business fills in to get an account. */
export type WholesaleApplication = operations['applyForWholesale']['requestBody']['content']['application/json'];
/** What the signed-in customer pays for a variant. */
export type OwnPrice = components['schemas']['OwnPrice'];
export type SavedAddress = components['schemas']['SavedAddress'];
export type AddressInput = components['requestBodies']['Address']['content']['application/json'];
export type Order = components['schemas']['Order'];
/** A way to get a product again and again. */
export type SubscriptionPlan = components['schemas']['SubscriptionPlan'];
/** What a customer gets again and again. */
export type Subscription = components['schemas']['Subscription'];
/** A repair of the customer's own device. */
export type Repair = components['schemas']['Repair'];
/** What the customer brought in to sell to the store. */
export type TradeIn = components['schemas']['TradeIn'];
/** What the store sells for the customer. */
export type Consignment = components['schemas']['Consignment'];
/** A page of consignments, with what the store owes the customer for all of them. */
export type ConsignmentPage = components['schemas']['ConsignmentPage'];
/** The customer's tickets for one date of an event. */
export type Booking = components['schemas']['Booking'];
/** Something that changed the customer's store credit. */
export type CreditChange = components['schemas']['CreditChange'];
type SignIn = components['schemas']['SignIn'];
type Session = components['schemas']['Session'];
export type ProductQuery = NonNullable<operations['listProducts']['parameters']['query']>;

export interface Page<T> {
    data: T[];
    meta: components['schemas']['PageMeta'];
}

export interface ClientOptions {
    /** Where Slate runs, such as https://shop.example.com. Leave it empty when Slate also hosts the site. */
    url?: string;
    /** Sent with every request, such as X-Forwarded-For from a server that asks on behalf of a visitor. */
    headers?: Record<string, string>;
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

export function createClient({ url = '', headers: always = {}, fetch: send = globalThis.fetch }: ClientOptions = {}) {
    while (url.endsWith('/')) {
        url = url.slice(0, -1);
    }

    const base = `${url}/api/storefront`;

    let session: string | null = null;

    /** Says who is signed in only when it matters, so that answers for everyone can be cached. */
    const signed = (): Record<string, string> => (session ? { Authorization: `Bearer ${session}` } : {});

    async function call<T>(method: string, path: string, body?: unknown, headers = {}): Promise<T> {
        const response = await send(base + path, {
            method,
            headers: {
                Accept: 'application/json',
                ...always,
                ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
                ...headers,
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

    /** A call about the customer who is signed in. */
    const own = <T>(method: string, path: string, body?: unknown) => call<T>(method, path, body, signed());
    const part = encodeURIComponent;
    const query = (params: object) => {
        const given = Object.entries(params).filter(([, value]) => value !== undefined && value !== '');

        return given.length === 0 ? '' : `?${new URLSearchParams(given.map(([key, value]) => [key, String(value)]))}`;
    };
    const listProducts = (params: ProductQuery = {}) => call<Page<Product>>('GET', `/products${query(params)}`);
    const listCollections = (params: { page?: number } = {}) =>
        call<Page<Collection>>('GET', `/collections${query(params)}`);
    const listPosts = (params: PostQuery = {}) => call<Page<Article>>('GET', `/posts${query(params)}`);
    const listPages = (params: { page?: number; per_page?: number } = {}) =>
        call<Page<Article>>('GET', `/pages${query(params)}`);
    const listGuides = (params: { page?: number; per_page?: number } = {}) =>
        call<Page<Article>>('GET', `/guides${query(params)}`);
    const listEvents = (params: { page?: number; per_page?: number } = {}) =>
        call<Page<Event>>('GET', `/events${query(params)}`);

    return {
        /** Makes the next calls as the customer with this session, or as a guest. createAccount does it for you. */
        setSession: (token: string | null) => {
            session = token;
        },
        store: () => call<Store>('GET', '/store'),
        /** Emails someone who wants news from the store, for them to confirm it. Show the store's signup_text with it. */
        signUp: async (email: string) => {
            await call<null>('POST', '/signups', { email });
        },
        /** Emails someone once when a variant is back in stock. Offer it when the store's stock_alerts is true. */
        askForStock: async (email: string, variantID: number) => {
            await call<null>('POST', '/stock-alerts', { email, variant_id: variantID });
        },
        /**
         * Emails someone once when the store gets a copy of a product that is good enough for them. Offer it when the
         * store's copy_alerts is true.
         */
        askForCopy: async (email: string, productID: number, wish: CopyWish = {}) => {
            await call<null>('POST', '/copy-alerts', { ...wish, email, product_id: productID });
        },
        /** Asks for a business account. Offer it when the store's wholesale_text isn't null. */
        applyForWholesale: async (application: WholesaleApplication) => {
            await call<null>('POST', '/wholesale-applications', application);
        },
        products: {
            list: listProducts,
            /**
             * One product. Pass the `slate_preview` in the address of your page as `preview`, so that staff can look at
             * a product before shoppers see it. Then its own `preview` is true.
             */
            get: (handle: string, { preview }: { preview?: string } = {}) =>
                call<Product>('GET', `/products/${part(handle)}${query({ preview })}`),
            /** Every product, for building a static site. */
            all: (params: Omit<ProductQuery, 'page' | 'per_page'> = {}) =>
                every((page) => listProducts({ ...params, page, per_page: 100 })),
        },
        /** The games and sets that the store has single trading cards of. List those with products.list({ game }). */
        cardGames: () => call<CardGame[]>('GET', '/card-games'),
        reviews: {
            /** The published reviews of a product, and what all of them come to. */
            list: (handle: string, params: ReviewQuery = {}) =>
                call<ReviewPage>('GET', `/products/${part(handle)}/reviews${query(params)}`),
            /** Reviews a product, or replaces the customer's earlier review. Staff publish it. */
            submit: (handle: string, review: ReviewInput) =>
                own<OwnReview>('POST', `/products/${part(handle)}/reviews`, review),
        },
        account: {
            /**
             * Emails a code. Pass the token of the answer to signIn, with the code. With byText, someone who
             * confirmed a phone number gets it there instead.
             */
            requestCode: (email: string, { byText = false }: { byText?: boolean } = {}) =>
                call<SignIn>('POST', '/account/sign-ins', { email, ...(byText && { by_text: true }) }),
            signIn: (token: string, code: string) => call<Session>('POST', '/account/sessions', { token, code }),
            signOut: () => own<null>('DELETE', '/account/sessions'),
            get: () => own<Account>('GET', '/account'),
            update: (profile: Profile) => own<Account>('PUT', '/account', profile),
            addAddress: (address: AddressInput) => own<Account>('POST', '/account/addresses', address),
            updateAddress: (id: number, address: AddressInput) =>
                own<Account>('PUT', `/account/addresses/${id}`, address),
            deleteAddress: (id: number) => own<Account>('DELETE', `/account/addresses/${id}`),
            orders: (params: { page?: number } = {}) => own<Page<Order>>('GET', `/account/orders${query(params)}`),
            /** Send the customer to the url of one to skip, pause, change, or cancel it. */
            subscriptions: (params: { page?: number } = {}) =>
                own<Page<Subscription>>('GET', `/account/subscriptions${query(params)}`),
            /** Send the customer to the url of one to follow it, approve its price, or pay. */
            repairs: (params: { page?: number } = {}) => own<Page<Repair>>('GET', `/account/repairs${query(params)}`),
            /** What the customer brought in to sell to the store. */
            tradeIns: (params: { page?: number } = {}) =>
                own<Page<TradeIn>>('GET', `/account/trade-ins${query(params)}`),
            /** What the store sells for the customer, and what it owes them for it. */
            consignments: (params: { page?: number } = {}) =>
                own<ConsignmentPage>('GET', `/account/consignments${query(params)}`),
            /** The customer's tickets for events, those for the latest event first. */
            tickets: (params: { page?: number } = {}) => own<Page<Booking>>('GET', `/account/tickets${query(params)}`),
            /** What changed the customer's store credit. The account has how much there is. */
            storeCredit: (params: { page?: number } = {}) =>
                own<Page<CreditChange>>('GET', `/account/store-credit${query(params)}`),
            /** The customer's points, or null when the store has no rewards. */
            rewards: async (): Promise<Rewards | null> => {
                try {
                    return await own<Rewards>('GET', '/account/rewards');
                } catch (error) {
                    if (error instanceof SlateError && error.status === 404) {
                        return null;
                    }

                    throw error;
                }
            },
            /**
             * Turns points into store credit or a coupon, for a reward that gives one of them. Use a new random key each
             * time that the customer asks for one, and the same key when you try again.
             */
            redeem: (rewardID: number, key: string) =>
                own<Rewards>('POST', '/account/redemptions', { reward_id: rewardID, key }),
            /** Gives back a coupon that wasn't used, and returns the points. */
            returnCoupon: (couponID: number) => own<Rewards>('DELETE', `/account/coupons/${couponID}`),
            /** What the customer pays for up to 100 products, when their company has own_prices. */
            prices: async (productIds: number[]) =>
                (await own<{ data: OwnPrice[] }>('GET', `/account/prices${query({ products: productIds.join(',') })}`))
                    .data,
            /** Tells the customer's birthday as a month and a day, such as 12-31. Only staff can change it later. */
            setBirthday: (birthday: string) => own<Rewards>('PUT', '/account/birthday', { birthday }),
            /** Enters the code of the friend who brought this customer. */
            enterReferral: (code: string) => own<Rewards>('POST', '/account/referral', { code }),
            /** Whether the customer gets text messages, or null when the store sends none. */
            texts: async (): Promise<Texts | null> => {
                try {
                    return await own<Texts>('GET', '/account/texts');
                } catch (error) {
                    if (error instanceof SlateError && error.status === 404) {
                        return null;
                    }

                    throw error;
                }
            },
            /** Texts the phone, whose owner agrees by replying. Show the wording next to your form. */
            requestTexts: (phone: string) => own<Texts>('POST', '/account/texts', { phone }),
            stopTexts: () => own<Texts>('DELETE', '/account/texts'),
            /** Where the customer gets codes by text, or null when the store doesn't text any. */
            codePhone: async (): Promise<CodePhone | null> => {
                try {
                    return await own<CodePhone>('GET', '/account/code-phone');
                } catch (error) {
                    if (error instanceof SlateError && error.status === 404) {
                        return null;
                    }

                    throw error;
                }
            },
            /** Texts a code to a phone. Pass it to confirmCodePhone to get codes there from then on. */
            requestCodePhone: (phone: string) => own<CodePhone>('POST', '/account/code-phone', { phone }),
            confirmCodePhone: (code: string) => own<CodePhone>('PUT', '/account/code-phone', { code }),
            removeCodePhone: () => own<CodePhone>('DELETE', '/account/code-phone'),
            reviews: (params: { page?: number } = {}) =>
                own<Page<OwnReview>>('GET', `/account/reviews${query(params)}`),
            deleteReview: (id: number) => own<null>('DELETE', `/account/reviews/${id}`),
        },
        collections: {
            list: listCollections,
            get: (handle: string) => call<Collection>('GET', `/collections/${part(handle)}`),
            all: () => every((page) => listCollections({ page })),
        },
        /** The blog, the latest post first. */
        posts: {
            list: listPosts,
            get: (handle: string) => call<Article>('GET', `/posts/${part(handle)}`),
            all: (params: Pick<PostQuery, 'tag'> = {}) =>
                every((page) => listPosts({ ...params, page, per_page: 100 })),
        },
        /** Texts that stay, such as how you ship and who you are. */
        pages: {
            list: listPages,
            get: (handle: string) => call<Article>('GET', `/pages/${part(handle)}`),
            all: () => every((page) => listPages({ page, per_page: 100 })),
        },
        /** How to fix things, from the repair guides that the store shares. */
        guides: {
            list: listGuides,
            get: (handle: string) => call<Article>('GET', `/guides/${part(handle)}`),
            all: () => every((page) => listGuides({ page, per_page: 100 })),
        },
        /** What the store hosts, the next event first. Those that are over aren't listed. */
        events: {
            list: listEvents,
            get: (handle: string) => call<Event>('GET', `/events/${part(handle)}`),
            all: () => every((page) => listEvents({ page, per_page: 100 })),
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
            /** The cart belongs to whoever is signed in. */
            create: () => own<Cart>('POST', '/carts', {}),
            /** Gives a cart to whoever is signed in, so that the checkout knows them. */
            setCustomer: (token: string) => own<Cart>('PUT', `/carts/${part(token)}/customer`, {}),
            removeCustomer: (token: string) => call<Cart>('DELETE', `/carts/${part(token)}/customer`),
            get: (token: string) => call<Cart>('GET', `/carts/${part(token)}`),
            add: (
                token: string,
                variantId: number,
                quantity = 1,
                properties: Property[] = [],
                planId: number | null = null,
            ) => call<Cart>('POST', `/carts/${part(token)}/items`, item(variantId, quantity, properties, planId)),
            setQuantity: (
                token: string,
                variantId: number,
                quantity: number,
                properties: Property[] = [],
                planId: number | null = null,
            ) => call<Cart>('PUT', `/carts/${part(token)}/items`, item(variantId, quantity, properties, planId)),
            setDiscount: (token: string, code: string) => call<Cart>('PUT', `/carts/${part(token)}/discount`, { code }),
            /** Remembers who is shopping. Only pass true for a box that the shopper ticked. */
            setContact: (token: string, email: string, acceptsMarketing = false) =>
                call<Cart>('PUT', `/carts/${part(token)}/contact`, { email, accepts_marketing: acceptsMarketing }),
            quote: (token: string, to: { address?: Address; shipping_rate_id?: string } = {}) =>
                call<Quote>('POST', `/carts/${part(token)}/quote`, to),
        },
    };
}

function item(variantId: number, quantity: number, properties: Property[], planId: number | null) {
    return { variant_id: variantId, quantity, properties, ...(planId === null ? {} : { plan_id: planId }) };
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
