import {
    type AccountState,
    createAccount,
    createCart,
    createClient,
    type Order,
    type Repair,
    type Subscription,
} from '@slate-commerce/storefront';
import { useCallback, useEffect, useState, useSyncExternalStore } from 'react';

import { formatDay } from '@/lib/money';

/**
 * Talks to Slate as the customer, like the store's site does. A site at the same address keeps its cart and its session
 * in the same place, so someone who signs in on one is signed in on the other.
 */
export const slate = createClient();
export const account = createAccount(slate, { cart: createCart(slate) });

const guest: AccountState = { account: null, ready: false, busy: false, canText: false, error: null };

export function useAccount(): AccountState {
    return useSyncExternalStore(account.subscribe, account.getState, () => guest);
}

export function explain(error: unknown) {
    // Browsers throw this one when the connection drops, each in words of its own...
    if (error instanceof TypeError) {
        return "We couldn't reach the store. Check your connection and try again.";
    }

    return error instanceof Error ? error.message : 'Something went wrong. Try again in a moment.';
}

interface Listed {
    data: unknown[];
    meta: { page: number; last_page: number; total: number };
}

export interface History<P extends Listed> {
    rows: P['data'];
    /** The latest page that came in, or null until there is one. */
    page: P | null;
    failed: boolean;
    reload: () => Promise<void>;
    /** Gets the next page, or is null when there is none. */
    more: (() => Promise<void>) | null;
}

/** Something of the customer's that comes in pages. */
export function useHistory<P extends Listed>(load: (params: { page: number }) => Promise<P>): History<P> {
    const [rows, setRows] = useState<P['data']>([]);
    const [page, setPage] = useState<P | null>(null);
    const [failed, setFailed] = useState(false);

    const show = useCallback(
        async (number: number) => {
            const found = await load({ page: number });
            setRows((before) => (number === 1 ? found.data : [...before, ...found.data]));
            setPage(found);
            setFailed(false);
        },
        [load],
    );

    useEffect(() => {
        show(1).catch(() => setFailed(true));
    }, [show]);

    return {
        rows,
        page,
        failed,
        reload: () => show(1),
        more: page && page.meta.page < page.meta.last_page ? () => show(page.meta.page + 1) : null,
    };
}

export function stateOfOrder(order: Order): string {
    if (order.status === 'canceled') {
        return 'Canceled';
    }

    if (order.due_at) {
        return `Pay by ${formatDay(order.due_at)}`;
    }

    if (order.payment_status === 'refunded') {
        return 'Refunded';
    }

    return { unfulfilled: 'Getting ready', partial: 'Partly sent', fulfilled: 'Sent' }[order.fulfillment_status];
}

export const repairStates: Record<Repair['status'], string> = {
    received: 'We have it',
    estimated: 'Waiting for your OK',
    working: "We're working on it",
    waiting_for_parts: 'Waiting for parts',
    ready: 'Ready to pick up',
    picked_up: 'Picked up',
    canceled: 'Canceled',
};

export function stateOfSubscription({ status, needs_card: needsCard, next_at: next }: Subscription): string {
    if (needsCard) {
        return 'Your card was declined';
    }

    return { active: `Next order on ${formatDay(next)}`, paused: 'Paused', canceled: 'Canceled' }[status];
}

export interface Task {
    text: string;
    action: string;
    url: string;
}

/** What waits for the customer, so that they don't have to look for it. */
export function tasksOf(orders: Order[], repairs: Repair[], subscriptions: Subscription[]): Task[] {
    return [
        ...repairs
            .filter(({ status }) => status === 'estimated' || status === 'ready')
            .map(({ status, device, url }) =>
                status === 'ready'
                    ? { text: `Your ${device} is ready to pick up.`, action: 'See the repair', url }
                    : { text: `We know what it costs to repair your ${device}.`, action: 'See the price', url },
            ),
        ...subscriptions
            .filter((subscription) => subscription.needs_card)
            .map(({ url }) => ({
                text: 'Your card for a subscription was declined.',
                action: 'Use another card',
                url,
            })),
        ...orders
            .filter((order) => order.due_at)
            .map((order) => ({
                text: `Order ${order.number} has to be paid by ${formatDay(order.due_at!)}.`,
                action: 'Pay for it',
                url: order.url,
            })),
    ];
}
