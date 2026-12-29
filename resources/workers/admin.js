// Shows a page of our own when the admin opens without internet, instead of the
// browser's. It keeps nothing of the store on the device, because pages of the
// admin have customers' names and addresses in them.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.registration.navigationPreload?.enable()));

self.addEventListener('fetch', (event) => {
    if (event.request.mode === 'navigate' && event.request.method === 'GET') {
        event.respondWith(open(event));
    }
});

async function open(event) {
    try {
        return (await event.preloadResponse) ?? (await fetch(event.request));
    } catch {
        return new Response(offline, { status: 503, headers: { 'Content-Type': 'text/html; charset=utf-8' } });
    }
}

const offline = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>You're not connected</title>
<style>
:root { color-scheme: light dark; --page: #f6f7f5; --text: #1f292e; --button: #34474f; --label: #fff; }
@media (prefers-color-scheme: dark) { :root { --page: #14191c; --text: #f0f3f1; --button: #c8d96f; --label: #1f292e; } }
body { display: grid; place-content: center; justify-items: center; gap: 1rem; min-height: 100dvh; margin: 0; padding: 1.5rem; box-sizing: border-box; background: var(--page); color: var(--text); text-align: center; font: 1rem/1.5 system-ui, sans-serif; }
svg { width: 3.5rem; }
h1, p { margin: 0; max-width: 22rem; }
h1 { font-size: 1.375rem; }
a { padding: 0.75rem 1.5rem; border-radius: 0.5rem; background: var(--button); color: var(--label); font-weight: 600; text-decoration: none; }
</style>
<svg viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" rx="7" fill="#34474f"/><path d="M13 9.5h12M7 22.5h12" stroke="#fff" stroke-width="4" stroke-linecap="round"/><path d="M10 16h12" stroke="#c8d96f" stroke-width="4" stroke-linecap="round"/></svg>
<h1>You're not connected</h1>
<p>Slate needs the internet to show your store. Check your connection, and try again.</p>
<a href="">Try again</a>
</html>`;
