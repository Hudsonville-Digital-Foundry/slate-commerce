import { Head, useForm } from '@inertiajs/react';
import { type FormEvent, useEffect, useState } from 'react';

import { AddressFields, emptyAddress, type Regions } from '@/components/address';
import { CheckoutPage, Lines, type Quote, Totals } from '@/components/checkout';
import { CheckField, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { formatDay, formatMoney } from '@/lib/money';
import type { Address } from '@/types';

interface Props {
    cart: string;
    quote: Quote;
    /** Whoever is signed in, with the addresses that the store delivers to. */
    customer: { email: string; addresses: Address[] } | null;
    /** What they got for their points and can use now. */
    coupons: { code: string; name: string }[];
    payments: { id: string; label: string }[];
    countries: string[];
    regions: Regions;
    /** Whether they order for a business account, and how long that has to pay. */
    business: boolean;
    days: number;
    /** What the box for marketing emails says. Empty when the store doesn't ask. */
    consent: string;
    /** What the box for texts about the order says. Empty when the store sends none. */
    texts: string;
    /** Whether the store writes to people who leave without paying. */
    reminds: boolean;
    store: { name: string; url: string };
}

/** What a business chooses instead of a way to pay. */
const payLater = 'terms';

export default function Show({
    cart,
    quote: initial,
    customer,
    coupons,
    payments,
    countries,
    regions,
    business,
    days,
    consent,
    reminds,
    texts,
    store,
}: Props) {
    const choices = [...(days > 0 ? [{ id: payLater, label: `Pay later, within ${days} days` }] : []), ...payments];
    const addresses = customer?.addresses ?? [];
    const [quote, setQuote] = useState(initial);
    // The first quote doesn't have the saved address in it yet...
    const [pricing, setPricing] = useState(addresses.length > 0);
    const [offline, setOffline] = useState(false);
    const [attempt, setAttempt] = useState(0);
    const [code, setCode] = useState(initial.discount_code);
    const [wantsTexts, setWantsTexts] = useState(false);
    const form = useForm({
        email: customer?.email ?? '',
        address: addresses[0] ?? { ...emptyAddress, country: countries.length === 1 ? (countries[0] ?? '') : '' },
        billing_address: null as Address | null,
        shipping_rate_id: '',
        provider: choices[0]?.id ?? '',
        expected_total: initial.total,
        po_number: '',
        use_store_credit: false,
        expected_credit: 0,
        accepts_marketing: false,
        agrees_to_renew: false,
        text_phone: '',
    });
    const { data } = form;
    const { country, region, postal_code: postalCode, city, address1 } = data.address;
    const api = `/api/storefront/carts/${cart}`;
    const errors = form.errors as Record<string, string | undefined>;

    // The server prices everything, so the total here is the one that is charged...
    useEffect(() => {
        if (country.length !== 2) {
            return;
        }

        const stop = new AbortController();
        const timer = setTimeout(() => {
            setPricing(true);
            const address = { country, region, postal_code: postalCode, city, address1 };
            const body = { address, shipping_rate_id: data.shipping_rate_id, use_store_credit: data.use_store_credit };

            send<Quote>('POST', `${api}/quote`, body, stop.signal)
                .then((next) => {
                    // A rate that isn't offered for this address can't stay chosen...
                    if (data.shipping_rate_id && !next.shipping_rates.some((r) => r.id === data.shipping_rate_id)) {
                        form.setData('shipping_rate_id', '');
                    }
                    setQuote(next);
                    setPricing(false);
                    setOffline(false);
                })
                .catch(() => {
                    if (!stop.signal.aborted) {
                        setPricing(false);
                        setOffline(true);
                    }
                });
        }, 500);

        return () => {
            clearTimeout(timer);
            stop.abort();
        };
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [api, country, region, postalCode, city, address1, data.shipping_rate_id, data.use_store_credit, attempt]);

    const applyCode = async (code: string) => {
        setCode(code);
        try {
            setQuote(await send<Quote>('PUT', `${api}/discount`, { code }));
            setAttempt((n) => n + 1);
        } catch {
            setOffline(true);
        }
    };

    const remember = (email: string, acceptsMarketing: boolean) => {
        if (reminds && /^\S+@\S+\.\S+$/.test(email)) {
            const contact = { email, accepts_marketing: acceptsMarketing };

            // The order brings these along again, so shoppers needn't know when this fails...
            send('PUT', `${api}/contact`, contact).catch(() => undefined);
        }
    };

    // Whoever is signed in doesn't type their address, so it is never left either...
    useEffect(() => {
        if (customer) {
            remember(customer.email, false);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((now) => ({
            ...now,
            shipping_rate_id: quote.shipping_rate?.id ?? '',
            expected_total: quote.total,
            expected_credit: quote.store_credit,
            text_phone: wantsTexts ? now.text_phone : '',
        }));
        form.post(`/checkout/${cart}`, { onError: () => setAttempt((n) => n + 1) });
    };

    const money = (amount: number) => formatMoney(amount, quote.currency);
    const problems = quote.problems.filter((problem) => problem.field !== 'discount_code');
    const codeProblem = quote.problems.find((problem) => problem.field === 'discount_code');
    const refused = Object.entries(errors).filter(
        ([key]) => !['email', 'po_number', 'text_phone'].includes(key) && !/^(billing_)?address\./.test(key),
    );
    // Not a mistake yet, so the place where the delivery options go says it...
    const stateMissing = quote.problems.find((problem) => problem.field === 'shipping_address.region');
    const known = country.length === 2 && !stateMissing;
    const covered = data.use_store_credit && known && quote.amount_due === 0;
    const offered = data.use_store_credit ? payments : choices;
    const subscribes = quote.renewals.length > 0;
    const extras = [quote.needs_shipping && 'delivery', !quote.taxes_included && 'tax'].filter(Boolean).join(' and ');
    const useCredit = (use: boolean) =>
        form.setData((now) => ({
            ...now,
            use_store_credit: use,
            // Store credit doesn't go with paying later...
            provider: use && now.provider === payLater ? (payments[0]?.id ?? '') : now.provider,
        }));

    return (
        <CheckoutPage store={store}>
            <Head title="Checkout" />
            <form
                onSubmit={submit}
                className="mx-auto grid max-w-5xl items-start gap-10 px-4 py-8 text-sm md:grid-cols-[1fr_360px]"
            >
                <div className="grid gap-8">
                    <h1 className="text-2xl font-semibold">Checkout</h1>
                    <div className="grid gap-4">
                        <TextField
                            label="Email"
                            help={
                                reminds
                                    ? "We send your receipt here, and may remind you if you don't finish your order."
                                    : 'We send your receipt here.'
                            }
                            type="email"
                            autoComplete="email"
                            required
                            value={data.email}
                            error={errors.email}
                            onChange={(email) => form.setData('email', email)}
                            onBlur={() => remember(data.email, data.accepts_marketing)}
                        />
                        {consent && (
                            <CheckField
                                label={consent}
                                checked={data.accepts_marketing}
                                onChange={(accepts) => {
                                    form.setData('accepts_marketing', accepts);
                                    remember(data.email, accepts);
                                }}
                            />
                        )}
                    </div>
                    {addresses.length > 1 && (
                        <SelectField
                            label="Your addresses"
                            value={String(addresses.findIndex((address) => sameAddress(address, data.address)))}
                            options={[
                                ...addresses.map((address, index): [string, string] => [
                                    String(index),
                                    [address.address1, address.city, address.region].filter(Boolean).join(', '),
                                ]),
                                ['-1', 'Another address'],
                            ]}
                            onChange={(index) =>
                                form.setData('address', addresses[Number(index)] ?? { ...emptyAddress, country })
                            }
                        />
                    )}
                    <AddressFields
                        kind="shipping"
                        legend={quote.needs_shipping ? 'Delivery address' : 'Your address'}
                        address={data.address}
                        countries={countries}
                        regions={regions}
                        errorOf={(key) => errors[`address.${key}`]}
                        onChange={(address) => form.setData('address', address)}
                    />
                    {texts && (
                        <div className="grid gap-4">
                            <CheckField
                                label={texts}
                                checked={wantsTexts}
                                onChange={(wants) => {
                                    setWantsTexts(wants);
                                    if (wants && !data.text_phone) {
                                        form.setData('text_phone', data.address.phone);
                                    }
                                }}
                            />
                            {wantsTexts && (
                                <TextField
                                    label="Mobile number"
                                    type="tel"
                                    autoComplete="tel"
                                    required
                                    maxLength={30}
                                    value={data.text_phone}
                                    error={errors.text_phone}
                                    onChange={(phone) => form.setData('text_phone', phone)}
                                />
                            )}
                        </div>
                    )}
                    <div className="grid gap-6">
                        <CheckField
                            label="Use another billing address"
                            checked={data.billing_address !== null}
                            onChange={(other) =>
                                form.setData(
                                    'billing_address',
                                    other
                                        ? {
                                              ...emptyAddress,
                                              first_name: data.address.first_name,
                                              last_name: data.address.last_name,
                                              country,
                                          }
                                        : null,
                                )
                            }
                        />
                        {data.billing_address && (
                            <AddressFields
                                kind="billing"
                                legend="Billing address"
                                address={data.billing_address}
                                countries={[]}
                                regions={regions}
                                errorOf={(key) => errors[`billing_address.${key}`]}
                                onChange={(address) => form.setData('billing_address', address)}
                            />
                        )}
                    </div>
                    {quote.needs_shipping && (
                        <fieldset className="grid gap-2">
                            <legend className="mb-3 text-base font-semibold">Delivery</legend>
                            {quote.shipping_rates.length === 0 && (
                                <p className="text-muted-foreground">
                                    {stateMissing?.message ?? 'Enter your address to see the options.'}
                                </p>
                            )}
                            {quote.shipping_rates.map((rate) => (
                                <Choice
                                    key={rate.id}
                                    name="shipping_rate"
                                    checked={rate.id === quote.shipping_rate?.id}
                                    onChange={() => form.setData('shipping_rate_id', rate.id)}
                                    label={rate.name}
                                    detail={rate.amount === 0 ? 'Free' : money(rate.amount)}
                                />
                            ))}
                        </fieldset>
                    )}
                    <fieldset className="grid gap-2">
                        <legend className="mb-3 text-base font-semibold">Payment</legend>
                        {quote.store_credit_available > 0 && (
                            <div className="mb-2">
                                <CheckField
                                    label={`Use my store credit (${money(quote.store_credit_available)})`}
                                    checked={data.use_store_credit}
                                    onChange={useCredit}
                                />
                            </div>
                        )}
                        {offered.length === 0 && !covered && (
                            <p>
                                {subscribes
                                    ? "This store can't take payments for subscriptions yet."
                                    : "This store can't take payments yet."}
                            </p>
                        )}
                        {covered ? (
                            <p className="text-muted-foreground">Your store credit pays for the whole order.</p>
                        ) : (
                            offered.map((payment) => (
                                <Choice
                                    key={payment.id}
                                    name="provider"
                                    checked={payment.id === data.provider}
                                    onChange={() => form.setData('provider', payment.id)}
                                    label={payment.label}
                                />
                            ))
                        )}
                    </fieldset>
                    {business && (
                        <TextField
                            label="PO number (optional)"
                            help="The number that this order has in your own books."
                            maxLength={100}
                            value={data.po_number}
                            error={errors.po_number}
                            onChange={(number) => form.setData('po_number', number)}
                        />
                    )}
                </div>
                <aside
                    className="grid gap-5 rounded-xl border bg-canvas p-5 lg:sticky lg:top-6"
                    aria-label="Your order"
                >
                    <Lines currency={quote.currency} lines={quote.lines} />
                    <div className="grid gap-1.5">
                        <div className="flex gap-2">
                            <Input
                                aria-label="Discount code"
                                placeholder="Discount code"
                                className="bg-background"
                                value={code}
                                onChange={(event) => setCode(event.target.value)}
                                onKeyDown={(event) => {
                                    if (event.key === 'Enter') {
                                        event.preventDefault();
                                        void applyCode(code);
                                    }
                                }}
                            />
                            <Button type="button" variant="outline" onClick={() => void applyCode(code)}>
                                Apply
                            </Button>
                        </div>
                        {codeProblem && (
                            <p role="alert" className="text-xs text-destructive">
                                {codeProblem.message}
                            </p>
                        )}
                        {coupons.length > 0 && (
                            <section className="mt-2 grid gap-2 text-sm" aria-labelledby="coupons">
                                <h2 id="coupons" className="font-medium">
                                    Your rewards
                                </h2>
                                <ul className="grid gap-2">
                                    {coupons.map((coupon) => {
                                        const used = quote.discount_code === coupon.code;

                                        return (
                                            <li key={coupon.code} className="flex items-center justify-between gap-3">
                                                <span className="min-w-0 break-words">{coupon.name}</span>
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    aria-label={`${used ? 'Take off' : 'Use'} ${coupon.name}`}
                                                    onClick={() => void applyCode(used ? '' : coupon.code)}
                                                >
                                                    {used ? 'Take off' : 'Use'}
                                                </Button>
                                            </li>
                                        );
                                    })}
                                </ul>
                            </section>
                        )}
                    </div>
                    <Totals
                        rows={[
                            ['Subtotal', money(quote.subtotal)],
                            ...(quote.discount_total > 0
                                ? [
                                      [`Discount ${quote.discount_code}`, money(-quote.discount_total)] as [
                                          string,
                                          string,
                                      ],
                                  ]
                                : []),
                            ...(quote.needs_shipping
                                ? [['Delivery', known ? money(quote.shipping_total) : 'Next'] as [string, string]]
                                : []),
                            ...(quote.taxes_included
                                ? []
                                : [
                                      ['Tax', known && !quote.tax_pending ? money(quote.tax_total) : 'Next'] as [
                                          string,
                                          string,
                                      ],
                                  ]),
                        ]}
                        total={money(quote.total)}
                        includedTax={quote.taxes_included && quote.tax_total > 0 ? money(quote.tax_total) : undefined}
                        credit={
                            quote.store_credit > 0
                                ? { used: money(-quote.store_credit), due: money(quote.amount_due) }
                                : undefined
                        }
                    />
                    {subscribes && (
                        <div className="grid gap-3 border-t pt-4">
                            <p className="font-semibold">Your subscription</p>
                            {quote.renewals.map((renewal) => (
                                <p key={renewal.plan.id}>
                                    {money(renewal.subtotal)}
                                    {extras && ` plus ${extras}`}, {renewal.plan.every}, starting{' '}
                                    {formatDay(renewal.next_at)}.
                                </p>
                            ))}
                            <CheckField
                                label={`I agree that ${store.name} keeps my card and charges it each time, until I cancel.`}
                                help="You can skip, pause, or cancel online whenever you like. The link is in every email about it."
                                checked={data.agrees_to_renew}
                                onChange={(agrees) => form.setData('agrees_to_renew', agrees)}
                            />
                        </div>
                    )}
                    {[
                        ...problems.filter((p) => p !== stateMissing).map((p) => p.message),
                        ...refused.map(([, message]) => message ?? ''),
                    ]
                        .filter((message, index, all) => all.indexOf(message) === index)
                        .map((message) => (
                            <p key={message} role="alert" className="text-destructive">
                                {message}
                            </p>
                        ))}
                    {offline && (
                        <p role="alert" className="text-destructive">
                            We couldn't update the price.{' '}
                            <button type="button" className="underline" onClick={() => setAttempt((n) => n + 1)}>
                                Try again
                            </button>
                        </p>
                    )}
                    <Button
                        size="lg"
                        disabled={
                            form.processing ||
                            pricing ||
                            offline ||
                            problems.length > 0 ||
                            (subscribes && !data.agrees_to_renew) ||
                            (offered.length === 0 && !covered)
                        }
                    >
                        {covered || data.provider === payLater ? 'Place order' : 'Continue to payment'}
                    </Button>
                </aside>
            </form>
        </CheckoutPage>
    );
}

function sameAddress(a: Address, b: Address) {
    return (Object.keys(emptyAddress) as (keyof Address)[]).every((key) => a[key] === b[key]);
}

interface ChoiceProps {
    name: string;
    checked: boolean;
    onChange: () => void;
    label: string;
    detail?: string;
}

function Choice({ name, checked, onChange, label, detail }: ChoiceProps) {
    return (
        <label className="flex cursor-pointer items-center gap-3 rounded-md border p-3 transition-colors hover:bg-muted/50 has-checked:border-brand-strong has-checked:bg-accent/50 has-focus-visible:ring-2 has-focus-visible:ring-ring">
            <input
                type="radio"
                name={name}
                checked={checked}
                onChange={onChange}
                className="accent-brand-strong outline-none"
            />
            <span className="flex-1">{label}</span>
            {detail && <span className="tabular-nums">{detail}</span>}
        </label>
    );
}

async function send<T>(method: string, url: string, body: unknown, signal?: AbortSignal): Promise<T> {
    const response = await fetch(url, {
        method,
        signal,
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify(body),
    });

    if (!response.ok) {
        throw new Error(`${url} answered ${response.status}`);
    }

    return (await response.json()) as T;
}
