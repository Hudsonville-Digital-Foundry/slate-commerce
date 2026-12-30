import type { Can, Permission } from '@/lib/access';
import { entryOf, groups } from '@/lib/menu';
import { button, card, field, type Found, menuItem, menuLink, openDialog, shown } from '@/lib/practice/find';
import { orderIds, variantIds, type World } from '@/lib/practice/store';

/** Where someone is, for a step to look at. */
export interface Now {
    world: World;
    /** The page that is open, by its real address and without a query. */
    path: string;
}

export interface Step {
    title: string;
    text: string | (() => string);
    /** A list below the text. */
    points?: string[];
    /** The page it is about, by its real address. Empty for the one that the step before led to. */
    page: string;
    /** What to point at. */
    at?: () => Found | Found[];
    /** What to type or choose there. */
    type?: () => string;
    /** Whether they did it. A step without this has a button to go on. */
    until?: (now: Now) => boolean;
    /**
     * What is lost when they leave: a dialog that they opened, or a form that they began to
     * fill in. They then start over from the last step without one.
     */
    within?: 'dialog' | 'form';
}

export interface Lesson {
    id: string;
    title: string;
    about: string;
    minutes: number;
    needs: Permission[];
    /** The module that has to be on. */
    desk?: string;
    steps: (who: Who) => Step[];
}

interface Who {
    can: Can;
    desks: string[];
}

const dialogOpen = () => openDialog() !== null;
const has = (label: string, value: string) => () => field(label)?.value.trim() === value;
const orderOf = ({ world }: Now, id: number) => world.orders.find((order) => order.id === id);
const parcel = `/admin/orders/${orderIds.parcel}`;
const byHand = `/admin/orders/${orderIds.byHand}`;
const broken = `/admin/orders/${orderIds.broken}`;

/** Type this there, and go on once it says so. */
const typing = (label: string, value: string): Pick<Step, 'at' | 'type' | 'until'> => ({
    at: () => field(label),
    type: () => value,
    until: has(label, value),
});

// Someone may weigh in another unit than ounces.
const weights: Record<string, string> = { oz: '39', lb: '2.4', g: '1100', kg: '1.1' };
const unit = () => field('Unit of the weight')?.value ?? 'oz';
const weight = () => weights[unit()] ?? '39';

/** What the parts of the menu are for, in the words of the menu. */
export const areas: Record<string, string> = {
    Reports: 'what sold, and how the shop is doing.',
    Orders: 'everything customers bought, and what still has to go out.',
    Products: 'what you sell, with its collections, stock, and reviews.',
    Inventory: 'how many you have of everything.',
    Collections: 'groups of products on your website.',
    Reviews: 'what customers think. You decide what goes on the website.',
    Singles: 'trading cards, sold one by one.',
    'Trade-ins': 'things customers sell to you, for cash or store credit.',
    Consignment: 'things you sell for someone else, and what you owe them.',
    Repairs: 'devices that customers leave with you, plus parts and repair guides.',
    Prints: '3D prints that belong to an order.',
    Rewards: 'points customers earn, and what they can spend them on.',
    Subscriptions: 'customers who get the same thing again and again.',
    Events: "who's coming to your events, and checking them in at the door.",
    Customers: 'who buys from you, with their orders and store credit.',
    Wholesale: 'businesses that buy from you at their own prices.',
    Discounts: 'codes and sales.',
    Marketing: 'emails, texts, and social posts.',
    Website: 'your pages, blog posts, redirects, and the look of your checkout.',
    'Site files': 'the files of your website.',
    Settings: 'delivery, tax, locations, email, and stores.',
    Delivery: 'what shipping costs, and where you ship to.',
    Modules: 'extra features and payment methods you can switch on.',
    Sync: 'keeping Slate in step with Shopify, Lightspeed, eBay, and others.',
    Import: 'bringing in products, customers, and orders.',
    Staff: 'who works here, and what they can do.',
    System: 'updates, backups, the system monitor, image storage, and API keys.',
};

