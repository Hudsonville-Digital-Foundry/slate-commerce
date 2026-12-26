export type WebsiteKind = 'post' | 'page' | 'event' | 'guide';
export type ArticleStatus = 'draft' | 'scheduled' | 'published';

export interface ArticleSummary {
    id: number;
    title: string;
    author: string;
    handle: string;
    status: ArticleStatus;
    changed: boolean;
    published_at: string | null;
}

export interface Article {
    id: number;
    kind: WebsiteKind;
    title: string;
    body: string;
    summary: string;
    author: string;
    tags: string[];
    image_url: string;
    image_alt: string;
    seo_title: string;
    seo_description: string;
    handle: string;
    status: ArticleStatus;
    /** Whether the public doesn't see yet what was saved last. */
    changed: boolean;
    published_at: string | null;
    /** Only for an event. */
    event: EventDetails | null;
}

export interface EventDetails {
    place: string;
    address: string;
    time_zone: string;
    admission: 'open' | 'tickets';
    price: number;
    taxable: boolean;
    seats: number | null;
    per_booking: number;
    starts_at: string | null;
    ends_at: string | null;
    repeats: '' | 'weekly' | 'fortnightly' | 'monthly';
    repeats_until: string | null;
}

/** The module that a kind belongs to. */
export const desks: Partial<Record<WebsiteKind, string>> = { event: 'events', guide: 'repairs' };

export const kinds = {
    post: {
        one: 'Post',
        many: 'Blog posts',
        add: 'Write a post',
        none: 'No posts yet',
        about: 'News, guides, and stories for your blog. A draft stays private until you publish it.',
        folder: '/blog/',
    },
    page: {
        one: 'Page',
        many: 'Pages',
        add: 'Add a page',
        none: 'No pages yet',
        about: 'Texts that stay, such as who you are, how you ship, and how returns work.',
        folder: '/pages/',
    },
    event: {
        one: 'Event',
        many: 'Events',
        add: 'Add an event',
        none: 'No events yet',
        about: 'Game nights, tournaments, and holiday hangouts. Your site shows when they are, and takes them off when they are over.',
        folder: '/events/',
    },
    guide: {
        one: 'Guide',
        many: 'Guides',
        add: 'Write a guide',
        none: 'No guides yet',
        about: 'How to fix things, from your repair guides. Pick the ones that your customers can read too.',
        folder: '/guides/',
    },
};
