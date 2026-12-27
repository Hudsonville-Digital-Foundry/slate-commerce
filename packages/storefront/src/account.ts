import type { CartStore } from './cart.js';
import { type Account, type AddressInput, type Client, type Profile, SlateError } from './client.js';
import { browserStorage, type Memory } from './storage.js';

export interface AccountState {
    /** Null while nobody is signed in. */
    account: Account | null;
    /** False until it is known whether someone is signed in. */
    ready: boolean;
    /** True while something is on its way. */
    busy: boolean;
    /** Whether the store can text a code to someone who confirmed their phone. Known once a code was requested. */
    canText: boolean;
    /** What went wrong last. */
    error: Error | null;
}

export interface AccountStore {
    getState: () => AccountState;
    /** Calls back after every change, and returns a function that stops it. */
    subscribe: (listener: () => void) => () => void;
    /** Finds out whether the customer is still signed in. Call it once in the browser. */
    load: () => Promise<void>;
    /** Emails a code, or texts it to someone who confirmed their phone. New customers do the same. */
    requestCode: (email: string, options?: { byText?: boolean }) => Promise<void>;
    /** Signs in with the code that was requested last. */
    signIn: (code: string) => Promise<void>;
    signOut: () => Promise<void>;
    update: (profile: Profile) => Promise<void>;
    /** Adds an address, or changes the one with this ID. */
    saveAddress: (address: AddressInput, id?: number) => Promise<void>;
    deleteAddress: (id: number) => Promise<void>;
}

export interface AccountOptions {
    /** The shopper's cart, so that the checkout knows them after they sign in. */
    cart?: CartStore;
    /** Where the session is kept between visits. The browser's local storage by default. */
    storage?: Memory;
    key?: string;
}

/** Keeps one customer signed in. Something that fails rejects, and is also in the state as error. */
export function createAccount(
    client: Client,
    { cart, storage, key = 'slate-session' }: AccountOptions = {},
): AccountStore {
    const memory = storage ?? browserStorage();
    const listeners = new Set<() => void>();
    let state: AccountState = { account: null, ready: false, busy: false, canText: false, error: null };
    let requested = '';

    client.setSession(memory.getItem(key));

    const set = (change: Partial<AccountState>) => {
        state = { ...state, ...change };
        listeners.forEach((listener) => listener());
    };

    const forget = () => {
        memory.removeItem(key);
        client.setSession(null);
    };

    /** The account doesn't depend on the cart, which may have been ordered or be gone. */
    const tellCart = (signedIn: boolean) => cart?.setCustomer(signedIn).catch(() => undefined);

    const run = async (work: () => Promise<Partial<AccountState>>) => {
        set({ busy: true, error: null });

        try {
            set({ ...(await work()), ready: true, busy: false });
        } catch (error) {
            const ended = error instanceof SlateError && error.status === 401;

            if (ended) {
                forget();
            }

            set({
                ...(ended ? { account: null, ready: true } : {}),
                busy: false,
                error: error instanceof Error ? error : new Error(String(error)),
            });

            throw error;
        }
    };

    return {
        getState: () => state,
        subscribe(listener) {
            listeners.add(listener);

            return () => listeners.delete(listener);
        },
        load: () =>
            run(async () => {
                if (!memory.getItem(key)) {
                    return { account: null };
                }

                try {
                    return { account: await client.account.get() };
                } catch (error) {
                    if (error instanceof SlateError && error.status === 401) {
                        forget();

                        return { account: null };
                    }

                    throw error;
                }
            }),
        requestCode: (email, options) =>
            run(async () => {
                const { token, can_text: canText } = await client.account.requestCode(email, options);
                requested = token;

                // An older Slate doesn't say...
                return { canText: canText ?? false };
            }),
        signIn: (code) =>
            run(async () => {
                const { token, account } = await client.account.signIn(requested, code);
                memory.setItem(key, token);
                client.setSession(token);
                await tellCart(true);

                return { account };
            }),
        signOut: () =>
            run(async () => {
                await client.account.signOut();
                forget();
                await tellCart(false);

                return { account: null };
            }),
        update: (profile) => run(async () => ({ account: await client.account.update(profile) })),
        saveAddress: (address, id) =>
            run(async () => ({
                account: await (id === undefined
                    ? client.account.addAddress(address)
                    : client.account.updateAddress(id, address)),
            })),
        deleteAddress: (id) => run(async () => ({ account: await client.account.deleteAddress(id) })),
    };
}
