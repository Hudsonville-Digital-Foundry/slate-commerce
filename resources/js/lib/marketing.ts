export interface Flow {
    id: number;
    store_id: number;
    kind: string;
    active: boolean;
    audience: 'subscribers' | 'everyone';
}

export interface Results {
    /** Null for emails that were deleted since. */
    step_id: number | null;
    campaign_id?: number | null;
    sent: number;
    clicked: number;
    unsubscribed: number;
    orders: number;
    sales: number;
}

interface FlowKind {
    name: string;
    description: string;
    /** Who gets the emails, apart from whether they agreed to them. */
    who: string;
    /** What follows a delay, such as "1 day after they left". */
    after: string;
    /** What the delay counts from. */
    counts: string;
    /** When the first email shows up. */
    empty: string;
    /** What Slate puts below the text by itself. */
    shows: string;
    button: string;
}

const kinds: Record<string, FlowKind> = {
    abandoned_cart: {
        name: 'Abandoned carts',
        description: "Emails shoppers who got to the checkout and didn't pay.",
        who: 'Shoppers who are signed in or left their email address at checkout, and',
        after: 'after they left',
        counts: 'Counted from the last time they changed their cart. At least 15 minutes.',
        empty: 'someone leaves a cart behind',
        shows: 'The items in the cart come below it.',
        button: 'Go to checkout',
    },
    welcome: {
        name: 'Welcome',
        description: 'Greets people who sign up for your emails.',
        who: '',
        after: 'after they signed up',
        counts: 'Counted from when they agreed to marketing emails. 0 sends it right away.',
        empty: 'someone signs up',
        shows: '',
        button: 'Visit the shop',
    },
    after_purchase: {
        name: 'After a purchase',
        description: 'Thanks people for an order, and shows what else they might like.',
        who: 'People who ordered on your storefront, and',
        after: 'after they paid',
        counts: 'Counted from when they paid.',
        empty: 'someone orders',
        shows: '',
        button: 'Visit the shop',
    },
    review_request: {
        name: 'Review requests',
        description: 'Asks customers to review what they bought.',
        who: 'People whose order was sent, and',
        after: 'after the order was sent',
        counts: 'Counted from when the last parcel left. Give it time to arrive.',
        empty: 'an order was sent',
        shows: "The products that they haven't reviewed yet come below it.",
        button: 'Write a review',
    },
    win_back: {
        name: 'Win back',
        description: "Writes to customers who haven't ordered for a while.",
        who: 'Customers who have ordered before, and',
        after: 'after their last order',
        counts: 'Counted from their last order, wherever they bought it.',
        empty: 'a customer stays away for that long',
        shows: '',
        button: "See what's new",
    },
    birthday: {
        name: 'Birthdays',
        description: 'Wishes customers a happy birthday. They can enter it in their account, or you can under Rewards.',
        who: 'Customers whose birthday you know, and',
        after: 'after 9 in the morning on their birthday',
        counts: 'Counted from 9 in the morning on their birthday, in the time zone of your store. Up to 30 days.',
        empty: 'a customer has their birthday',
        shows: '',
        button: 'Visit the shop',
    },
    back_in_stock: {
        name: 'Back in stock',
        description: 'Tells shoppers who asked that a product is back.',
        who: '',
        after: '',
        counts: '',
        empty: 'a product that someone waits for is back',
        shows: '{product} becomes the name of the product, which also comes below the text.',
        button: 'Go to the product',
    },
    new_copy: {
        name: 'New copies',
        description:
            'Tells shoppers who asked that you have a copy of a card, or of something else that comes and goes.',
        who: '',
        after: '',
        counts: '',
        empty: 'a copy comes in that someone waits for',
        shows: '{product} becomes the name and the state of the copy, such as Lightning Bolt, PSA 9. It also comes below the text.',
        button: 'Take a look',
    },
};

/** Whether a flow sends the one email that a shopper asked for. */
export const isAskedFor = (kind: string) => kind === 'back_in_stock' || kind === 'new_copy';

/** What the admin says about a kind of flow. A newer version of Slate may have made one that this one doesn't know. */
export function describeFlow(kind: string): FlowKind {
    return (
        kinds[kind] ?? {
            name: kind,
            description: '',
            who: 'People who',
            after: '',
            counts: '',
            empty: 'there is a reason to',
            shows: '',
            button: '',
        }
    );
}

export function total(results: Results[]): Results {
    const sum = (key: Exclude<keyof Results, 'step_id' | 'campaign_id'>) =>
        results.reduce((all, one) => all + one[key], 0);

    return {
        step_id: null,
        sent: sum('sent'),
        clicked: sum('clicked'),
        unsubscribed: sum('unsubscribed'),
        orders: sum('orders'),
        sales: sum('sales'),
    };
}

/** A part of the emails that were sent, such as 12%. */
export function share(part: number, sent: number) {
    return sent === 0 ? '' : `${Math.round((part / sent) * 100)}%`;
}

const units: [minutes: number, name: string][] = [
    [1440, 'day'],
    [60, 'hour'],
    [1, 'minute'],
];

/** The largest unit that a delay is a whole number of. */
export function splitDelay(minutes: number): { amount: number; unit: number } {
    const [unit] = units.find(([size]) => minutes % size === 0) ?? [1];

    return { amount: minutes / unit, unit };
}

export function describeDelay(minutes: number) {
    if (minutes === 0) {
        return 'Right';
    }

    const { amount, unit } = splitDelay(minutes);
    const name = units.find(([size]) => size === unit)?.[1] ?? 'minute';

    return `${amount} ${name}${amount === 1 ? '' : 's'}`;
}
