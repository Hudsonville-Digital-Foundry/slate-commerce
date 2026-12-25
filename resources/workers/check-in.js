// Opens the check-in page when there is no internet. It keeps the page and the
// files that it needs, and prefers a fresh page while Slate answers.
const kept = 'check-in-1';
const folder = '/admin/check-in/';

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

// The first visit loads its files before this script runs, so the page names them.
self.addEventListener('message', (event) => event.waitUntil(keep(event.data)));

async function keep({ files, page, dates }) {
    const cache = await caches.open(kept);
    const wanted = new Set([page, ...files, ...dates.map((id) => self.location.origin + folder + id)]);

    for (const request of await cache.keys()) {
        if (!wanted.has(request.url)) {
            await cache.delete(request);
        }
    }

    await Promise.allSettled(
        [page, ...files].map(async (address) => {
            if (!(await cache.match(address))) {
                await store(cache, address, await fetch(address));
            }
        }),
    );
}

// Someone who has to sign in gets another page, which must not take this one's place.
async function store(cache, request, answer) {
    if (answer.ok && !answer.redirected) {
        await cache.put(request, answer.clone());
    }
}

self.addEventListener('fetch', (event) => {
    const { request } = event;
    const address = new URL(request.url);

    if (request.method !== 'GET' || address.origin !== self.location.origin) {
        return;
    }

    if (request.mode === 'navigate') {
        event.respondWith(fresh(request));
    } else if (address.pathname.startsWith('/build/')) {
        event.respondWith(once(request));
    }
});

async function fresh(request) {
    const cache = await caches.open(kept);

    try {
        const answer = await fetch(request, { signal: AbortSignal.timeout(6000) });
        await store(cache, request.url, answer);

        return answer;
    } catch (problem) {
        const known = await cache.match(request.url);
        if (known) {
            return known;
        }
        throw problem;
    }
}

async function once(request) {
    const cache = await caches.open(kept);
    const known = await cache.match(request.url);
    if (known) {
        return known;
    }

    const answer = await fetch(request);
    await store(cache, request.url, answer);

    return answer;
}
