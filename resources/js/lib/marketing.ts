export interface Flow {
    id: number;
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

export const flowNames: Record<string, string> = { abandoned_cart: 'Abandoned carts' };

export const flowDescriptions: Record<string, string> = {
    abandoned_cart: "Emails shoppers who got to the checkout and didn't pay.",
};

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
    const { amount, unit } = splitDelay(minutes);
    const name = units.find(([size]) => size === unit)?.[1] ?? 'minute';

    return `${amount} ${name}${amount === 1 ? '' : 's'}`;
}
