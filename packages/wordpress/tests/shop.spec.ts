import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';

import { expect, type Page, test } from '@playwright/test';

const slate = process.env.SLATE_URL ?? 'http://localhost:8000';

const wp = (...args: string[]) =>
    execFileSync(new URL('./wp.sh', import.meta.url).pathname, args, {
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'inherit'],
    }).trim();

const cartLine = (page: Page, title: string) => page.locator('.slate-line').filter({ hasText: title });

async function openSettings(page: Page) {
    await page.goto('/wp-login.php');
    // WordPress focuses this field a moment after the page loads, and would catch the password...
    const username = page.getByLabel('Username or Email Address');
    await expect(username).toBeFocused();
    await username.fill('admin');
    await page.getByLabel('Password', { exact: true }).fill('password');
    await page.getByRole('button', { name: 'Log In' }).click();
    await page.waitForURL('**/wp-admin/**');
    await page.goto('/wp-admin/options-general.php?page=slate-commerce');
}

test('the settings connect a store and make the pages', async ({ page }) => {
    await openSettings(page);

    const address = page.getByLabel('Address of your Slate store');
    await address.fill('http://localhost:8080');
    await page.getByRole('button', { name: 'Connect' }).click();
    await expect(page.getByText('No Slate store answered at http://localhost:8080')).toBeVisible();
    await expect(address).toHaveValue('http://localhost:8080');

    await address.fill(`${slate}/admin/products`);
    await page.getByRole('button', { name: 'Connect' }).click();
    await expect(page.getByText('Connected to Slate Demo.')).toBeVisible();
    await expect(address).toHaveValue(slate);

    await page.getByRole('link', { name: 'See your shop' }).click();
    await expect(page).toHaveURL('/shop/');
});

test('the shop lists, searches and sorts products', async ({ page }) => {
    await page.goto('/shop/');
    await expect(page.locator('.slate-card')).toHaveCount(6);
    await expect(page.locator('.slate-card', { hasText: 'Everyday tee' })).toContainText('From $28.00');
    await expect(page.locator('.slate-card', { hasText: 'Cedar candle' })).toContainText('Sold out');

    await page.getByLabel('Sort by').selectOption('Price, high to low');
    await expect(page).toHaveURL(/slate_sort=-price/);
    await expect(page.getByLabel('Sort by')).toHaveValue('-price');

    const search = page.locator('.slate-controls').getByLabel('Search');
    await search.fill('mug');
    await search.press('Enter');
    await expect(page.locator('.slate-card')).toHaveCount(1);
    await page.getByRole('link', { name: 'Stoneware mug' }).click();
    await expect(page).toHaveURL('/product/stoneware-mug/');
});

test('a product page is ready for search engines', async ({ page, request }) => {
    await page.goto('/product/everyday-tee/');
    await expect(page).toHaveTitle(/^Everyday tee/);
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Everyday tee');
    await expect(page.locator('link[rel=canonical]')).toHaveAttribute(
        'href',
        'http://localhost:8080/product/everyday-tee/',
    );
    await expect(page.locator('meta[name=description]')).toHaveAttribute(
        'content',
        'Heavy cotton that keeps its shape.',
    );

    const data = JSON.parse((await page.locator('script[type="application/ld+json"]').textContent())!);
    expect(data).toMatchObject({ '@type': 'Product', name: 'Everyday tee', brand: { name: 'Slate Goods' } });
    expect(data.offers).toHaveLength(4);
    expect(data.offers[3]).toMatchObject({ sku: 'TEE-XL', price: '30.00', availability: 'https://schema.org/InStock' });

    const sitemap = await (await request.get('/wp-sitemap-slate-products-1.xml')).text();
    expect(sitemap).toContain('http://localhost:8080/product/stoneware-mug/');
    expect(await (await request.get('/wp-sitemap-slate-collections-1.xml')).text()).toContain(
        '/product-category/kitchen/',
    );
    expect(await (await request.get('/wp-sitemap-posts-page-1.xml')).text()).not.toContain('slate-product');

    // WooCommerce can have a category in between...
    await page.goto('/product-category/home/kitchen/');
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Kitchen');
    await expect(page.locator('.slate-card')).toHaveCount(1);
});

