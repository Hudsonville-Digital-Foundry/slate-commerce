import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { EditDialog } from '@/components/admin';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import type { Location, Variant } from '@/types';

/** What a variant has at a location, as a button to correct it. */
export function StockCount({ variant, location }: { variant: Variant; location: Location }) {
    const level = variant.levels?.find((l) => l.location_id === location.id);
    const onHand = level?.on_hand ?? 0;

    return (
        <>
            <EditDialog
                title={`Count at ${location.name}`}
                trigger={
                    <Button
                        variant="outline"
                        size="sm"
                        className="tabular-nums"
                        aria-label={`${onHand} on hand at ${location.name}. Change it`}
                    >
                        {onHand}
                    </Button>
                }
            >
                {(close) => <CountForm variantId={variant.id} locationId={location.id} onHand={onHand} close={close} />}
            </EditDialog>
            {!!level?.committed && (
                <span className="ml-2 text-xs text-muted-foreground">{level.committed} promised to orders</span>
            )}
        </>
    );
}

interface CountFormProps {
    variantId: number;
    locationId: number;
    onHand: number;
    close: () => void;
}

function CountForm({ variantId, locationId, onHand, close }: CountFormProps) {
    const form = useForm({ variant_id: variantId, location_id: locationId, on_hand: onHand, reason: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/inventory', { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Units on the shelf"
                help="Include units that are promised to orders but not sent yet."
                type="number"
                required
                value={String(form.data.on_hand)}
                error={form.errors.on_hand}
                onChange={(value) => form.setData('on_hand', Number(value))}
            />
            <TextField
                label="Reason"
                placeholder="Counted, damaged, received"
                value={form.data.reason}
                error={form.errors.reason}
                onChange={(reason) => form.setData('reason', reason)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
