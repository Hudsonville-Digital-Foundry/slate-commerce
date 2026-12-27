import type { ImageMetadata } from 'astro';

import channels from './assets/shots/channels.webp';
import consignment from './assets/shots/consignment.webp';
import ebay from './assets/shots/ebay.webp';
import inventory from './assets/shots/inventory.webp';
import order from './assets/shots/order.webp';
import product from './assets/shots/product.webp';
import repair from './assets/shots/repair.webp';
import singles from './assets/shots/singles.webp';
import social from './assets/shots/social.webp';
import tcgplayer from './assets/shots/tcgplayer.webp';
import tradeIn from './assets/shots/trade-in.webp';
import wholesale from './assets/shots/wholesale.webp';
import wholesaleShop from './assets/shots/wholesale-shop.webp';

export interface Part {
    title: string;
    body: string;
    points: string[];
    image: ImageMetadata;
    alt: string;
    doc: string;
    link: string;
}

export interface UseCase {
    slug: string;
    /** Completes "Slate for ...", in the menu and on cards. */
    name: string;
    title: string;
    /** The big line at the top of the page. */
    headline: string;
    description: string;
    lede: string;
    /** One line for the card on the home page. */
    card: string;
    parts: Part[];
    /** What a shop like this will miss today. Each one is true of the current release. */
    missing: string[];
}

// Parts that several kinds of shop share. The words stay the same so that they stay true in one place.
const tradeIns: Part = {
    title: 'Buy from customers at the counter',
    body: 'Someone walks in with a box of things to sell. Make an offer in cash or store credit, with your usual rates already filled in. The moment they say yes, the items are in your stock.',
    points: [
        'Set what you pay by product type, condition, selling price, and how many you already have',
        'Save an offer while the customer thinks it over',
        'Things you’ve never sold before become draft products with their own SKU',
    ],
    image: tradeIn,
    alt: 'A trade-in offer in the admin, with each item, its selling price, and what the store pays in credit and in cash',
    doc: 'docs/trade-ins/',
    link: 'Trade-ins',
};

const consign: Part = {
    title: 'Sell on consignment without a spreadsheet',
    body: 'Take items in on an agreement, with a price and the owner’s share for each. When one sells, online or at a register that Slate follows, Slate adds up what you owe. You can retire the spreadsheet.',
    points: [
        'Start from your usual terms, and change them for one agreement or one item',
        'See who’s due a payment, and pay them in cash, by check, or as store credit',
        'When an agreement runs out, extend it or give the items back',
    ],
    image: consignment,
    alt: 'A consignment agreement in the admin, with its items, their prices, and the owner’s share of each',
    doc: 'docs/consignment/',
    link: 'Consignment',
};

const repairs: Part = {
    title: 'A repair bench that keeps customers posted',
    body: 'Take a device in, add labor and parts, and send the estimate. Your customer approves it and pays from their phone, then gets an email when it’s ready. That’s a lot fewer “is it done yet?” calls.',
    points: [
        'Every repair has its own page, which the customer opens without an account',
        'Take a deposit up front, and the rest at pickup',
        'Parts come out of your stock with the repair, and Slate tells you when to order more',
        'If a repair ends up costing more than they approved, Slate tells you',
    ],
    image: repair,
    alt: 'A repair in the admin, with its status, the labor and parts on the estimate, and what was paid',
    doc: 'docs/repairs/',
    link: 'Repairs',
};

const onEbay: Part = {
    title: 'List on eBay from the same stock',
    body: 'Pick the products you want on eBay. Slate keeps the price, stock, description, and pictures in step, and when something sells there, it comes off your stock everywhere.',
    points: [
        'A used item can be its own listing, with its own condition',
        'Add a percentage to every price to cover eBay’s fees',
        'eBay orders show up in the same list as all your others',
    ],
    image: ebay,
    alt: 'Listing a product on eBay from the admin, with its title, category, condition, and policies',
    doc: 'docs/ebay/',
    link: 'Selling on eBay',
};

