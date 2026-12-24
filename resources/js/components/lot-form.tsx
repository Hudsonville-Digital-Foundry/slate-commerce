import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { useMoney } from '@/lib/money';
import type { Lot } from '@/lib/singles';

export function LotForm({ lot, close }: { lot?: Lot; close: () => void }) {
    const { currency } = useMoney();
    const form = useForm({
        name: lot?.name ?? '',
        buyer: lot?.buyer ?? '',
        note: lot?.note ?? '',
        cost: lot?.cost ?? 0,
        percent: lot?.percent ?? 100,
        price: lot?.price ?? null,
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();

        if (lot) {
            form.put(`/admin/singles/lots/${lot.id}`, { onSuccess: close, preserveScroll: true });
        } else {
            form.post('/admin/singles/lots');
        }
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Buyer"
                help="Leave this empty if you don't know yet."
                value={form.data.buyer}
                error={form.errors.buyer}
                onChange={(buyer) => form.setData('buyer', buyer)}
            />
            <MoneyField
                label="What you paid"
                help="For the cards that came in with this lot. Leave it at 0 if they're all from your stock."
                currency={currency}
                value={form.data.cost}
                error={form.errors.cost}
                onChange={(cost) => form.setData('cost', cost)}
            />
            <SelectField
                label="Price"
                value={form.data.price === null ? 'percent' : 'fixed'}
                options={[
                    ['percent', "A percentage of the cards' value"],
                    ['fixed', 'A fixed price'],
                ]}
                onChange={(kind) => form.setData('price', kind === 'percent' ? null : 0)}
            />
            {form.data.price === null ? (
                <TextField
                    label="Percentage"
                    help="A card is worth its market price, or your own price when the market has none."
                    type="number"
                    min={1}
                    max={1000}
                    required
                    value={String(form.data.percent)}
                    error={form.errors.percent}
                    onChange={(percent) => form.setData('percent', Number(percent))}
                />
            ) : (
                <MoneyField
                    label="Price of the lot"
                    currency={currency}
                    value={form.data.price}
                    error={form.errors.price}
                    onChange={(price) => form.setData('price', price)}
                />
            )}
            <TextAreaField
                label="Note"
                value={form.data.note}
                error={form.errors.note}
                onChange={(note) => form.setData('note', note)}
            />
            <Button disabled={form.processing}>{lot ? 'Save' : 'Create lot'}</Button>
        </form>
    );
}
