// Makes the pictures that a shared link to the site shows, from the page's headline and a screenshot.
//
//   cd site && npm run social-images
//
// Run it again after changing a headline or retaking the screenshots. It needs a Chromium, the same way
// as screenshots.mjs does.
import { mkdir, readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';
import sharp from 'sharp';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const out = path.join(root, 'public/social');

const pages = [
    { name: 'home', headline: 'Sell online, at the counter, and everywhere in between.', shot: 'shop' },
    { name: 'features', headline: 'Here’s everything Slate does today.', shot: 'dashboard' },
    { name: 'docs', headline: 'Slate’s guides, from the first try to opening day.', shot: 'product' },
];

// The headlines of the pages for kinds of shops stay in one place, with the rest of their words.
const useCases = await readFile(path.join(root, 'src/usecases.ts'), 'utf8');
const shots = {
    'game-stores': 'singles',
    'music-shops': 'channels',
    'comic-and-collectibles-shops': 'inventory',
    'consignment-and-resale-stores': 'consignment',
    'repair-shops': 'repair',
    'food-and-drink-makers': 'wholesale',
};
for (const [, name, label, headline] of useCases.matchAll(
    /slug: '([^']+)',\s+name: '([^']+)',\s+title: '[^']+',\s+headline: '([^']+)'/g,
)) {
    pages.push({ name, headline, eyebrow: `Slate for ${label}`, shot: shots[name] ?? 'dashboard' });
}

const mark = await readFile(path.join(root, 'src/assets/mark.svg'), 'utf8');
const font = await readFile(
    path.join(root, 'node_modules/@fontsource-variable/hanken-grotesk/files/hanken-grotesk-latin-wght-normal.woff2'),
    'base64',
);

const html = ({ headline, eyebrow, shot }) => `<!doctype html><style>
    @font-face { font-family: Hanken; src: url(data:font/woff2;base64,${font}); font-weight: 100 900 }
    * { box-sizing: border-box; margin: 0 }
    body { width: 1200px; height: 630px; overflow: hidden; background: #f6f7f5; color: #1f292e; font-family: Hanken; position: relative }
    .brand { position: absolute; left: 64px; top: 56px; display: flex; align-items: center; gap: 16px; font-size: 36px; font-weight: 700 }
    .brand svg { width: 52px; height: 52px }
    .words { position: absolute; left: 64px; top: 140px; bottom: 120px; width: 520px; display: flex; flex-direction: column; justify-content: center }
    .words p { color: #566a12; font-size: 26px; font-weight: 600; margin-bottom: 14px }
    h1 { font-size: 58px; line-height: 1.1; letter-spacing: -0.03em; text-wrap: balance }
    footer { position: absolute; left: 64px; bottom: 56px; font-size: 26px; color: #55626a }
    img { position: absolute; left: 640px; top: 76px; height: 640px; border: 1px solid #dce1e0; border-radius: 14px; box-shadow: 0 24px 60px -20px rgb(31 41 46 / 40%) }
</style><div class="brand">${mark}Slate</div>
<div class="words">${eyebrow ? `<p>${eyebrow}</p>` : ''}<h1>${headline}</h1></div>
<footer>Free and open source</footer><img src="data:image/webp;base64,${shot}">`;

await mkdir(out, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });
const page = await browser.newPage({ viewport: { width: 1200, height: 630 } });
for (const entry of pages) {
    const shot = await readFile(path.join(root, `src/assets/shots/${entry.shot}.webp`), 'base64');
    await page.setContent(html({ ...entry, shot }), { waitUntil: 'load' });
    await page.evaluate(() => document.fonts.ready);
    await sharp(await page.screenshot())
        .jpeg({ quality: 86, mozjpeg: true })
        .toFile(path.join(out, `${entry.name}.jpg`));
    console.log(`${entry.name}.jpg`);
}
await browser.close();
