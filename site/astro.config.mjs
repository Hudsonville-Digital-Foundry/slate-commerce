import starlight from '@astrojs/starlight';
import { defineConfig } from 'astro/config';

// The Pages workflow passes the address it publishes to. Locally the site serves from /.
const site = process.env.SITE_URL || 'https://slate.hudsonvilledigital.com';
const base = process.env.BASE_PATH || '/';

export default defineConfig({
    site,
    base,
    trailingSlash: 'always',
    integrations: [
        starlight({
            title: 'Slate',
            description:
                'Open source commerce for a business that sells online, on other channels, and at the counter, on a server you choose.',
            logo: { src: './src/assets/mark.svg', replacesTitle: false },
            favicon: '/favicon.svg',
            social: [
                {
                    icon: 'github',
                    label: 'GitHub',
                    href: 'https://github.com/Hudsonville-Digital-Foundry/slate-commerce',
                },
            ],
            customCss: ['@fontsource-variable/hanken-grotesk', './src/styles/docs.css'],
            head: [
                {
                    tag: 'meta',
                    attrs: { property: 'og:image', content: `${site}${base.replace(/\/$/, '')}/social/docs.jpg` },
                },
                { tag: 'meta', attrs: { property: 'og:image:width', content: '1200' } },
                { tag: 'meta', attrs: { property: 'og:image:height', content: '630' } },
            ],
            // Follows a store's life: set it up, use it, move an old one over, then run and extend it.
            // The first group is open. The others open when you are on one of their pages.
            sidebar: [
                {
                    label: 'Get started',
                    items: [
                        { label: 'Introduction', slug: 'docs' },
                        'docs/status',
                        'docs/trying-slate',
                        'docs/install',
                        'docs/setup',
                    ],
                },
                {
                    label: 'Products and stock',
                    collapsed: true,
                    items: ['docs/products', 'docs/inventory', 'docs/bundles', 'docs/images'],
                },
                {
                    label: 'Checkout and orders',
                    collapsed: true,
                    items: [
                        'docs/checkout',
                        'docs/stripe',
                        'docs/paypal',
                        'docs/stripe-tax',
                        'docs/orders',
                        'docs/shipping-labels',
                        'docs/discounts',
                        'docs/subscriptions',
                    ],
                },
                {
                    label: 'Your website',
                    collapsed: true,
                    items: [
                        'docs/storefronts',
                        'docs/website',
                        'docs/events',
                        'docs/wallet-tickets',
                        'docs/hosting',
                        'docs/deploying-from-github',
                        'docs/astro-starter',
                        'docs/storefront-sdk',
                        'docs/wordpress',
                    ],
                },
                {
                    label: 'Customers and marketing',
                    collapsed: true,
                    items: [
                        'docs/customers',
                        'docs/reviews',
                        'docs/rewards',
                        'docs/marketing',
                        'docs/texts',
                        'docs/social-media',
                    ],
                },
                {
                    label: 'Selling in more places',
                    collapsed: true,
                    items: [
                        'docs/square',
                        'docs/ebay',
                        'docs/etsy',
                        'docs/google-shopping',
                        'docs/sync',
                        'docs/sync-rules',
                        'docs/sync-monitoring',
                    ],
                },
                {
                    label: 'For your kind of shop',
                    collapsed: true,
                    items: [
                        {
                            label: 'Trade-ins and consignment',
                            items: ['docs/store-credit', 'docs/trade-ins', 'docs/consignment'],
                        },
                        { label: 'Trading cards', items: ['docs/singles', 'docs/tcgplayer'] },
                        { label: 'Repairs', items: ['docs/repairs', 'docs/repair-parts', 'docs/repair-guides'] },
                        { label: '3D printing', items: ['docs/bambuddy', 'docs/printago'] },
                        'docs/wholesale',
                    ],
                },
                {
                    label: 'Running your store',
                    collapsed: true,
                    items: [
                        'docs/staff',
                        'docs/assistants',
                        'docs/phones',
                        'docs/emails',
                        'docs/reports',
                        'docs/stores',
                    ],
                },
                {
                    label: 'Moving to Slate',
                    collapsed: true,
                    items: [
                        'docs/moving',
                        'docs/shopify',
                        'docs/woocommerce',
                        'docs/lightspeed',
                        'docs/moving-from-square',
                        'docs/csv-files',
                        'docs/redirects',
                    ],
                },
                {
                    label: 'Hosting and upkeep',
                    collapsed: true,
                    items: [
                        'docs/self-hosting',
                        'docs/cloud-hosting',
                        'docs/security',
                        'docs/backups',
                        'docs/updating',
                        'docs/availability',
                        'docs/monitor',
                        'docs/configuration',
                        'docs/commands',
                        'docs/troubleshooting',
                    ],
                },
                {
                    label: 'Developers',
                    collapsed: true,
                    items: [
                        'docs/api',
                        'docs/storefront-api',
                        'docs/admin-api',
                        'docs/webhooks',
                        'docs/modules',
                        'docs/connectors',
                        'docs/e2e',
                    ],
                },
                {
                    label: 'About the project',
                    collapsed: true,
                    items: ['docs/help-test', 'docs/how-slate-gets-built', 'docs/license', 'docs/trademarks'],
                },
            ],
        }),
    ],
});
