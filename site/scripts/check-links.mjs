// Checks the built site: every link between its pages has to lead to a page, and to a heading if it
// names one, and every page of the docs needs a place in the sidebar.
import { readdir, readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const dist = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../dist');
const base = (process.env.BASE_PATH || '/').replace(/\/*$/, '/');

const files = new Set((await readdir(dist, { recursive: true })).map((file) => file.split(path.sep).join('/')));
const pages = new Map();
for (const file of files) {
    if (file.endsWith('.html')) pages.set(file, await readFile(path.join(dist, file), 'utf8'));
}

const problems = new Set();
for (const [file, html] of pages) {
    const from = new URL(base + file.replace(/index\.html$/, ''), 'http://site');

    for (const [, href] of html.matchAll(/<a\s[^>]*?href="([^"]*)"/g)) {
        const to = new URL(href.replaceAll('&amp;', '&'), from);
        if (to.origin !== from.origin) continue;

        const target = decodeURIComponent(to.pathname.slice(base.length)).replace(/(^|\/)$/, '$1index.html');
        const id = decodeURIComponent(to.hash.slice(1));

        if (!to.pathname.startsWith(base) || !files.has(target)) {
            problems.add(`${file} links to ${href}, which doesn't exist`);
        } else if (id && !pages.get(target)?.includes(` id="${id}"`)) {
            problems.add(`${file} links to ${href}, but that page has no such heading`);
        }
    }
}

const sidebar = pages.get('docs/index.html').match(/<nav[^>]*class="sidebar[\s\S]*?<\/nav>/)[0];
for (const file of pages.keys()) {
    const address = base + file.replace(/index\.html$/, '');
    if (file.startsWith('docs/') && !sidebar.includes(`href="${address}"`)) {
        problems.add(`${file} isn't in the sidebar in astro.config.mjs`);
    }
}

if (problems.size > 0) {
    console.error([...problems].join('\n'));
    process.exit(1);
}

console.log(`Checked the links of ${pages.size} pages`);
