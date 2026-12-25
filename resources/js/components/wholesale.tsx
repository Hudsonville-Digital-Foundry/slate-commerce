import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { CheckField, MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { useMoney } from '@/lib/money';
import { type Company, listOptions, type PriceList } from '@/lib/wholesale';

/** Adds a business account, or changes one. */
export function CompanyForm({ company, lists }: { company?: Company; lists: PriceList[] }) {
    const form = useForm({
        name: company?.name ?? '',
        price_list_id: company ? company.price_list_id : (lists.find((l) => l.based_on_id === null)?.id ?? null),
        tax_exempt: company?.tax_exempt ?? false,
        tax_certificate: company?.tax_certificate ?? '',
        payment_days: company?.payment_days ?? 0,
        note: company?.note ?? '',
    });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();

        if (company) {
            form.put(`/admin/wholesale/accounts/${company.id}`, { preserveScroll: true });
        } else {
            form.post('/admin/wholesale/accounts');
        }
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Business name"
                required
                value={data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <SelectField
                label="Price list"
                value={String(data.price_list_id ?? '')}
                error={errors.price_list_id}
                options={listOptions(lists)}
                onChange={(id) => form.setData('price_list_id', id ? Number(id) : null)}
            />
            <CheckField
                label="Doesn't pay sales tax"
                help="Only for a business that gave you a valid exemption or resale certificate."
                checked={data.tax_exempt}
                onChange={(exempt) => form.setData('tax_exempt', exempt)}
            />
            {data.tax_exempt && (
                <TextField
                    label="Certificate number"
                    help="Each order keeps it, for your records."
                    value={data.tax_certificate}
                    error={errors.tax_certificate}
                    onChange={(certificate) => form.setData('tax_certificate', certificate)}
                />
            )}
            <PaymentDaysField
                value={data.payment_days}
                error={errors.payment_days}
                onChange={(days) => form.setData('payment_days', days)}
            />
            <TextAreaField
                label="Note for staff"
                value={data.note}
                error={errors.note}
                onChange={(note) => form.setData('note', note)}
            />
            <Button disabled={form.processing || (company && !form.isDirty)}>Save</Button>
        </form>
    );
}

export function PaymentDaysField({
    value,
    error,
    onChange,
}: {
    value: number;
    error?: string;
    onChange: (days: number) => void;
}) {
    return (
        <TextField
            label="Days to pay"
            help="Such as 30, to let them order now and pay within 30 days. With 0 they pay at the checkout."
            type="number"
            min={0}
            max={365}
            value={String(value)}
            error={error}
            onChange={(days) => onChange(Math.round(Number(days)))}
        />
    );
}

/** Adds a price list, or changes one. */
export function PriceListForm({ list, bases = [] }: { list?: PriceList; bases?: PriceList[] }) {
    const { currency } = useMoney();
    const form = useForm({
        name: list?.name ?? '',
        based_on_id: list?.based_on_id ?? null,
        percent_off: list?.percent_off ?? 0,
        minimum_order: list?.minimum_order ?? 0,
        allows_discounts: list?.allows_discounts ?? false,
    });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();

        if (list) {
            form.put(`/admin/wholesale/price-lists/${list.id}`, { preserveScroll: true });
        } else {
            form.post('/admin/wholesale/price-lists');
        }
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                value={data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            {!list && bases.length > 0 && (
                <SelectField
                    label="Starts from"
                    help="It follows the prices of that list, except where you change them."
                    value={String(data.based_on_id ?? '')}
                    error={errors.based_on_id}
                    options={[
                        ['', 'The usual prices'],
                        ...bases.map(({ id, name }): [string, string] => [String(id), name]),
                    ]}
                    onChange={(id) => form.setData('based_on_id', id ? Number(id) : null)}
                />
            )}
            <TextField
                label="Percent off"
                help="Comes off every price that you don't set on this list."
                type="number"
                min={0}
                max={100}
                step={0.01}
                value={String(data.percent_off / 100)}
                error={errors.percent_off}
                onChange={(value) => form.setData('percent_off', Math.round(Number(value) * 100))}
            />
            <MoneyField
                label="Smallest order"
                currency={currency}
                value={data.minimum_order}
                error={errors.minimum_order}
                onChange={(value) => form.setData('minimum_order', value)}
            />
            <CheckField
                label="Discount codes work with these prices"
                checked={data.allows_discounts}
                onChange={(allows) => form.setData('allows_discounts', allows)}
            />
            <Button disabled={form.processing || (list && !form.isDirty)}>Save</Button>
        </form>
    );
}
