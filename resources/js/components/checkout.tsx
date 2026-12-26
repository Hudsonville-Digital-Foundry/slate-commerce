import { Lock } from 'lucide-react';
import type { ReactNode } from 'react';

import { PoweredBy } from '@/components/mark';
import { Contents, Properties } from '@/components/properties';
import { formatMoney } from '@/lib/money';
import type { BundleContent, Property } from '@/types';

export interface ShippingRate {
    id: string;
    name: string;
    amount: number;
}

/** How often something is ordered again. */
export interface OrderPlan {
    id: number;
    name: string;
    /** Such as "every 2 weeks". */
    every: string;
}

export interface QuoteLine {
    id: number;
    properties: Property[];
    variant_id: number;
    title: string;
    variant_title: string;
    image_url: string;
    price: number;
    quantity: number;
    plan: OrderPlan | null;
    bundle?: BundleContent[];
}

export interface Quote {
    currency: string;
    lines: QuoteLine[];
    subtotal: number;
    discount_code: string;
    discount_total: number;
    needs_shipping: boolean;
    shipping_rates: ShippingRate[];
    shipping_rate: ShippingRate | null;
    shipping_total: number;
    tax_total: number;
    /** The tax is a part of the prices, instead of added to them. */
    taxes_included: boolean;
    /** The address isn't complete enough to know the tax. */
    tax_pending: boolean;
    total: number;
    /** What the shopper can use, uses now, and still has to pay. */
    store_credit_available: number;
    store_credit: number;
    amount_due: number;
    /** The orders that follow by themselves, without delivery and tax. */
    renewals: { plan: OrderPlan; subtotal: number; next_at: string }[];
    problems: { field: string; message: string }[];
}

export function CheckoutPage({ store, children }: { store: { name: string; url: string }; children: ReactNode }) {
    return (
        <div className="flex min-h-screen flex-col bg-background">
            <header className="border-b">
                <div className="mx-auto flex max-w-5xl items-center justify-between gap-4 px-4 py-4">
                    <a
                        href={store.url}
                        className="rounded text-lg font-semibold tracking-tight outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                    >
                        {store.name}
                    </a>
                    <p className="flex items-center gap-1.5 text-sm text-muted-foreground">
                        <Lock className="size-3.5" aria-hidden />
                        Secure checkout
                    </p>
                </div>
            </header>
            <div className="flex-1">{children}</div>
            <footer className="border-t py-5">
                <PoweredBy />
            </footer>
        </div>
    );
}

interface LinesProps {
    currency: string;
    lines: (Pick<QuoteLine, 'id' | 'properties' | 'title' | 'variant_title' | 'price' | 'quantity' | 'bundle'> & {
        image_url?: string;
        plan?: OrderPlan | null;
    })[];
}

export function Lines({ currency, lines }: LinesProps) {
    return (
        <ul className="grid gap-4">
            {lines.map((line) => (
                <li key={line.id} className="flex items-center gap-3">
                    {line.image_url && (
                        <img
                            src={line.image_url}
                            alt=""
                            className="size-14 rounded-md border bg-background object-cover"
                        />
                    )}
                    <div className="flex-1">
                        <p className="font-medium">{line.title}</p>
                        <p className="text-muted-foreground">
                            {[line.variant_title, `Quantity ${line.quantity}`].filter(Boolean).join(', ')}
                        </p>
                        {line.plan && <p className="text-muted-foreground">Comes {line.plan.every}</p>}
                        <Contents of={line.bundle} quantity={line.quantity} />
                        <Properties of={line.properties} />
                    </div>
                    <p className="tabular-nums">{formatMoney(line.price * line.quantity, currency)}</p>
                </li>
            ))}
        </ul>
    );
}

interface TotalsProps {
    rows: [label: string, value: string][];
    total: string;
    /** The tax that is already in the total. */
    includedTax?: string;
    /** Store credit that pays for a part, and what is left. */
    credit?: { used: string; due: string };
}

export function Totals({ rows, total, includedTax, credit }: TotalsProps) {
    return (
        <dl className="grid grid-cols-[1fr_auto] gap-2 border-t pt-4 tabular-nums">
            {rows.map(([label, value]) => (
                <div key={label} className="contents">
                    <dt className="text-muted-foreground">{label}</dt>
                    <dd className="text-right">{value}</dd>
                </div>
            ))}
            <dt className="mt-2 text-base font-semibold">Total</dt>
            <dd className="mt-2 text-right text-base font-semibold">{total}</dd>
            {includedTax && (
                <>
                    <dt className="text-muted-foreground">Tax included in the total</dt>
                    <dd className="text-right text-muted-foreground">{includedTax}</dd>
                </>
            )}
            {credit && (
                <>
                    <dt className="text-muted-foreground">Store credit</dt>
                    <dd className="text-right">{credit.used}</dd>
                    <dt className="font-semibold">Left to pay</dt>
                    <dd className="text-right font-semibold">{credit.due}</dd>
                </>
            )}
        </dl>
    );
}
