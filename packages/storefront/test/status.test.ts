import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { createClient, createStatus } from '../src/index.js';

/** What the store does with the next requests. */
let answer: () => Response;
let asked = 0;
let stop = () => {};

const works = () => new Response('{"name":"Corner Shop"}');
const down = () => {
    throw new TypeError('Failed to fetch');
};

const page = Object.assign(new EventTarget(), { visibilityState: 'visible' });
const connection = { onLine: true };

function open() {
    const status = createStatus(
        createClient({
            url: 'https://shop.test',
            fetch: async () => {
                asked++;

                return answer();
            },
        }),
    );
    stop = status.watch();

    return status;
}

beforeEach(() => {
    const values = new Map<string, string>();
    vi.useFakeTimers();
    vi.stubGlobal('document', page);
    vi.stubGlobal('window', new EventTarget());
    vi.stubGlobal('navigator', connection);
    vi.stubGlobal('sessionStorage', {
        getItem: (key: string) => values.get(key) ?? null,
        setItem: (key: string, value: string) => values.set(key, value),
        removeItem: (key: string) => values.delete(key),
    });
    asked = 0;
    answer = works;
    connection.onLine = true;
});

afterEach(() => {
    stop();
    vi.useRealTimers();
    vi.unstubAllGlobals();
});

it('asks a store that works at most once a minute, across pages', async () => {
    expect(open().getState().open).toBe(true);
    await vi.advanceTimersByTimeAsync(10_000);
    stop();
    open();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(asked).toBe(1);

    await vi.advanceTimersByTimeAsync(60_000);
    page.dispatchEvent(new Event('visibilitychange'));
    await vi.advanceTimersByTimeAsync(0);
    expect(asked).toBe(2);
});

it('says when the store is down, and when it is back', async () => {
    answer = down;
    const status = open();
    const heard: boolean[] = [];
    status.subscribe(() => heard.push(status.getState().open));

    await vi.advanceTimersByTimeAsync(1000);
    expect(heard).toEqual([]);
    await vi.advanceTimersByTimeAsync(3000);
    expect(heard).toEqual([false]);

    answer = works;
    await vi.advanceTimersByTimeAsync(30_000);
    expect(heard).toEqual([false, true]);
});

it('notices a store that goes down while someone stays on a page', async () => {
    const status = open();
    await vi.advanceTimersByTimeAsync(10_000);
    answer = down;
    await vi.advanceTimersByTimeAsync(60_000);
    expect(status.getState().open).toBe(false);
});

it('says when to repeat a request after a hiccup, but not over and over', async () => {
    const status = open();
    let repeated = 0;
    const repeat = async (): Promise<void> => {
        await status.back();
        repeated++;

        return repeat();
    };
    void repeat();

    await vi.advanceTimersByTimeAsync(1000);
    expect(status.getState().open).toBe(true);
    expect(repeated).toBe(1);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(repeated).toBe(3);
});

it('takes a closed store for down, but not one that is only busy', async () => {
    answer = () => new Response('{"message":"The store is closed for a moment."}', { status: 503 });
    const closed = open();
    await vi.advanceTimersByTimeAsync(4000);
    expect(closed.getState().open).toBe(false);
    stop();

    answer = () => new Response('{"message":"Too many requests"}', { status: 429 });
    const busy = open();
    await vi.advanceTimersByTimeAsync(4000);
    expect(busy.getState().open).toBe(true);
});

it('waits for a store that never answers, but not forever', async () => {
    const status = createStatus(
        createClient({ url: 'https://shop.test', fetch: () => new Promise<Response>(() => undefined) }),
    );
    stop = status.watch();
    await vi.advanceTimersByTimeAsync(20_000);
    expect(status.getState().open).toBe(false);
});

it("doesn't blame the store when the visitor is offline", async () => {
    answer = down;
    connection.onLine = false;
    const status = open();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(status.getState().open).toBe(true);
});