test('choosing a variant shows its own picture', async ({ page }) => {
    await page.goto(`${slate}/login`);
    await page.getByLabel('Email').fill('owner@example.com');
    await page.getByLabel('Password').fill('password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await page.getByRole('link', { name: 'Products', exact: true }).click();
    await page.getByRole('link', { name: 'Everyday tee' }).click();
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Everyday tee');
    await page.getByRole('button', { name: 'More about Medium' }).click();

    const medium = page.getByRole('group', { name: 'Medium', exact: true });
    const worn = medium.getByRole('radio', { name: 'The tee, worn' });

    // A store that was tested before has it already...
    if ((await worn.count()) === 0) {
        await page.getByLabel('Add image').setInputFiles({
            name: 'worn.png',
            mimeType: 'image/png',
            buffer: await page.screenshot(),
        });
        await page.getByLabel('What the image shows').nth(1).fill('The tee, worn');
        await worn.check({ force: true });
        await page.getByRole('button', { name: 'Save' }).click();
        await expect(page.getByText('Product saved.')).toBeVisible();
    }

    await page.goto('/product/everyday-tee/');
    const picture = page.locator('[data-slate-gallery] > img:not([hidden])');
    await expect(picture).toHaveAttribute('alt', 'Everyday tee');
    // The page may come from a cache, so this waits for what Slate says now...
    await expect(async () => {
        await page.getByLabel('Size').selectOption('Small');
        await page.getByLabel('Size').selectOption('Medium');
        await expect(picture).toHaveAttribute('alt', 'The tee, worn', { timeout: 500 });
    }).toPass();
});

test('staff preview a draft, which stays hidden from everyone else', async ({ page, request }) => {
    await page.goto(`${slate}/login`);
    await page.getByLabel('Email').fill('owner@example.com');
    await page.getByLabel('Password').fill('password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await page.getByRole('link', { name: 'Products', exact: true }).click();
    await page.getByRole('link', { name: 'Add product' }).click();
    // The list of products has a field for a title too...
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Add product');
    await page.getByLabel('Title').first().fill('Harbor print');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Product created.')).toBeVisible();

    const link = await page.getByRole('link', { name: 'Preview' }).getAttribute('href');
    const { location } = (await page.request.get(slate + link, { maxRedirects: 0 })).headers();
    const { pathname, search } = new URL(location!);
    const address = `/product/${pathname.split('/').pop()}/`;

    await page.goto(address + search);
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Harbor print');
    await expect(page.getByText('This is a preview.')).toBeVisible();
    await expect(page.locator('meta[name=robots]')).toHaveAttribute('content', /noindex/);
    await expect(page.locator('.slate-buy button')).toBeDisabled();
    expect((await request.get(address)).status()).toBe(404);

    await page.goto(slate + link!.replace('/preview', ''));
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.getByText('Product deleted.')).toBeVisible();
});

test('unknown products are missing, and the page behind them stays hidden', async ({ page, request }) => {
    expect((await request.get('/product/no-such-thing/')).status()).toBe(404);
    expect((await request.get('/product-category/no-such-thing/')).status()).toBe(404);

    await page.goto('/slate-product/');
    await expect(page).toHaveURL('/shop/');
    await expect(page.getByRole('link', { name: 'Product', exact: true })).toHaveCount(0);
});

test('old addresses lead to the new ones that Slate knows', async ({ page, request }) => {
    await page.goto(`${slate}/login`);
    await page.getByLabel('Email').fill('owner@example.com');
    await page.getByLabel('Password').fill('password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await page.getByRole('link', { name: 'Website', exact: true }).click();
    await page.getByRole('link', { name: 'Redirects' }).click();
    await expect(page.getByRole('button', { name: 'Add redirect' })).toBeVisible();

    for (const [from, to] of [
        ['/old-mug', '/product/stoneware-mug/'],
        ['/product/old-tee', 'https://example.com/tee'],
    ] as const) {
        // A store that was tested before has them already...
        if ((await page.getByRole('cell', { name: from, exact: true }).count()) > 0) {
            continue;
        }

        await page.getByRole('button', { name: 'Add redirect' }).click();
        await page.getByLabel('Old address').fill(from);
        await page.getByLabel('New address').fill(to);
        await page.getByRole('button', { name: 'Save' }).click();
        await expect(page.getByRole('cell', { name: from, exact: true })).toBeVisible();
    }

    const answer = async (path: string) => {
        const response = await request.get(path, { maxRedirects: 0 });

        return [response.status(), response.headers().location];
    };

    expect(await answer('/old-mug/?ref=mail')).toEqual([301, 'http://localhost:8080/product/stoneware-mug/?ref=mail']);
    // Also below the address of products, where the plugin finds out itself that there is none...
    expect(await answer('/product/old-tee/')).toEqual([301, 'https://example.com/tee']);
    expect(await answer('/nothing-here/')).toEqual([404, undefined]);
    // A page that exists wins...
    expect((await answer('/cart/'))[0]).toBe(200);
});

test('a shopper fills a cart and goes to the checkout', async ({ page }) => {
    await page.goto('/product/everyday-tee/');
    await expect(page.locator('[data-slate-price]')).toHaveText('$28.00');
    await page.getByLabel('Size').selectOption('Extra large');
    await expect(page.locator('[data-slate-price]')).toHaveText('$30.00');
    await page.getByLabel('Quantity').fill('2');
    await page.getByRole('button', { name: 'Add to cart' }).click();
    await page.getByRole('link', { name: 'View your cart' }).click();

    const line = cartLine(page, 'Everyday tee');
    await expect(line).toContainText('Extra large');
    await expect(line).toContainText('$60.00');
    await line.getByRole('spinbutton').fill('3');
    await line.getByRole('spinbutton').press('Enter');
    await expect(line).toContainText('$90.00');

    await page.getByLabel('Discount code').fill('WRONG');
    await page.getByRole('button', { name: 'Apply' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await page.getByLabel('Discount code').fill('WELCOME10');
    await page.getByRole('button', { name: 'Apply' }).click();
    await expect(page.locator('.slate-cart')).toContainText('Discount −$9.00');
    await expect(page.locator('.slate-cart')).toContainText('Subtotal $81.00');

    // The link brings back the same choice...
    await line.getByRole('link', { name: 'Everyday tee' }).click();
    await expect(page.getByLabel('Size')).toHaveValue('Extra large');
    await page.goBack();

    await page.getByRole('link', { name: 'Check out' }).click();
    await expect(page).toHaveURL(new RegExp(`^${slate}/checkout/`));
    await expect(page.getByText('Everyday tee').first()).toBeVisible();

    await page.goto('/cart/');
    await cartLine(page, 'Everyday tee').getByRole('button', { name: 'Remove' }).click();
    await expect(page.getByText('Your cart is empty.')).toBeVisible();
});

test('a product page shows its reviews', async ({ page, request }) => {
    // Also without a script, for search engines...
    const html = await (await request.get('/product/stoneware-mug/')).text();
    expect(html).toContain('My favorite mug');
    expect(html).toContain('"aggregateRating"');
    expect(html).not.toContain('Bought a second one');

    await page.goto('/product/stoneware-mug/');
    await page.getByRole('link', { name: '2 reviews' }).click();
    const reviews = page.locator('.slate-reviews');
    await expect(reviews.getByRole('listitem')).toHaveCount(2);
    await expect(reviews).toContainText('Thanks, Jonah!');

    await page.goto('/product/market-tote/');
    await expect(reviews).toContainText('Nobody has reviewed this yet.');
});

test('a customer signs in, reviews a product and saves an address', async ({ page }) => {
    const log = process.env.SLATE_LOG;
    test.skip(!log, 'Set SLATE_LOG to the file with the output of Slate, which has the code to sign in with.');
    const email = `shopper-${Date.now()}@example.com`;

    await page.goto('/product/market-tote/');
    await page.getByRole('button', { name: 'Add to cart' }).click();
    await page.getByRole('link', { name: 'View your cart' }).waitFor();
    await page.getByRole('button', { name: 'Write a review' }).click();
    await expect(page).toHaveURL(/\/account\/\?slate_next=/);

    await page.getByLabel('Email', { exact: true }).fill(email);
    await page.getByRole('button', { name: 'Send me a code' }).click();
    const code = page.getByLabel('Code', { exact: true });
    await code.fill('nonsense');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByRole('alert')).toBeVisible();

    const sent = () => readFileSync(log!, 'utf8').match(new RegExp(`to=${email}.*subject="(\\d{6}) `))?.[1];
    await expect.poll(sent).toBeDefined();
    await code.fill(sent()!);
    await page.getByRole('button', { name: 'Sign in' }).click();

    // Back at the product, with the review open...
    await expect(page).toHaveURL(/\/product\/market-tote\//);
    await page.locator('.slate-rate label', { hasText: '4 stars' }).click();
    await page.getByLabel('Title (optional)').fill('Holds <b>everything</b>');
    await page.getByRole('button', { name: 'Send review' }).click();
    await expect(page.getByText('Thank you. We read reviews before we show them here.')).toBeVisible();
    await expect(page.locator('.slate-reviews')).toContainText('Nobody has reviewed this yet.');

    await page.goto('/account/');
    const account = page.locator('.slate-account');
    await expect(account).toContainText(email);
    await expect(account).toContainText('You haven’t ordered anything yet.');
    await expect(account).toContainText('4 of 5 stars · Waiting for the store');

    await page.getByRole('button', { name: 'Add an address' }).click();
    const address = page.locator('[data-slate-part=address]');
    for (const [label, text] of [
        ['First name', 'Ada'],
        ['Last name', 'Lovelace'],
        ['Address', '1 Main St'],
        ['City', 'Hudsonville'],
        ['State or province code (optional)', 'MI'],
        ['Postal code (optional)', '49426'],
        ['Country code, such as US', 'US'],
    ] as const) {
        await address.getByLabel(label, { exact: true }).fill(text);
    }
    await page.getByRole('button', { name: 'Save address' }).click();
    await expect(account.locator('address')).toContainText('Hudsonville, MI, 49426');

    // The checkout knows them, with the cart from before they signed in...
    await page.goto('/cart/');
    await page.getByRole('link', { name: 'Check out' }).click();
    await expect(page.getByLabel('Email')).toHaveValue(email);
    await expect(page.getByLabel('City')).toHaveValue('Hudsonville');

    await page.goto('/account/');
    await page.getByRole('button', { name: 'Delete: Market tote' }).click();
    await expect(page.getByRole('heading', { name: 'Your reviews' })).toBeHidden();
    await page.getByRole('button', { name: 'Sign out' }).click();
    await expect(page.getByRole('button', { name: 'Send me a code' })).toBeVisible();
});

test('the update adds the pages that a site from before lacks', async ({ page }) => {
    const before = wp('option', 'pluck', 'slate_commerce', 'pages', 'account');
    const article = wp('option', 'pluck', 'slate_commerce', 'pages', 'article');
    wp('post', 'delete', before, article, '--force');
    wp('option', 'patch', 'delete', 'slate_commerce', 'pages', 'account');
    wp('option', 'patch', 'delete', 'slate_commerce', 'pages', 'article');

    await openSettings(page);
    expect(wp('option', 'pluck', 'slate_commerce', 'pages', 'account')).not.toBe(before);
    expect(Number(wp('option', 'pluck', 'slate_commerce', 'pages', 'article'))).toBeGreaterThan(0);
    await page.goto('/account/');
    await expect(page.getByRole('button', { name: 'Send me a code' })).toBeVisible();
});

test('a post from Slate shows on the site, and the site keeps its own', async ({ page, request }) => {
    const title = `Game night ${Date.now()}`;
    await page.goto(`${slate}/login`);
    await page.getByLabel('Email').fill('owner@example.com');
    await page.getByLabel('Password').fill('password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await page.getByRole('link', { name: 'Website', exact: true }).click();
    await page.getByRole('link', { name: 'Write a post' }).first().click();
    await expect(page.getByRole('heading', { name: 'New post' })).toBeVisible();
    await page.getByLabel('Title', { exact: true }).fill(title);
    await page.getByRole('textbox', { name: 'Text' }).fill('Bring a [deck].');
    await page.getByLabel('Summary').fill('Every Friday');
    await page.getByRole('button', { name: 'Publish', exact: true }).click();
    await expect(page.getByText('Published.', { exact: true })).toBeVisible();

    wp('eval', 'SlateCommerce\\forget_answers();');
    const add = (type: string, ...fields: string[]) =>
        wp('post', 'create', `--post_type=${type}`, '--post_status=publish', '--porcelain', ...fields);
    const own = add('page', '--post_title=Our blog', '--post_name=blog', '--post_content=[slate_posts]');
    add('page', '--post_title=Our story', '--post_name=story', `--post_parent=${own}`);

    await page.goto('/blog/');
    await expect(page.locator('.slate-card').first()).toContainText('Every Friday');
    await page.getByRole('link', { name: title }).click();
    await expect(page).toHaveURL(/\/blog\/game-night-\d+\/$/);
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(title);
    await expect(page.locator('.slate-article')).toContainText('Bring a [deck].');
    await expect(page.locator('link[rel=canonical]')).toHaveAttribute('href', page.url());
    await expect(page.locator('meta[name=description]')).toHaveAttribute('content', 'Every Friday');
    expect(await page.locator('script[type="application/ld+json"]').textContent()).toContain('BlogPosting');
    expect(await (await request.get('/wp-sitemap-slate-posts-1.xml')).text()).toContain('/blog/game-night-');

    // WordPress's own pages and posts come first at the same addresses...
    await page.goto('/blog/story/');
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Our story');
    add('post', '--post_title=Written in WordPress', '--post_name=written-here');
    wp('rewrite', 'structure', '/blog/%postname%/');
    await page.goto('/blog/written-here/');
    await expect(page.getByRole('heading', { name: 'Written in WordPress' }).first()).toBeVisible();
    wp('rewrite', 'structure', '/%postname%/');

    expect((await request.get('/blog/nothing-here/')).status()).toBe(404);
    await page.goto('/slate-article/');
    await expect(page).toHaveURL('/');
});

test('a sold out product cannot be bought', async ({ page }) => {
    await page.goto('/product/cedar-candle/');
    await expect(page.getByRole('button', { name: 'Sold out' })).toBeDisabled();
});

test('the block editor shows the products', async ({ page }) => {
    await openSettings(page);
    const id = wp(
        'post',
        'create',
        '--post_type=page',
        '--post_title=Blocks',
        '--post_status=publish',
        '--porcelain',
        '--post_content=<!-- wp:slate/products {"limit":2} /-->',
    );
    await page.goto(`/wp-admin/post.php?post=${id}&action=edit`);

    const editor = page.frameLocator('iframe[name="editor-canvas"]');
    await expect(editor.locator('.slate-card')).toHaveCount(2);
    await page.keyboard.press('Escape');
    await editor.locator('[data-type="slate/products"]').click({ position: { x: 5, y: 5 } });
    await page.getByRole('combobox', { name: 'Collection' }).click();
    await page.getByRole('option', { name: 'Kitchen' }).click();
    await expect(editor.locator('.slate-card')).toHaveCount(1);
});

test('classic themes show the same shop with shortcodes', async ({ page }) => {
    wp('theme', 'activate', 'classic-theme');
    wp(
        'post',
        'create',
        '--post_type=page',
        '--post_title=Gifts',
        '--post_name=gifts',
        '--post_status=publish',
        '--post_content=[slate_products collection="clothing" limit="1"] [slate_product handle="stoneware-mug"]',
    );

    await page.goto('/gifts/');
    await expect(page.locator('.slate-card')).toHaveCount(1);
    await expect(page.getByRole('heading', { name: 'Stoneware mug' })).toBeVisible();
    await page.getByRole('button', { name: 'Add to cart' }).click();
    await expect(page.locator('.slate-cart-link')).toHaveText('Cart 1');

    await page.goto('/product/market-tote/');
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Market tote');
    await expect(page.locator('.slate-cart-link')).toHaveText('Cart 1');
});

test('plain addresses work too', async ({ page }) => {
    wp('option', 'update', 'permalink_structure', '');
    await page.goto('/');
    const shop = wp('option', 'pluck', 'slate_commerce', 'pages', 'shop');
    await page.goto(`/?page_id=${shop}`);
    await page.getByLabel('Sort by').selectOption('Name');
    await expect(page).toHaveURL(/slate_sort=title/);
    await page.getByRole('link', { name: 'Market tote' }).click();
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Market tote');
    wp('rewrite', 'structure', '/%postname%/');
});

test('Slate is a preview while WooCommerce runs, and takes over afterwards', async ({ page, request }) => {
    const plugins = wp('plugin', 'list', '--field=name').split('\n');
    const woocommerce = plugins.includes('woocommerce') ? 'woocommerce' : 'woocommerce-stand-in';
    wp('plugin', 'activate', woocommerce);

    await page.goto('/shop/');
    await page.goto('/slate-product/stoneware-mug/');
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Stoneware mug');
    await expect(page.locator('meta[name=robots]')).toHaveAttribute('content', /noindex/);
    expect((await request.get('/product/stoneware-mug/')).status()).toBe(404);

    const cart = wp('option', 'get', 'woocommerce_cart_page_id');
    wp('eval', "update_option('old_rules', get_option('rewrite_rules'));");
    await openSettings(page);
    await page.goto('/wp-admin/plugins.php');
    await page.goto(new URL((await page.locator(`#deactivate-${woocommerce}`).getAttribute('href'))!, page.url()).href);
    expect(wp('plugin', 'list', '--status=active', '--field=name')).not.toContain('woocommerce');
    await request.get('/');
    // WooCommerce's background tasks can finish after it is gone, and save the addresses they knew...
    wp('eval', "update_option('rewrite_rules', get_option('old_rules'));");

    await page.goto('/product/stoneware-mug/');
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Stoneware mug');
    await expect(page.locator('meta[name=robots]')).not.toHaveAttribute('content', /noindex/);

    if (Number(cart) > 0) {
        await page.goto(`/?page_id=${cart}`);
        await expect(page).toHaveURL('/cart/');
    }
});
