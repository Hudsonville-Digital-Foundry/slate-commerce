export type WebsiteKind = 'post' | 'page';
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
}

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
};
