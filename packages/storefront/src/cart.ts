import { type Cart, type Client, type Property, SlateError } from './client.js';
import { browserStorage, type Memory } from './storage.js';

export interface CartState {
    /** Null until the shopper adds something. */
    cart: Cart | null;
    /** True while a change is on its way. */
    busy: boolean;
    /** What went wrong with the last change. */
    error: Error | null;
}

export interface CartStore {
    getState: () => CartState;
    /** Calls back after every change, and returns a function that stops it. */
    subscribe: (listener: () => void) => () => void;
    /** Reads the cart from an earlier visit. Call it once in the browser. */
    load: () => Promise<void>;
    /**
     * Pass the ID of a plan for a subscription. Lines of the same variant with
     * other properties, or another plan, stay apart.
     */
    add: (variantId: number, quantity?: number, properties?: Property[], planId?: number | null) => Promise<void>;
    /** Pass the properties and the plan's ID of the line, if it has any. */
    setQuantity: (
        variantId: number,
        quantity: number,
        properties?: Property[],
        planId?: number | null,
    ) => Promise<void>;
    remove: (variantId: number, properties?: Property[], planId?: number | null) => Promise<void>;
    setDiscount: (code: string) => Promise<void>;
    /** Gives the cart, if there is one, to whoever is signed in now, or to nobody. createAccount does it for you. */
    setCustomer: (signedIn: boolean) => Promise<void>;
}

export interface CartOptions {
    /** Where the cart's token is kept between visits. The browser's local storage by default. */
    storage?: Memory;
    key?: string;
}

/**
 * Keeps one shopper's cart. Changes are sent one after another, so quick
 * clicks can't overtake each other. A change that fails rejects, and is also
 * in the state as error.
 */
export function createCart(client: Client, { storage, key = 'slate-cart' }: CartOptions = {}): CartStore {
    const memory = storage ?? browserStorage();
    const listeners = new Set<() => void>();
    let state: CartState = { cart: null, busy: false, error: null };
    let last: Promise<unknown> = Promise.resolve();
    let waiting = 0;

    const set = (change: Partial<CartState>) => {
        state = { ...state, ...change };
        listeners.forEach((listener) => listener());
    };

    const forget = () => {
        memory.removeItem(key);
        set({ cart: null });
    };

    const enqueue = (work: () => Promise<Cart | null>) => {
        waiting++;
        set({ busy: true, error: null });

        const run = last.then(work).then(
            (cart) => {
                if (cart && !cart.completed) {
                    memory.setItem(key, cart.token);
                    set({ cart, busy: --waiting > 0 });
                } else {
                    waiting--;
                    forget();
                    set({ busy: waiting > 0 });
                }
            },
            (error: unknown) => {
                set({ busy: --waiting > 0, error: error instanceof Error ? error : new Error(String(error)) });

                throw error;
            },
        );
        last = run.catch(() => undefined);

        return run;
    };

    /** Changes the current cart, or a new one when the current one is gone or was ordered. */
    const change = (send: (token: string) => Promise<Cart>) =>
        enqueue(async () => {
            const token = state.cart?.token ?? memory.getItem(key);

            if (token) {
                try {
                    return await send(token);
                } catch (error) {
                    if (!isGone(error)) {
                        throw error;
                    }
                }
            }

            return send((await client.carts.create()).token);
        });

    return {
        getState: () => state,
        subscribe(listener) {
            listeners.add(listener);

            return () => listeners.delete(listener);
        },
        load: () =>
            enqueue(async () => {
                const token = memory.getItem(key);

                try {
                    return token ? await client.carts.get(token) : null;
                } catch (error) {
                    if (error instanceof SlateError && error.status === 404) {
                        return null;
                    }

                    throw error;
                }
            }),
        add: (variantId, quantity = 1, properties, planId) =>
            change((token) => client.carts.add(token, variantId, quantity, properties, planId)),
        setQuantity: (variantId, quantity, properties, planId) =>
            change((token) => client.carts.setQuantity(token, variantId, quantity, properties, planId)),
        remove: (variantId, properties, planId) =>
            change((token) => client.carts.setQuantity(token, variantId, 0, properties, planId)),
        setDiscount: (code) => change((token) => client.carts.setDiscount(token, code)),
        setCustomer: (signedIn) =>
            enqueue(async () => {
                const token = state.cart?.token ?? memory.getItem(key);

                try {
                    return token
                        ? await (signedIn ? client.carts.setCustomer(token) : client.carts.removeCustomer(token))
                        : null;
                } catch (error) {
                    if (isGone(error)) {
                        return null;
                    }

                    throw error;
                }
            }),
    };
}

function isGone(error: unknown) {
    return error instanceof SlateError && (error.status === 404 || 'cart' in error.errors);
}
