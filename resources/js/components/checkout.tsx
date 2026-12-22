import type { ReactNode } from 'react';

import { formatMoney } from '@/lib/money';

export interface ShippingRate {
    id: string;
    name: string;
    amount: number;
}

export interface QuoteLine {
    variant_id: number;
    title: string;
    variant_title: string;
    image_url: string;
    price: number;
    quantity: number;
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
    total: number;
    problems: { field: string; message: string }[];
}

export function CheckoutPage({ store, children }: { store: { name: string; url: string }; children: ReactNode }) {
    return (
        <div className="min-h-screen bg-background">
            <header className="border-b">
                <a href={store.url} className="mx-auto block max-w-5xl px-4 py-5 text-lg font-semibold">
                    {store.name}
                </a>
            </header>
            {children}
        </div>
    );
}

interface LinesProps {
    currency: string;
    lines: (Pick<QuoteLine, 'title' | 'variant_title' | 'price' | 'quantity'> & { id: number; image_url?: string })[];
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
                            className="size-14 rounded border bg-background object-cover"
                        />
                    )}
                    <div className="flex-1">
                        <p className="font-medium">{line.title}</p>
                        <p className="text-muted-foreground">
                            {[line.variant_title, `Quantity ${line.quantity}`].filter(Boolean).join(', ')}
                        </p>
                    </div>
                    <p className="tabular-nums">{formatMoney(line.price * line.quantity, currency)}</p>
                </li>
            ))}
        </ul>
    );
}

export function Totals({ rows, total }: { rows: [label: string, value: string][]; total: string }) {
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
        </dl>
    );
}