const counter: Part = {
    title: 'In step with the register you have',
    body: 'Keep the register you already have. Slate shares products and stock with Square Point of Sale and Lightspeed Retail R-Series, and shows every sale you make in person next to your online orders.',
    points: [
        'When you ring something up at the counter, the count drops online too',
        'Slate holds an item while a shopper pays, so the last one can’t sell twice online',
        'You decide which system has the final say on prices, stock, or anything else',
    ],
    image: channels,
    alt: 'The order list in the admin, with orders from WooCommerce, Shopify, and a Lightspeed R-Series register in one list',
    doc: 'docs/sync/',
    link: 'Setting up sync',
};

const marketing: Part = {
    title: 'Tell people what came in',
    body: 'When something good comes in, say so. Plan posts for Facebook, Instagram, Threads, and Bluesky straight from a product, and email the customers who asked to hear from you.',
    points: [
        'A post can take its picture and link from the product',
        'Send a campaign to everyone, or to a group such as people who’ve bought before',
        'Slate emails people by itself when an item they were waiting for is back',
    ],
    image: social,
    alt: 'The social media calendar in the admin, with scheduled posts and an email campaign in one month',
    doc: 'docs/social-media/',
    link: 'Social media',
};

const noRegister = 'A register of its own. At the counter, Slate works with Square and Lightspeed R-Series.';
const usedGoodsLaw =
    'Identity checks and holding periods. Some states and cities ask for them when you buy used goods, and Slate doesn’t keep those records.';
const ownersPortal =
    'A page where consignment owners can follow their sales, bank transfers to them, and printed agreements.';
const untested =
    "A track record with real accounts. The parts that talk to eBay, Etsy, Square, text messages, and the payment services are new, and so far we've only tried them against stand-ins. You can help us test them.";

