import { createCart, createClient } from '@slate-commerce/storefront';

/** Talks to Slate from the shopper's browser. */
export const slate = createClient({ url: import.meta.env.PUBLIC_SLATE_URL });

export const cart = createCart(slate);
