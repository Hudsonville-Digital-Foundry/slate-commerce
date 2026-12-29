import type { HttpClient, HttpRequestConfig, HttpResponse, Page, SharedPageProps } from '@inertiajs/core';
import { http } from '@inertiajs/react';

import { fromPractice, toPractice } from '@/lib/practice/paths';
import { answer, type Reply, type View, type World } from '@/lib/practice/store';

// While someone practices, this stands between the pages and the server. Every
// request that a page makes gets its answer from the made-up store, and nothing
// is passed on, not even what that store doesn't know. The only things that
// still reach the server are signing out and remembering how far someone is.

/** The real way to the server, from before the practice store took over. */
let real: HttpClient | null = null;

export const isOpen = () => real !== null;

/** A page of the real admin, with who is signed in and what they may do. */
export type RealPage = Page<SharedPageProps>;

interface Options {
    /** The page that was open. */
    from: RealPage;
    world: World;
    /** Hears about something that practice doesn't have. */
    onMissing: () => void;
    /** Hears about a link that would leave the practice store, such as a label to print. */
    onLeave: (path: string) => void;
}

export function open({ from, world, onMissing, onLeave }: Options) {
    real ??= http.getClient();

    let current: View | null = null;

    const pageFor = (view: View, more: { flash?: string; errors?: Record<string, string> }): Page => ({
        component: view.component,
        url: toPractice(view.path),
        version: from.version,
        flash: more.flash ? { success: more.flash } : {},
        rescuedProps: [],
        clearHistory: false,
        encryptHistory: false,
        rememberedState: {},
        props: {
            store: { ...from.props.store, name: 'Practice store', url: '' },
            stores: [],
            paused: false,
            auth: from.props.auth,
            desks: from.props.desks,
            tour: from.props.tour,
            // Pages change what they get, and the world must only change through the store...
            ...(structuredClone(view.props) as object),
            errors: more.errors ?? {},
        } as unknown as Page['props'],
    });

    const respond = (reply: Reply | null, path: string): unknown => {
        if (reply && 'json' in reply) {
            return structuredClone(reply.json);
        }
        if (reply && 'view' in reply) {
            current = { ...reply.view, path: reply.view.path + (path.split('?')[1] ? `?${path.split('?')[1]}` : '') };

            return pageFor(current, { flash: reply.flash });
        }
        if (!reply) {
            onMissing();
        }

        return current && pageFor(current, { errors: reply?.errors });
    };

    http.setClient({
        async request(config: HttpRequestConfig): Promise<HttpResponse> {
            const url = new URL(config.url, location.origin);
            for (const [name, value] of Object.entries(config.params ?? {})) {
                url.searchParams.set(name, String(value));
            }

            if (url.pathname === '/admin/logout') {
                close();

                return http.getClient().request(config);
            }

            const path = fromPractice(url.pathname + url.search);
            const reply = answer(world, config.method, path, read(config.data));
            const page = respond(reply, config.method === 'get' ? path : '');
            await wait(reply && 'json' in reply && reply.slow ? 700 : 150);

            return {
                status: 200,
                data: JSON.stringify(page),
                headers: reply && 'json' in reply ? {} : { 'x-inertia': 'true' },
            };
        },
    });

    const send = window.fetch;
    const guardedFetch: typeof fetch = async (input, init) => {
        const url = new URL(input instanceof Request ? input.url : input, location.origin);
        const method = (init?.method ?? (input instanceof Request ? input.method : 'get')).toLowerCase();

        // The scripts and styles of a page are only files...
        if (url.origin === location.origin && !url.pathname.startsWith('/admin') && method === 'get') {
            return send(input, init);
        }

        const reply = answer(world, method, fromPractice(url.pathname + url.search), read(init?.body));

        return reply && 'json' in reply ? Response.json(reply.json) : new Response(null, { status: 404 });
    };
    window.fetch = guardedFetch;

    const leave = (event: MouseEvent) => {
        const link = event.target instanceof Element ? event.target.closest('a') : null;
        const href = link?.getAttribute('href');

        if (link && href != null && !href.startsWith('#')) {
            event.preventDefault();
            onLeave(new URL(link.href, location.origin).pathname);
        }
    };
    // New tabs and downloads go around the pages, so they stop before the page hears about them.
    const leavesTab = (event: MouseEvent) => {
        const link = event.target instanceof Element ? event.target.closest('a') : null;

        if (
            link &&
            (link.target === '_blank' ||
                link.hasAttribute('download') ||
                event.button !== 0 ||
                event.ctrlKey ||
                event.metaKey ||
                event.shiftKey ||
                event.altKey)
        ) {
            event.stopPropagation();
            leave(event);
        }
    };
    // What no page handled by now, the browser would open or send itself.
    const unhandled = (event: MouseEvent) => !event.defaultPrevented && leave(event);
    const submitted = (event: SubmitEvent) => event.preventDefault();

    window.addEventListener('click', leavesTab, true);
    window.addEventListener('auxclick', leavesTab, true);
    window.addEventListener('click', unhandled);
    window.addEventListener('submit', submitted);

    close = () => {
        if (real) {
            http.setClient(real);
        }
        real = null;
        window.fetch = send;
        window.removeEventListener('click', leavesTab, true);
        window.removeEventListener('auxclick', leavesTab, true);
        window.removeEventListener('click', unhandled);
        window.removeEventListener('submit', submitted);
        close = () => undefined;
    };
}

/** Gives the pages the real server back. */
export let close: () => void = () => undefined;

/** Sends something to the real server, also while someone practices. */
export async function sendForReal<T>(config: HttpRequestConfig): Promise<T> {
    const { data } = await (real ?? http.getClient()).request({
        ...config,
        headers: { Accept: 'application/json', ...config.headers },
    });

    return JSON.parse(data) as T;
}

function read(data: unknown): Record<string, unknown> {
    if (typeof data === 'string') {
        return JSON.parse(data) as Record<string, unknown>;
    }
    if (data instanceof FormData) {
        return Object.fromEntries(data);
    }

    return structuredClone((data ?? {}) as Record<string, unknown>);
}

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
