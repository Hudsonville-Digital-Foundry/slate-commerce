import { Head } from '@inertiajs/react';
import type { Account, Rewards } from '@slate-commerce/storefront';
import { type ReactNode, useEffect, useState, useSyncExternalStore } from 'react';

import { SignIn, Tasks, useAttempt } from '@/components/account';
import { Addresses, CodesByText, MarketingTexts, Part, Profile } from '@/components/account-details';
import {
    Consignments,
    Orders,
    Repairs,
    Reviews,
    RewardsPanel,
    StoreCredit,
    Subscriptions,
    Tickets,
    TradeIns,
} from '@/components/account-history';
import type { Regions } from '@/components/address';
import { CheckoutPage } from '@/components/checkout';
import { Button } from '@/components/ui/button';
import { account, slate, tasksOf, useAccount, useHistory } from '@/lib/account';
import { formatMoney } from '@/lib/money';
import { cn } from '@/lib/utils';

interface Props {
    countries: string[];
    regions: Regions;
    store: { name: string; url: string };
}

export default function Show({ countries, regions, store }: Props) {
    const { account: found, ready, error } = useAccount();

    useEffect(() => {
        // The store keeps what went wrong, and the page shows it.
        account.load().catch(() => undefined);
    }, []);

    return (
        <CheckoutPage store={store} note={null}>
            <Head title="Your account" />
            {found ? (
                <Overview key={found.email} found={found} {...{ countries, regions }} />
            ) : ready ? (
                <SignIn />
            ) : (
                <main className="mx-auto max-w-sm px-4 py-16 text-sm text-muted-foreground">
                    {error ? "We can't reach the store right now. Try again in a moment." : 'Loading your account…'}
                </main>
            )}
        </CheckoutPage>
    );
}

interface Section {
    id: string;
    title: string;
    /** Left out of the menu when there is nothing in it. */
    shown: boolean;
    body: ReactNode;
}

const onHash = (listener: () => void) => {
    window.addEventListener('hashchange', listener);

    return () => window.removeEventListener('hashchange', listener);
};

function Overview({ found, countries, regions }: { found: Account } & Omit<Props, 'store'>) {
    const orders = useHistory(slate.account.orders);
    const repairs = useHistory(slate.account.repairs);
    const subscriptions = useHistory(slate.account.subscriptions);
    const tickets = useHistory(slate.account.tickets);
    const tradeIns = useHistory(slate.account.tradeIns);
    const consignments = useHistory(slate.account.consignments);
    const credit = useHistory(slate.account.storeCredit);
    const reviews = useHistory(slate.account.reviews);
    const [rewards, setRewards] = useState<Rewards | null>(null);
    const chosen = useSyncExternalStore(
        onHash,
        () => window.location.hash.slice(1),
        () => '',
    );
    const { busy, attempt, says } = useAttempt();

    useEffect(() => {
        slate.account
            .rewards()
            .then(setRewards)
            // The rest of the page is still good without it.
            .catch(() => undefined);
    }, []);

    const changeRewards = (changed: Rewards) => {
        setRewards(changed);
        // They may have become store credit.
        credit.reload().catch(() => undefined);
    };

    /** What failed to load has a place too, so that the customer hears about it. */
    const has = (history: { failed: boolean; page: { meta: { total: number } } | null }) =>
        history.failed || (history.page?.meta.total ?? 0) > 0;

    const sections: Section[] = [
        { id: 'orders', title: 'Orders', shown: true, body: <Orders history={orders} /> },
        { id: 'repairs', title: 'Repairs', shown: has(repairs), body: <Repairs history={repairs} /> },
        {
            id: 'subscriptions',
            title: 'Subscriptions',
            shown: has(subscriptions),
            body: <Subscriptions history={subscriptions} />,
        },
        { id: 'tickets', title: 'Tickets', shown: has(tickets), body: <Tickets history={tickets} /> },
        {
            id: 'rewards',
            title: 'Rewards',
            shown: rewards !== null,
            body: rewards && <RewardsPanel rewards={rewards} onChange={changeRewards} />,
        },
        {
            id: 'store-credit',
            title: 'Store credit',
            shown: found.store_credit > 0 || has(credit),
            body: <StoreCredit history={credit} balance={formatMoney(found.store_credit, found.currency)} />,
        },
        { id: 'trade-ins', title: 'Trade-ins', shown: has(tradeIns), body: <TradeIns history={tradeIns} /> },
        {
            id: 'consignment',
            title: 'Consignment',
            shown: has(consignments),
            body: <Consignments history={consignments} />,
        },
        { id: 'reviews', title: 'Reviews', shown: has(reviews), body: <Reviews history={reviews} /> },
        {
            id: 'details',
            title: 'Your details',
            shown: true,
            body: (
                <div className="grid gap-6">
                    <Part title="Name and phone">
                        <Profile found={found} />
                    </Part>
                    <Part title="Addresses">
                        <Addresses addresses={found.addresses} {...{ countries, regions }} />
                    </Part>
                    <CodesByText phone={found.phone} />
                    <MarketingTexts phone={found.phone} />
                </div>
            ),
        },
    ];

    const menu = sections.filter(({ shown }) => shown);
    const open = menu.find(({ id }) => id === chosen) ?? menu[0]!;

    return (
        <main className="mx-auto grid max-w-5xl gap-6 px-4 py-10 text-sm">
            <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="grid min-w-0 gap-1">
                    <h1 className="text-2xl font-semibold tracking-tight break-words">
                        {found.first_name ? `Hello, ${found.first_name}` : 'Your account'}
                    </h1>
                    <p className="break-all text-muted-foreground">
                        {found.company ? `${found.company.name}, ${found.email}` : found.email}
                    </p>
                </div>
                <Button variant="outline" size="sm" disabled={busy} onClick={() => attempt(account.signOut)}>
                    Sign out
                </Button>
            </div>
            {says}
            <Tasks tasks={tasksOf(orders.rows, repairs.rows, subscriptions.rows)} />
            <div className="grid items-start gap-6 md:grid-cols-[12rem_1fr] md:gap-10">
                <nav aria-label="Your account">
                    <ul className="flex flex-wrap gap-1 md:grid">
                        {menu.map(({ id, title }) => (
                            <li key={id}>
                                <a
                                    href={`#${id}`}
                                    aria-current={id === open.id ? 'page' : undefined}
                                    className={cn(
                                        'block rounded-md px-3 py-2 outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring',
                                        id === open.id && 'bg-secondary font-medium text-secondary-foreground',
                                    )}
                                >
                                    {title}
                                </a>
                            </li>
                        ))}
                    </ul>
                </nav>
                <section className="grid min-w-0 gap-5 rounded-xl border bg-card p-5" aria-labelledby="open-section">
                    <h2 id="open-section" className="text-lg font-semibold">
                        {open.title}
                    </h2>
                    {open.body}
                </section>
            </div>
        </main>
    );
}