/** Goes over the parts of the menu that someone has, a few at a time. */
function menuSteps({ can, desks }: Who): Step[] {
    const labels = groups
        .flatMap(({ areas: all }) => all.flatMap((area) => entryOf(area, can, desks)?.label ?? []))
        .filter((label) => areas[label]);
    const steps: Step[] = [];

    for (let i = 0; i < labels.length; i += 4) {
        const some = labels.slice(i, i + 4);
        steps.push({
            title: i === 0 ? "What's in your menu" : "There's more in your menu",
            text:
                i === 0
                    ? 'You only see what you can use, so a colleague may have a longer or shorter menu than you.'
                    : 'You can always come back to these. No need to remember them all.',
            points: some.map((label) => `${label}: ${areas[label]}`),
            page: '/admin',
            at: () => some.map(menuLink),
        });
    }

    return steps;
}

export const lessons: Lesson[] = [
    {
        id: 'look-around',
        title: 'Look around',
        about: 'Where everything is, and what the parts of your menu are for.',
        minutes: 2,
        needs: [],
        steps: (who) => [
            {
                title: 'This is a practice store',
                text: 'It looks and works like the real one, but the orders and customers are made up. Click anything you like. Nothing you do here reaches your store, and nobody gets an email.',
                page: '/admin',
            },
            {
                title: 'Home',
                text: "This is where you land when you sign in. It shows what's waiting for someone, and you can select a number to see what's behind it.",
                page: '/admin',
                at: () => shown('dl'),
            },
            ...menuSteps(who),
            {
                title: 'Your own account',
                text: 'Select your name to change your password, choose which emails you get, and add a second step to signing in.',
                page: '/admin',
                at: () => menuItem('/admin/account'),
            },
            {
                title: 'Come back any time',
                text: "The button for this tour stays at the bottom of the menu. What's new is right next to it, for when you want to read up on an update.",
                page: '/admin',
                at: () => menuItem('/admin/practice'),
            },
        ],
    },
    {
        id: 'send-order',
        title: 'Pack and send an order',
        about: 'Take an order from the moment it comes in until it leaves the building.',
        minutes: 5,
        needs: ['orders.view', 'orders.send'],
        steps: () => [
            {
                title: "There's work to do",
                text: 'Say you just came in for the day. Home shows how many orders are waiting to go out. Select Orders to send.',
                page: '/admin',
                at: () => button('Orders to send'),
                until: ({ path }) => path.startsWith('/admin/orders'),
            },
            {
                title: 'Open the order',
                text: "These two are paid for, but they haven't been sent. Open #1042 first.",
                page: '/admin/orders',
                at: () => button('#1042'),
                until: ({ path }) => path === parcel,
            },
            {
                title: 'Get the items',
                text: 'This is what Robin bought: two mugs and a notebook. In your real shop, this is when you walk to the shelf. Check each one as you go, because the wrong color is easy to grab.',
                page: parcel,
                at: () => card('Items'),
            },
            {
                title: "See who it's for",
                text: 'Here is where it goes. If the customer or a colleague left a note, read it before you close the box.',
                page: parcel,
                at: () => card('Customer'),
            },
            {
                title: 'Pack it',
                text: "Imagine you wrapped the mugs, put everything in a medium box, and closed it up. Now it needs a label, so select Buy shipping label. (If your shop doesn't buy labels through Slate, you won't have this button. We'll get to that.)",
                page: parcel,
                at: () => button('Buy shipping label'),
                until: dialogOpen,
            },
            {
                title: 'Measure the box',
                text: "Your tape measure says 10 by 8 by 6 inches. That's the medium box, so choose it. If you ever use a box that isn't in the list, choose Another size and type what you measured.",
                page: parcel,
                within: 'dialog',
                at: () => field('Box'),
                type: () => 'Medium box (10 × 8 × 6 in)',
                until: () => {
                    const box = field('Box') as HTMLSelectElement | undefined;

                    return box?.selectedOptions[0]?.text.startsWith('Medium') ?? false;
                },
            },
            {
                title: 'Weigh it',
                text: () =>
                    `Slate guessed the weight from what's inside, but it can't know how much padding you used. Put the box on the scale. It says ${weight()} ${unit()}, so type ${weight()}. When this is too low, the carrier charges you more later.`,
                page: parcel,
                within: 'dialog',
                at: () => field('Weight with the box'),
                type: weight,
                until: () => has('Weight with the box', weight())(),
            },
            {
                title: 'Ask for prices',
                text: 'Now see what the carriers charge for a box like this.',
                page: parcel,
                within: 'dialog',
                at: () => button('See prices'),
                until: () => !!shown('input[name=rate]'),
            },
            {
                title: 'Choose a service',
                text: 'It says at the top what the customer paid for delivery. The cheapest one that gets there in time is usually right. Pick one, then go on.',
                page: parcel,
                within: 'dialog',
                at: () => shown('fieldset'),
            },
            {
                title: 'Buy the label',
                text: "In the real store, this is when it costs money, and the customer gets an email with the tracking number. Here it's free, and nobody hears about it.",
                page: parcel,
                within: 'dialog',
                at: () => button(/^Buy label/),
                until: (now) => (orderOf(now, orderIds.parcel)?.labels.length ?? 0) > 0,
            },
            {
                title: 'Print the label',
                text: 'The label is here, next to its tracking number. Select Print.',
                page: parcel,
                at: () => button('Print'),
                until: () => !!button("It's on the box"),
            },
            {
                title: 'Stick it on the box',
                text: "This is a pretend label, so there's nothing in your printer. In real life you'd print it, stick it on the largest side, and keep the barcode flat.",
                page: parcel,
                within: 'dialog',
                at: () => button("It's on the box"),
                until: () => openDialog() === null,
            },
            {
                title: "It's on its way",
                text: 'Buying the label marked the order as sent and took the items off your stock. All that is left is handing the box to the carrier.',
                page: parcel,
                at: () => card('History'),
            },
            {
                title: 'One more, without a label',
                text: 'Sometimes you already have the postage, because you bought it at the post office for example. Go back to the orders.',
                page: parcel,
                at: () => button('Orders'),
                until: ({ path }) => path === '/admin/orders',
            },
            {
                title: "Open Sam's order",
                text: "#1041 still isn't sent. Open it.",
                page: '/admin/orders',
                at: () => button('#1041'),
                until: ({ path }) => path === byHand,
            },
            {
                title: 'Send it yourself',
                text: 'You packed the candle and paid at the post office. Select Send items to tell Slate.',
                page: byHand,
                at: () => button('Send items'),
                until: dialogOpen,
            },
            {
                title: 'Who carries it?',
                text: 'Type the name of the carrier. This one went with USPS.',
                page: byHand,
                within: 'dialog',
                ...typing('Carrier', 'USPS'),
            },
            {
                title: 'Add the tracking number',
                text: "It's on your receipt: 94001041. The customer gets it in their email, so copy it with care.",
                page: byHand,
                within: 'dialog',
                ...typing('Tracking number', '94001041'),
            },
            {
                title: 'Send it off',
                text: 'If you only had part of the order, you could lower the quantity at the top and send the rest later. This is all of it, so finish up.',
                page: byHand,
                within: 'dialog',
                at: () => button('Mark as sent and email the customer'),
                until: (now) => orderOf(now, orderIds.byHand)?.fulfillment_status === 'fulfilled',
            },
            {
                title: 'Nothing left to send',
                text: "Both orders are out the door. That's the whole job, and it goes the same way in the real store.",
                page: byHand,
                at: () => card('History'),
            },
        ],
    },
    {
        id: 'count-stock',
        title: 'Correct your stock',
        about: "Fix the number when the shelf and Slate don't agree.",
        minutes: 2,
        needs: ['inventory.view', 'inventory.count'],
        steps: () => [
            {
                title: 'What you have',
                text: "This is how many you have of everything. When it says some are held, someone bought those, and they're waiting to be sent.",
                page: '/admin/inventory',
                at: () => shown('table'),
            },
            {
                title: "The shelf doesn't agree",
                text: 'Slate says there are 12 camp mugs. You count 9, because someone knocked over a shelf. Select the 12.',
                page: '/admin/inventory',
                at: () => button(/^12 on hand/),
                until: dialogOpen,
            },
            {
                title: 'Type what you counted',
                text: 'Count everything on the shelf, also the ones that are held for an order. Type 9.',
                page: '/admin/inventory',
                within: 'dialog',
                ...typing('Units on the shelf', '9'),
            },
            {
                title: 'Say why',
                text: 'Type Damaged. In three months, someone will wonder where those mugs went, and it may be you.',
                page: '/admin/inventory',
                within: 'dialog',
                ...typing('Reason', 'Damaged'),
            },
            {
                title: 'Save it',
                text: "In the real store, your website and everything you sync with get the new number too, so you don't sell a mug you don't have.",
                page: '/admin/inventory',
                within: 'dialog',
                at: () => button('Save'),
                until: ({ world }) =>
                    world.variants.find(({ id }) => id === variantIds.mug)?.levels?.[0]?.on_hand === 9,
            },
            {
                title: 'Look back',
                text: 'Select the mug to see everything that ever happened to its stock.',
                page: '/admin/inventory',
                at: () => button('Enamel camp mug'),
                until: ({ path }) => path === `/admin/inventory/${variantIds.mug}`,
            },
            {
                title: 'Every change is here',
                text: 'It shows who changed the number, when, and why. Sales and shipments show up here by themselves.',
                page: `/admin/inventory/${variantIds.mug}`,
                at: () => shown('table'),
            },
        ],
    },
    {
        id: 'refund-order',
        title: 'Refund an order',
        about: 'Give a customer some or all of their money back.',
        minutes: 2,
        needs: ['orders.view', 'orders.refund'],
        steps: () => [
            {
                title: 'Something broke on the way',
                text: "Noor writes that one of the two mugs came in pieces. You'll give the money for that one back. Open #1039.",
                page: '/admin/orders',
                at: () => button('#1039'),
                until: ({ path }) => path === broken,
            },
            {
                title: 'Start the refund',
                text: 'The mugs were $18 each. Select Refund.',
                page: broken,
                at: () => button('Refund'),
                until: dialogOpen,
            },
            {
                title: 'Choose how much',
                text: 'It starts with everything the customer paid. You only want one mug, so type 18.',
                page: broken,
                within: 'dialog',
                ...typing('Amount', '18'),
            },
            {
                title: 'Put it back on sale?',
                text: "When someone returns something you can sell again, say how many here, and they go back in stock. A broken mug doesn't, so leave it at 0.",
                page: broken,
                within: 'dialog',
                at: () => shown('fieldset'),
            },
            {
                title: 'Say why',
                text: 'Type Arrived broken. Only staff see this.',
                page: broken,
                within: 'dialog',
                ...typing('Reason', 'Arrived broken'),
            },
            {
                title: 'Give it back',
                text: "In the real store, the money goes back to the card they paid with. You can't undo that, so have one last look at the amount.",
                page: broken,
                within: 'dialog',
                at: () => button(/^Refund/),
                until: (now) => (orderOf(now, orderIds.broken)?.refunds.length ?? 0) > 0,
            },
            {
                title: "That's it",
                text: 'The order remembers what you gave back, when, and why. Noor would have an email about it by now.',
                page: broken,
                at: () => card('History'),
            },
        ],
    },
    {
        id: 'add-product',
        title: 'Add a product',
        about: 'Put something new in your shop, with its price and stock.',
        minutes: 3,
        needs: ['products.view', 'products.edit'],
        steps: ({ can }) => [
            {
                title: 'Everything you sell',
                text: "A box of speckled mugs came in, and you've never sold them before. Select Add product.",
                page: '/admin/products',
                at: () => button('Add product'),
                until: ({ path }) => path === '/admin/products/create',
            },
            {
                title: 'Give it a name',
                text: 'Type Speckled mug. Use the words that people would search for.',
                page: '/admin/products/create',
                ...typing('Title', 'Speckled mug'),
            },
            {
                title: 'Set the price',
                text: 'Type 24. If a product comes in sizes or colors, Add option gives each one its own price and stock.',
                page: '/admin/products/create',
                within: 'form',
                ...typing('Price', '24'),
            },
            {
                title: 'Put it on sale',
                text: "While it's a draft, only you can see it. That's handy when you still need photos. Choose Active to put it in your shop.",
                page: '/admin/products/create',
                within: 'form',
                at: () => field('Status'),
                type: () => 'Active',
                until: has('Status', 'active'),
            },
            {
                title: 'Save it',
                text: 'In the real store, shoppers would find it on your website from now on.',
                page: '/admin/products/create',
                within: 'form',
                at: () => button('Save'),
                until: ({ path }) => /^\/admin\/products\/\d+$/.test(path),
            },
            {
                title: "It's in your shop",
                text: can('inventory.count')
                    ? "You can change anything here later. Slate doesn't know yet how many you have, so shoppers can't buy it. You set that on the Inventory page, which is what Correct your stock is about."
                    : "You can change anything here later. Slate doesn't know yet how many you have, so shoppers can't buy it until someone counts them.",
                page: '',
            },
        ],
    },
    {
        id: 'take-trade-in',
        title: 'Take a trade-in',
        about: 'Make an offer for what a customer brings, and pay in store credit.',
        minutes: 3,
        needs: ['tradeins.view', 'tradeins.take'],
        desk: 'trade_ins',
        steps: () => [
            {
                title: 'Someone at the counter',
                text: 'Sam wants to trade in a Pocket Player handheld. Select New offer.',
                page: '/admin/trade-ins',
                at: () => button('New offer'),
                until: ({ path }) => path === '/admin/trade-ins/create',
            },
            {
                title: "Find what they've got",
                text: 'You can scan the barcode or type a part of the name. Type pocket.',
                page: '/admin/trade-ins/create',
                ...typing('Name, SKU, or barcode', 'pocket'),
            },
            {
                title: 'Look it up',
                text: 'Select Find, and then the handheld.',
                page: '/admin/trade-ins/create',
                within: 'form',
                at: () => button(/^Pocket Player handheld/) ?? button('Find'),
                until: () => !!button(/^Remove Pocket Player/),
            },
            {
                title: 'Check the offer',
                text: 'Slate works out what you pay from your own rates. If this one has a cracked screen, you can lower the amounts by hand. Store credit is worth a little more, because it comes back to your shop.',
                page: '/admin/trade-ins/create',
                within: 'form',
                at: () => card('Items'),
            },
            {
                title: 'Who is it from?',
                text: 'Now find the customer. Type sam.',
                page: '/admin/trade-ins/create',
                within: 'form',
                ...typing('Name, email, phone, or number', 'sam'),
            },
            {
                title: 'Choose the customer',
                text: 'Select Find next to it, and then Sam. For someone new, you would select New customer.',
                page: '/admin/trade-ins/create',
                within: 'form',
                at: () => {
                    const customers = card('Customer');

                    return (
                        [...(customers?.querySelectorAll('li button') ?? [])][0] ??
                        [...(customers?.querySelectorAll('button') ?? [])].find((each) => each.textContent === 'Find')
                    );
                },
                until: () => !!button('Change'),
            },
            {
                title: 'Save the offer',
                text: 'Saving it first means you can come back to it, for when the customer wants to think about it over a coffee.',
                page: '/admin/trade-ins/create',
                within: 'form',
                at: () => button('Save offer'),
                until: ({ path }) => /^\/admin\/trade-ins\/\d+$/.test(path),
            },
            {
                title: 'Sam says yes',
                text: 'Sam takes the store credit. Select Pay in store credit.',
                page: '',
                at: () => button('Pay in store credit'),
                until: dialogOpen,
            },
            {
                title: 'Make sure',
                text: "Have the item in your hands before you select this, because it can't be undone.",
                page: '',
                within: 'dialog',
                at: () => button('Pay in store credit'),
                until: ({ world }) => world.tradeIns.at(-1)?.status === 'accepted',
            },
            {
                title: 'All done',
                text: 'The handheld is in your stock, and Sam has the credit to spend, in the shop or online.',
                page: '',
            },
        ],
    },
    {
        id: 'take-repair',
        title: 'Take in a repair',
        about: "Write down what's wrong, make an estimate, and ask the customer.",
        minutes: 4,
        needs: ['repairs.view', 'repairs.work'],
        desk: 'repairs',
        steps: () => [
            {
                title: 'Something needs fixing',
                text: "Robin brings in a handheld that won't charge. Select New repair.",
                page: '/admin/repairs',
                at: () => button('New repair'),
                until: ({ path }) => path === '/admin/repairs/create',
            },
            {
                title: 'What is it?',
                text: 'Type Pocket Player. For your real repairs, add the serial number too, so nobody gets the wrong one back.',
                page: '/admin/repairs/create',
                ...typing('What is it?', 'Pocket Player'),
            },
            {
                title: "What's wrong with it?",
                text: "Type Won't charge. Write it the way the customer says it.",
                page: '/admin/repairs/create',
                within: 'form',
                ...typing('What is wrong with it?', "Won't charge"),
            },
            {
                title: 'Whose is it?',
                text: 'Type robin to find the customer.',
                page: '/admin/repairs/create',
                within: 'form',
                ...typing('Name, email, phone, or number', 'robin'),
            },
            {
                title: 'Choose the customer',
                text: 'Select Find next to it, and then Robin.',
                page: '/admin/repairs/create',
                within: 'form',
                at: () => {
                    const customers = card('Customer');

                    return (
                        [...(customers?.querySelectorAll('li button') ?? [])][0] ??
                        [...(customers?.querySelectorAll('button') ?? [])].find((each) => each.textContent === 'Find')
                    );
                },
                until: () => !!button('Change'),
            },
            {
                title: 'Save the repair',
                text: 'In the real store, Robin gets a link by email to follow the repair.',
                page: '/admin/repairs/create',
                within: 'form',
                at: () => button('Save repair'),
                until: ({ path }) => /^\/admin\/repairs\/\d+$/.test(path),
            },
            {
                title: 'Make an estimate',
                text: "You had a look, and it's the charging port. Select Add labor.",
                page: '',
                at: () => button('Add labor'),
                until: () => !!field('Work'),
            },
            {
                title: 'What does it cost?',
                text: 'Type 45 as the price of the work.',
                page: '',
                within: 'form',
                ...typing('Price', '45'),
            },
            {
                title: 'Save your changes',
                text: 'You have to save before you can go on with the repair.',
                page: '',
                within: 'form',
                at: () => button('Save repair'),
                until: ({ world }) => (world.repairs.at(-1)?.items.length ?? 0) > 0,
            },
            {
                title: 'Ask the customer',
                text: 'Change the status to Waiting for approval.',
                page: '',
                at: () => field('Status'),
                type: () => 'Waiting for approval',
                until: has('Status', 'estimated'),
            },
            {
                title: 'Send the estimate',
                text: 'In the real store, Robin gets an email with the price, and can say yes or no from their phone.',
                page: '',
                within: 'form',
                at: () => button('Change status'),
                until: ({ world }) => world.repairs.at(-1)?.status === 'estimated',
            },
            {
                title: 'From here on',
                text: 'Once they say yes, change the status as the work goes along. When you choose Ready to pick up, they hear about it, and you can take their payment here.',
                page: '',
                at: () => card('Payments'),
            },
        ],
    },
    {
        id: 'add-staff',
        title: 'Add someone to your team',
        about: 'Give a colleague their own account, with only what they need.',
        minutes: 2,
        needs: ['staff.manage'],
        steps: () => [
            {
                title: 'Everyone gets their own account',
                text: "Sharing a password is easy until someone leaves. You've hired Jamie to pack orders, so select Add staff.",
                page: '/admin/staff',
                at: () => button('Add staff'),
                until: dialogOpen,
            },
            {
                title: 'Who is it?',
                text: 'Type Jamie.',
                page: '/admin/staff',
                within: 'dialog',
                ...typing('Name', 'Jamie'),
            },
            {
                title: 'Where can you reach them?',
                text: 'Type jamie@example.com. Their invitation goes there.',
                page: '/admin/staff',
                within: 'dialog',
                ...typing('Email', 'jamie@example.com'),
            },
            {
                title: 'What can they do?',
                text: "Fulfillment is for people who pack orders and work at the counter. They can't change prices or give refunds. When none of these fits, you can make your own under Roles.",
                page: '/admin/staff',
                within: 'dialog',
                at: () => field('Role'),
            },
            {
                title: 'Invite them',
                text: 'In the real store, Jamie gets an email to choose a password. The first time they sign in, they get this tour too, with the lessons that fit their role.',
                page: '/admin/staff',
                within: 'dialog',
                at: () => button('Send invitation'),
                until: ({ world }) => world.staff.length > 2,
            },
            {
                title: 'Jamie is on the list',
                text: "You can change someone's role or remove them here whenever you need to.",
                page: '/admin/staff',
                at: () => shown('table'),
            },
        ],
    },
];

/** The lessons about what someone can do, in the order to take them. */
export function lessonsFor({ can, desks }: Who) {
    return lessons.filter(({ needs, desk }) => can(...needs) && (!desk || desks.includes(desk)));
}