export const useCases: UseCase[] = [
    {
        slug: 'game-stores',
        name: 'game stores',
        title: 'Slate for game stores',
        headline: 'Run the card case, the shelves, and the website as one store.',
        description:
            'Trading card singles, trade-ins for store credit, consignment, repairs, and eBay from one stock count, for a game store that sells online and at the counter.',
        lede: 'A game store is really four businesses: singles, trade-ins, repairs, and everything on the shelf. Slate keeps all of it in one stock count, so your website knows what you sold at the counter an hour ago.',
        card: 'Singles, trade-ins, store credit, and repairs',
        parts: [
            {
                title: 'Singles without a second system',
                body: 'Look a card up, say how many you have in each condition, and it’s for sale. Every printing is a product and every condition is a variant, so your singles get stock, orders, and channels like everything else you sell.',
                points: [
                    'Look cards up in catalogs for Magic and Pokémon, and for many other games with a paid data service',
                    'With that service, your prices can follow the market once a day, within limits you set',
                    'Graded cards each get their own certification number and price',
                ],
                image: singles,
                alt: 'The singles list in the admin, with cards, their sets, conditions, prices, and stock',
                doc: 'docs/singles/',
                link: 'Trading card singles',
            },
            {
                ...tradeIns,
                body: 'Someone walks in with a binder. Make an offer in cash or store credit, with the numbers already filled in: your buying rules for cards, and your rates by type and condition for everything else. Once they say yes, it’s all in stock.',
                points: [
                    'Set what you pay for cards by game, rarity, condition, market price, and how many you have',
                    'Customers can spend their store credit at your online checkout',
                    'Bring credit balances over from your old system with a file',
                ],
            },
            {
                title: 'Sell on TCGplayer, and keep the keys',
                body: 'TCGplayer runs the marketplace and owns BinderPOS, a register for card shops. We don’t think one company should hold the place you sell, the counter you sell from, and the data from both. With Slate, your cards, prices, and customers live in your own database, and TCGplayer is one more place to list them.',
                points: [
                    'Slate makes the file with your stock and prices, and you upload it',
                    'Give Slate TCGplayer’s file, and what sold there comes off your stock',
                    'Keep a copy of each card back, in case one sells in both places',
                ],
                image: tcgplayer,
                alt: 'The TCGplayer page in the admin, with the cards that are about to be listed, how many of each, and their prices',
                doc: 'docs/tcgplayer/',
                link: 'Selling on TCGplayer',
            },
            repairs,
            consign,
            {
                ...onEbay,
                points: [
                    'For a trading card, Slate fills in the game, set, number, rarity, and condition for you',
                    'Add a percentage to every price to cover eBay’s fees',
                    'When a card sells at the counter, it goes off eBay too',
                ],
            },
            counter,
        ],
        missing: [
            noRegister,
            'A live connection to TCGplayer. It isn’t giving new software access, so stock and sales go back and forth in files.',
            usedGoodsLaw,
            untested,
        ],
    },
    {
        slug: 'music-shops',
        name: 'music shops',
        title: 'Slate for music shops',
        headline: 'Hang a guitar on the wall and list it online, and only sell it once.',
        description:
            'Repairs with estimates that customers approve online, trade-ins, consignment, and eBay listings from one stock count, for a music shop that sells online and in person.',
        lede: 'A used guitar is one of a kind. It can hang on your wall, sit on your website, and be listed on eBay all at once, as long as it only sells once. Slate sees to that, and looks after the repair bench and the consignment wall too.',
        card: 'Repairs, trade-ins, and consignment',
        parts: [
            repairs,
            {
                ...consign,
                body: 'Take an instrument in on an agreement, with a price and the owner’s share. When it sells, online or at a register that Slate follows, Slate adds up what you owe.',
            },
            tradeIns,
            {
                ...onEbay,
                body: 'Put an instrument on eBay as its own listing, with its own condition. When it sells in the shop or on your website, it comes off eBay too.',
            },
            {
                title: 'Show it and let people hear it',
                body: 'People want to hear an instrument before they buy it. A product’s gallery mixes photos, videos, and links to YouTube and Vimeo. Slate converts your videos so they play everywhere, and makes smaller pictures for phones.',
                points: [
                    'A video only downloads when a shopper plays it',
                    'Slate holds an instrument while a shopper pays, so it can’t sell twice online',
                    'Use a storefront of your own design, or a WordPress site with your theme',
                ],
                image: product,
                alt: 'The product page in the admin, with title, description, images, variants, status, and collections',
                doc: 'docs/products/',
                link: 'Products and collections',
            },
            counter,
        ],
        missing: [
            noRegister,
            'Marketplaces other than eBay and Etsy, such as ones made for instruments.',
            'Rentals and lessons.',
            ownersPortal,
            usedGoodsLaw,
            untested,
        ],
    },
    {
        slug: 'comic-and-collectibles-shops',
        name: 'comic and collectibles shops',
        title: 'Slate for comic and collectibles shops',
        headline: 'Put your only copy on sale everywhere, and only sell it once.',
        description:
            'One-of-a-kind stock on your website and eBay at once, trade-ins for cash or credit, consignment, and trading card singles, for a comic or collectibles shop.',
        lede: 'Most of what you sell, you have exactly one of. Slate lets that key issue, figure, or graded card sit on your website and on eBay at the same time, and takes it down everywhere the moment it sells.',
        card: 'One-of-a-kind stock, eBay, and buying from customers',
        parts: [
            onEbay,
            {
                title: 'One of each, sold once',
                body: 'Slate counts every item at each of your locations, and holds it while a shopper pays. Whether it sells online, on eBay, or at a register that Slate follows, it comes off the same count.',
                points: [
                    'Every change to an item’s stock is on record, with where it came from',
                    'Some locations can sell online, and others only in person',
                    'Keep things as drafts until you’ve photographed them',
                ],
                image: inventory,
                alt: 'The inventory list with each variant, its SKU, the count on hand, and the units promised to orders',
                doc: 'docs/inventory/',
                link: 'Stock and locations',
            },
            {
                ...tradeIns,
                body: 'When someone brings in a long box, make an offer in cash or store credit, item by item. Your usual rates are already filled in, and once they say yes, everything is in stock.',
            },
            consign,
            {
                title: 'Trading cards by condition',
                body: 'Look a card up, say how many you have in each condition, and it’s for sale. Graded cards each get their own certification number and price.',
                points: [
                    'Look cards up in catalogs for Magic and Pokémon, and for many other games with a paid data service',
                    'With that service, your prices can follow the market once a day, within limits you set',
                    'Set rules for what you pay when someone sells you cards',
                ],
                image: singles,
                alt: 'The singles list in the admin, with cards, their sets, conditions, prices, and stock',
                doc: 'docs/singles/',
                link: 'Trading card singles',
            },
            marketing,
        ],
        missing: [
            noRegister,
            'Pull lists for regular customers.',
            'A catalog of comics to look issues up in. Card catalogs are the only ones.',
            'Buying or selling a collection of comics as one lot. Lots only work for trading cards so far.',
            usedGoodsLaw,
            untested,
        ],
    },
    {
        slug: 'consignment-and-resale-stores',
        name: 'consignment and resale stores',
        title: 'Slate for consignment and resale stores',
        headline: 'Know whose it is, what it sold for, and who to pay.',
        description:
            'Consignment agreements, owner shares and payouts, buying outright for cash or store credit, and an online store with eBay, for a consignment or resale store.',
        lede: 'Every item on your floor has an owner, a share, and a date it has to sell by. Slate keeps track of all three, puts the item on your website, and tells you who to pay when it sells.',
        card: 'Owner shares, payouts, and store credit',
        parts: [
            consign,
            {
                title: 'Pay owners the way they like',
                body: 'Open the list of owners who are due a payment, and pay each one in cash, by check, or as store credit. Store credit lands on their account right away, and they can spend it at your online checkout.',
                points: [
                    'You choose how many days after a sale an owner gets paid, so a buyer can still return the item',
                    'If an item comes back, it comes off what you owe',
                    'Correct what you owe, with a reason, such as when an item got damaged',
                ],
                image: order,
                alt: 'An order in the admin with its items, discount, delivery, tax, total, customer, and tracking history',
                doc: 'docs/store-credit/',
                link: 'Store credit',
            },
            {
                ...tradeIns,
                title: 'Buy outright when that suits better',
                body: 'Sometimes it’s simpler to just buy the thing. Make an offer in cash or store credit, with your usual rates filled in, and it’s yours and in stock the moment the customer says yes.',
            },
            onEbay,
            marketing,
            counter,
        ],
        missing: [
            noRegister,
            ownersPortal,
            'Prices that drop by themselves the longer an item stays.',
            'Tags and labels printed from Slate.',
            usedGoodsLaw,
            untested,
        ],
    },
    {
        slug: 'repair-shops',
        name: 'shops with a repair bench',
        title: 'Slate for shops with a repair bench',
        headline: 'Run the repair bench and the store side by side.',
        description:
            'Repair tickets with estimates that customers approve and pay online, next to an online store, trade-ins, and one stock count, for bike, electronics, and other repair shops.',
        lede: 'Bikes, phones, consoles, or watches, the paperwork is the same. You take it in, quote it, wait for a yes, and let the customer know when it’s ready. Slate handles that part, right next to the store you already run.',
        card: 'Estimates, approvals, and payment from a phone',
        parts: [
            repairs,
            {
                title: 'Paid before it leaves the bench',
                body: 'Customers can pay a deposit once they approve and the rest when it’s ready, through the same payment services as your store. At the counter, you write down cash, a check, a register sale, or store credit.',
                points: [
                    'Every online payment is an order, so you refund it like any other',
                    'Tax labor and parts the way your state asks, and change it on any line',
                    'Customers see your terms before they approve',
                ],
                image: order,
                alt: 'An order in the admin with its items, discount, delivery, tax, total, customer, and tracking history',
                doc: 'docs/repairs/',
                link: 'Payments for repairs',
            },
            {
                ...tradeIns,
                title: 'Take the old one in trade',
                body: 'When a customer would rather upgrade than repair, make an offer in cash or store credit for the old one. Your usual rates are filled in, and it’s in stock the moment they say yes.',
            },
            {
                ...onEbay,
                title: 'Sell what you refurbish',
                body: 'Put a refurbished item on your website and on eBay as its own listing, with its own condition. When it sells in one place, it comes off the other.',
            },
            counter,
            marketing,
        ],
        missing: [noRegister, 'Appointments, technician schedules, and time tracking.', untested],
    },
    {
        slug: 'food-and-drink-makers',
        name: 'food and drink makers',
        title: 'Slate for small food and drink makers',
        headline: 'Sell cases to shops and single bottles to everyone else.',
        description:
            'Wholesale prices by the case for shops and single units for the public, from the same products and the same stock, for small food and drink makers.',
        lede: 'Shops want it by the case at their price. Everyone else wants one bottle at yours. Slate sells to both from the same shelf and the same website, so you don’t have a second store to keep in step.',
        card: 'Wholesale by the case, and single units for the public',
        parts: [
            {
                title: 'Wholesale prices only for the shops you approve',
                body: 'Add a business and the people who order for it. When they sign in to your shop, they see their prices and pay them. Everyone else sees the usual ones, and never knows the difference.',
                points: [
                    'Give a price list a percentage off, or set a price for each product',
                    'Give one business its own deal, and let it follow your list for the rest',
                    'Shops can apply for an account on your website, and you approve them',
                    'Let the ones you trust pay later, such as in 30 days',
                ],
                image: wholesale,
                alt: 'A wholesale price list in the admin, with 30 percent off and case quantities for two products',
                doc: 'docs/wholesale/',
                link: 'Wholesale',
            },
            {
                title: 'Cases for shops, singles for everyone else',
                body: 'Tell Slate how many units are in a case, and shops can only order whole cases. Stock and prices still count single units, so the same bottles sell one at a time to everyone else.',
                points: [
                    'Drop the price once an order reaches a quantity',
                    'Set a smallest quantity for each product',
                    'Both kinds of customer buy from one count of the shelf',
                ],
                image: wholesaleShop,
                alt: 'A shop on Slate as a signed-in business sees it, with wholesale prices and case quantities',
                doc: 'docs/wholesale/',
                link: 'Price lists and cases',
            },
            {
                title: 'Tax that knows who is exempt',
                body: 'When a business gives you a resale certificate, mark its account. Its orders carry no tax and keep the certificate’s number. For everyone else, use your own rates, or have the tax worked out for every address.',
                points: [
                    'Set delivery rates by country, weight, and order size',
                    'Buy and print shipping labels from the order',
                    'With automatic tax, exempt sales still show in your tax reports',
                ],
                image: order,
                alt: 'An order in the admin with its items, discount, delivery, tax, total, customer, and tracking history',
                doc: 'docs/checkout/',
                link: 'Checkout, delivery, and tax',
            },
            {
                ...marketing,
                title: 'Tell people about the new batch',
            },
            {
                ...counter,
                title: 'In step with your market stall or tasting room',
                body: 'If you sell in person with Square Point of Sale or Lightspeed Retail R-Series, Slate shares products and stock with it, and shows those sales next to your online orders.',
            },
        ],
        missing: [
            'Age checks at checkout, and the shipping rules for alcohol.',
            'Batch numbers, best-before dates, and recalls.',
            untested,
        ],
    },
];
