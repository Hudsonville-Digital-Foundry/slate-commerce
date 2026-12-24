import { createClient } from '@slate-commerce/storefront';

/** Reads the catalog while the site is built. */
export const slate = createClient({ url: import.meta.env.SLATE_URL || 'http://localhost:8000' });

export const store = await slate.store();
export const collections = await slate.collections.all();
/** Empty when the shop has no single trading cards. */
export const cardGames = await slate.cardGames();
