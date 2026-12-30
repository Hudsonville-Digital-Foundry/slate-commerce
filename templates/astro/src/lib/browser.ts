import {
    createAccount,
    createCart,
    createClient,
    createStatus,
    type OwnPrice,
    SlateError,
} from '@slate-commerce/storefront';

/** Talks to Slate from the shopper's browser. */
export const slate = createClient({ url: import.meta.env.PUBLIC_SLATE_URL });

export const cart = createCart(slate);

/** Knows whether the store works, because this shop can stay up without it. */
export const status = createStatus(slate);

/** Says what went wrong. Browsers have words of their own for a store that can't be reached, which shoppers don't know. */
export const explain = (error: unknown) =>
    error instanceof SlateError && error.status < 500
        ? error.message
        : "We can't reach the store right now. Your cart is safe, so try again in a few minutes.";

/** Tells the cart when someone signs in, so that the checkout knows them. */
export const account = createAccount(slate, { cart });

/** What the customer pays for some products. Empty when they pay what everyone pays. */
export async function ownPrices(productIds: number[]): Promise<OwnPrice[]> {
    try {
        await account.load();

        return account.getState().account?.company?.own_prices
            ? await slate.account.prices(productIds.slice(0, 100))
            : [];
    } catch {
        // The cart still has the right prices...
        return [];
    }
}

/** Makes an element with only text in it, so what customers write can't become HTML. */
export function make<K extends keyof HTMLElementTagNameMap>(
    tag: K,
    className = '',
    text = '',
): HTMLElementTagNameMap[K] {
    const element = document.createElement(tag);
    element.className = className;
    element.textContent = text;

    return element;
}
