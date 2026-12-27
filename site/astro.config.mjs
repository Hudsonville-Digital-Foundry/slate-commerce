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
            sidebar: [
                {
                    label: 'Start here',
                    items: [
                        { label: 'Introduction', slug: 'docs' },
                        'docs/status',
                        'docs/trying-slate',
                        'docs/help-test',
                        'docs/install',
                        'docs/setup',
                    ],
                },
                {
                    label: 'Moving to Slate',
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
                    label: 'Running your store',
                    items: [
                        'docs/products',
                        'docs/bundles',
                        'docs/inventory',
                        'docs/singles',
                        'docs/tcgplayer',
                        'docs/orders',
                        'docs/shipping-labels',
                        'docs/bambuddy',
                        'docs/printago',
                        'docs/customers',
                        'docs/store-credit',
                        'docs/rewards',
                        'docs/trade-ins',
                        'docs/consignment',
                        'docs/repairs',
                        'docs/repair-parts',
                        'docs/repair-guides',
                        'docs/reviews',
                        'docs/checkout',
                        'docs/discounts',
                        'docs/wholesale',
                        'docs/subscriptions',
                        'docs/emails',
                        'docs/marketing',
                        'docs/texts',
                        'docs/social-media',
                        'docs/reports',
                        'docs/staff',
                        'docs/stores',
                    ],
                },
                {
                    label: 'Payments',
                    items: ['docs/stripe', 'docs/paypal', 'docs/stripe-tax'],
                },
                {
                    label: 'Selling in more places',
                    items: [
                        'docs/square',
                        'docs/google-shopping',
                        'docs/ebay',
                        'docs/etsy',
                        'docs/sync',
                        'docs/sync-rules',
                        'docs/sync-monitoring',
                    ],
                },
                {
                    label: 'Your shop',
                    items: [
                        'docs/storefronts',
                        'docs/website',
                        'docs/events',
                        'docs/wallet-tickets',
                        'docs/hosting',
                        'docs/astro-starter',
                        'docs/storefront-sdk',
                        'docs/wordpress',
                    ],
                },
                {
                    label: 'Hosting Slate',
                    items: [
                        'docs/self-hosting',
                        'docs/cloud-hosting',
                        'docs/availability',
                        'docs/backups',
                        'docs/security',
                    ],
                },
                {
                    label: 'Looking after the server',
                    items: [
                        'docs/updating',
                        'docs/configuration',
                        'docs/images',
                        'docs/commands',
                        'docs/monitor',
                        'docs/troubleshooting',
                    ],
                },
                {
                    label: 'Developers',
                    items: [
                        'docs/api',
                        'docs/storefront-api',
                        'docs/admin-api',
                        'docs/webhooks',
                        'docs/modules',
                        'docs/connectors',
                        'docs/e2e',
                        'docs/license',
                        'docs/trademarks',
                    ],
                },
            ],
        }),
    ],
});
