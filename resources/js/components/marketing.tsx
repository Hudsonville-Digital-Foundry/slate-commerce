import { Link, useHttp } from '@inertiajs/react';
import { useState } from 'react';

import { Notice } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useCan } from '@/lib/access';
import type { ProductChoice } from '@/lib/campaigns';
import { useMoney } from '@/lib/money';
import { type Results, share } from '@/lib/marketing';

export function OnlyLogged() {
    const can = useCan();

    return (
        <Notice>
            Slate can&apos;t send emails yet, so nobody gets these.{' '}
            {can('email.manage') ? (
                <>
                    <Link href="/admin/email">Set up email</Link> first.
                </>
            ) : (
                'Ask an owner to set up email first.'
            )}
        </Notice>
    );
}

export function ResultCards({ results, note = 'in the last 30 days' }: { results: Results; note?: string }) {
    const { money } = useMoney();
    const cards = [
        ['Sent', results.sent.toLocaleString(), note],
        ['Clicked', results.clicked.toLocaleString(), share(results.clicked, results.sent) || 'of the emails'],
        [
            'Orders after a click',
            results.orders.toLocaleString(),
            share(results.orders, results.sent) || 'of the emails',
        ],
        ['Sales from those', money(results.sales), 'after refunds'],
    ];

    return (
        <dl className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            {cards.map(([label, value, detail]) => (
                <div key={label} className="rounded-xl border bg-card p-6 text-card-foreground shadow-sm">
                    <dt className="text-sm text-muted-foreground">{label}</dt>
                    <dd className="mt-1 text-2xl font-semibold tabular-nums">{value}</dd>
                    <dd className="text-xs text-muted-foreground">{detail}</dd>
                </div>
            ))}
        </dl>
    );
}

interface MessageOutcome {
    order_id: number | null;
    clicked_at: string | null;
    unsubscribed_at: string | null;
    reason: string;
}

/** What came of an email, or why it wasn't sent. */
export function Outcome({ message }: { message: MessageOutcome }) {
    if (message.order_id) {
        return (
            <a href={`/admin/orders/${message.order_id}`} className="underline underline-offset-4">
                Ordered
            </a>
        );
    }

    if (message.unsubscribed_at) {
        return 'Unsubscribed';
    }

    return message.clicked_at ? 'Clicked' : message.reason;
}

/** Finds a product by its name. */
export function ProductPicker({
    title,
    onChoose,
}: {
    /** The name of the product that is chosen now, or empty. */
    title: string;
    onChoose: (product: ProductChoice) => void;
}) {
    const [search, setSearch] = useState('');
    const [found, setFound] = useState<ProductChoice[] | null>(null);
    const http = useHttp<Record<string, never>, ProductChoice[]>({});

    const find = () =>
        void http.get(`/admin/marketing/products?${new URLSearchParams({ search })}`, { onSuccess: setFound });

    return (
        <div className="grid min-w-0 gap-2">
            <p className="text-sm font-medium">{title || 'No product chosen'}</p>
            <div className="flex gap-2">
                <Label className="grid flex-1 gap-1.5">
                    <span className="sr-only">Find a product</span>
                    <Input
                        type="search"
                        placeholder="Find a product"
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                        onKeyDown={(event) => {
                            // Enter would otherwise send the form around it...
                            if (event.key === 'Enter') {
                                event.preventDefault();
                                find();
                            }
                        }}
                    />
                </Label>
                <Button type="button" variant="outline" disabled={http.processing} onClick={find}>
                    Find
                </Button>
            </div>
            {found && (
                <ul className="grid max-h-56 overflow-y-auto rounded-md border">
                    {found.length === 0 && (
                        <li className="p-3 text-sm text-muted-foreground">
                            No product that is for sale has this name.
                        </li>
                    )}
                    {found.map((product) => (
                        <li key={product.id}>
                            <button
                                type="button"
                                className="flex w-full items-center gap-3 p-2 text-left text-sm outline-none hover:bg-muted/50 focus-visible:bg-muted"
                                onClick={() => {
                                    onChoose(product);
                                    setFound(null);
                                }}
                            >
                                {product.thumbnail_url ? (
                                    <img src={product.thumbnail_url} alt="" className="size-8 rounded object-cover" />
                                ) : (
                                    <span className="size-8 rounded bg-muted" />
                                )}
                                {product.title}
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}
