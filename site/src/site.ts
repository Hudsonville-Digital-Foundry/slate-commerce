export const repo = 'https://github.com/Hudsonville-Digital-Foundry/slate-commerce';

/** A path inside the site, under the base path the site is published at. */
export function url(path = '') {
    const base = import.meta.env.BASE_URL.replace(/\/$/, '');
    return `${base}/${path.replace(/^\//, '')}`;
}

/**
 * Where people ask Hudsonville Digital Foundry to run a store for them. While this is empty, the
 * site doesn't mention a managed store at all, so set it only once that page is live.
 */
export const managedUrl = 'https://hudsonvilledigital.com/managed-stores';
