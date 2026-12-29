import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PageHeader } from '@/components/admin';
import { DeliveryRates, type ShippingRate } from '@/components/delivery-rates';
import { SelectField, TextField, WeightField } from '@/components/field';
import { Row, Section } from '@/components/settings-list';
import { Button } from '@/components/ui/button';
import { fromGrams, usePreferredWeightUnit } from '@/lib/units';
import type { Box } from '@/types';

interface Props {
    boxes: Box[];
    shipping_rates: ShippingRate[];
}

export default function Delivery({ boxes, shipping_rates }: Props) {
    const [unit] = usePreferredWeightUnit();
    const small = unit === 'g' || unit === 'kg' ? 'g' : 'oz';

    return (
        <>
            <PageHeader title="Delivery" />
            <DeliveryRates rates={shipping_rates} />
            <Section
                title="Boxes"
                help="The boxes and envelopes you send parcels in, to choose from when you buy a shipping label."
                add={(close) => <BoxForm close={close} />}
            >
                {boxes.map((box) => (
                    <Row
                        key={box.id}
                        path={`/admin/settings/boxes/${box.id}`}
                        name={box.name}
                        detail={[
                            `${box.length} × ${box.width} × ${box.height} ${box.unit}`,
                            box.weight_grams > 0 && `${fromGrams(box.weight_grams, small)} ${small} empty`,
                        ]}
                        edit={(close) => <BoxForm box={box} close={close} />}
                    />
                ))}
            </Section>
        </>
    );
}

function BoxForm({ box, close }: { box?: Box; close: () => void }) {
    const [preferred] = usePreferredWeightUnit();
    const form = useForm({
        name: box?.name ?? '',
        length: String(box?.length ?? ''),
        width: String(box?.width ?? ''),
        height: String(box?.height ?? ''),
        unit: box?.unit ?? (preferred === 'g' || preferred === 'kg' ? 'cm' : 'in'),
        weight_grams: box?.weight_grams ?? 0,
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            length: Number(data.length),
            width: Number(data.width),
            height: Number(data.height),
        }));
        form.submit(box ? 'put' : 'post', `/admin/settings/boxes${box ? `/${box.id}` : ''}`, { onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                help="Such as Small box or Padded envelope."
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <div className="grid grid-cols-2 gap-4">
                {(['length', 'width', 'height'] as const).map((side) => (
                    <TextField
                        key={side}
                        type="number"
                        min={0.01}
                        step="any"
                        required
                        label={side.charAt(0).toUpperCase() + side.slice(1)}
                        value={form.data[side]}
                        error={form.errors[side]}
                        onChange={(value) => form.setData(side, value)}
                    />
                ))}
                <SelectField
                    label="Unit"
                    value={form.data.unit}
                    options={[
                        ['in', 'Inches'],
                        ['cm', 'Centimeters'],
                    ]}
                    onChange={(unit) => form.setData('unit', unit)}
                />
            </div>
            <WeightField
                label="Weight when empty"
                value={form.data.weight_grams}
                error={form.errors.weight_grams}
                onChange={(value) => form.setData('weight_grams', value ?? 0)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
