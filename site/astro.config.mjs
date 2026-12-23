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
            description: 'An open source store you run on your own server, familiar to anyone who has used Shopify.',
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
                        'docs/install',
                        'docs/shopify',
                        'docs/woocommerce',
                        'docs/license',
                    ],
                },
                {
                    label: 'Running your store',
                    items: [
                        'docs/products',
                        'docs/inventory',
                        'docs/checkout',
                        'docs/orders',
                        'docs/staff',
                        'docs/redirects',
                    ],
                },
                {
                    label: 'Payments and channels',
                    items: [
                        'docs/stripe',
                        'docs/paypal',
                        'docs/square',
                        'docs/sync',
                        'docs/google-shopping',
                        'docs/wordpress',
                    ],
                },
                {
                    label: 'Developers',
                    items: [
                        'docs/storefronts',
                        'docs/storefront-sdk',
                        'docs/astro-starter',
                        'docs/api',
                        'docs/modules',
                        'docs/e2e',
                    ],
                },
            ],
        }),
    ],
});
