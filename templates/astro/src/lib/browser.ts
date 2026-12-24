import { createAccount, createCart, createClient } from '@slate-commerce/storefront';

/** Talks to Slate from the shopper's browser. */
export const slate = createClient({ url: import.meta.env.PUBLIC_SLATE_URL });

export const cart = createCart(slate);

/** Tells the cart when someone signs in, so that the checkout knows them. */
export const account = createAccount(slate, { cart });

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
