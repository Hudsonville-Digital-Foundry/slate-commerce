import { createClient } from '@slate-commerce/storefront';

/** Reads the catalog while the site is built. */
export const slate = createClient({ url: import.meta.env.SLATE_URL || 'http://localhost:8000' });

export const store = await slate.store();
export const collections = await slate.collections.all();
/** The latest post first. */
export const posts = await slate.posts.all();
export const pages = await slate.pages.all();
/** How to fix things, from the repair guides that you share. */
export const guides = await slate.guides.all();
/** Those that aren't over, the next one first. */
export const events = await slate.events.all();
/** Empty when the shop has no single trading cards. */
export const cardGames = await slate.cardGames();
