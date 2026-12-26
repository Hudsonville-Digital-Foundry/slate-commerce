import { Link, useForm } from '@inertiajs/react';
import { Trash2 } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { EditDialog, PageHeader, Status } from '@/components/admin';
import { MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { CustomerField, type Person, personOf } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { type Consignment, type ConsignmentItem, left, stateOf } from '@/lib/consignment';
import { formatDate, useMoney } from '@/lib/money';
import { conditions } from '@/lib/trade-ins';
import { newKey } from '@/lib/utils';
import type { Location } from '@/types';

interface Props {
    /** Null while someone writes down a new agreement. */
    consignment: Consignment | null;
    locations: Location[];
    /** What a new agreement starts with. */
    share_ppm: number;
    waiting_days: number;
    ends_on: string;
}

const back = { href: '/admin/consignments', label: 'Consignment' };

export default function Show({ consignment, ...rest }: Props) {
    if (!consignment) {
        return (
            <>
                <PageHeader ofStore title="New agreement" back={back} />
                <AgreementForm {...rest} />
            </>
        );
    }

    return (
        <>
            <PageHeader ofStore={consignment.store_id} title={`Agreement ${consignment.number}`} back={back} />
            <Agreement key={consignment.id} consignment={consignment} />
        </>
    );
}

interface DraftItem {
    key: string;
    title: string;
    product_type: string;
    condition: string;
    quantity: number;
    price: number;
    /** In percent, as someone types it. */
    share: string;
}

function AgreementForm({
    locations,
    share_ppm: sharePPM,
    waiting_days: waitingDays,
    ends_on: endsOn,
}: Omit<Props, 'consignment'>) {
    const { money } = useMoney();
    const [person, setPerson] = useState<Person | null>(null);
    const [key] = useState(newKey);
    const blank = (): DraftItem => ({
        key: newKey(),
        title: '',
        product_type: '',
        condition: '',
        quantity: 1,
        price: 0,
        share: String(sharePPM / 10_000),
    });
    const form = useForm({
        key,
        customer_id: 0,
        location_id: locations[0]?.id ?? 0,
        waiting_days: String(waitingDays),
        ends_on: endsOn,
        note: '',
        items: [blank()],
    });
    const errors = form.errors as Record<string, string | undefined>;
    const { items } = form.data;
    const earns = items.reduce(
        (sum, item) => sum + Math.round((item.price * item.quantity * Number(item.share)) / 100),
        0,
    );

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            waiting_days: Number(data.waiting_days),
            items: data.items.map(({ share, ...item }) => ({ ...item, share_ppm: Math.round(Number(share) * 10_000) })),
        }));
        form.post('/admin/consignments');
    };

    return (
        <form onSubmit={submit} className="grid items-start gap-6 lg:grid-cols-3">
            <Card className="lg:col-span-2">
                <CardHeader>
                    <CardTitle>
                        <h2>Items</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="grid gap-5">
                    <ul className="grid gap-5 divide-y [&>li:not(:last-child)]:pb-5">
                        {items.map((item, index) => (
                            <li key={item.key}>
                                <ItemFields
                                    item={item}
                                    errorOf={(field) => errors[`items.${index}.${field}`]}
                                    onChange={(next) => form.setData('items', items.with(index, next))}
                                    onRemove={
                                        items.length > 1
                                            ? () =>
                                                  form.setData(
                                                      'items',
                                                      items.filter((each) => each !== item),
                                                  )
                                            : undefined
                                    }
                                />
                            </li>
                        ))}
                    </ul>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="w-fit"
                        onClick={() => form.setData('items', [...items, blank()])}
                    >
                        Add another item
                    </Button>
                    {errors.items && (
                        <p role="alert" className="text-sm text-destructive">
                            {errors.items}
                        </p>
                    )}
                </CardContent>
            </Card>
            <div className="grid gap-6">
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Owner</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <CustomerField
                            person={person}
                            error={errors.customer_id}
                            onChoose={(chosen) => {
                                setPerson(chosen);
                                form.setData('customer_id', chosen?.id ?? 0);
                            }}
                        />
                    </CardContent>
                </Card>
                <Card>
                    <CardContent className="grid gap-4 text-sm">
                        <p>
                            The owner gets <strong className="tabular-nums">{money(earns)}</strong> if everything is
                            sold at these prices.
                        </p>
                        <TermFields
                            endsOn={form.data.ends_on}
                            waitingDays={form.data.waiting_days}
                            note={form.data.note}
                            errors={errors}
                            onChange={(field, value) => form.setData(field, value)}
                        />
                        {locations.length > 1 && (
                            <SelectField
                                label="Where the items go"
                                value={String(form.data.location_id)}
                                error={errors.location_id}
                                options={locations.map((l) => [String(l.id), l.name])}
                                onChange={(id) => form.setData('location_id', Number(id))}
                            />
                        )}
                        <Button disabled={form.processing}>Save agreement</Button>
                        <p className="text-muted-foreground">
                            The items go into stock as draft products. Add pictures and publish them.
                        </p>
                    </CardContent>
                </Card>
            </div>
            <datalist id="conditions">
                {conditions.map((condition) => (
                    <option key={condition} value={condition} />
                ))}
            </datalist>
        </form>
    );
}

interface ItemFieldsProps {
    item: DraftItem;
    errorOf: (field: string) => string | undefined;
    onChange: (item: DraftItem) => void;
    onRemove?: () => void;
}

function ItemFields({ item, errorOf, onChange, onRemove }: ItemFieldsProps) {
    const { currency } = useMoney();
    const set = (values: Partial<DraftItem>) => onChange({ ...item, ...values });

    return (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-6">
            <div className="col-span-2">
                <TextField
                    label="What is it?"
                    required
                    maxLength={200}
                    value={item.title}
                    error={errorOf('title')}
                    onChange={(title) => set({ title })}
                />
            </div>
            <div className="sm:col-span-2">
                <TextField
                    label="Product type"
                    maxLength={200}
                    value={item.product_type}
                    onChange={(type) => set({ product_type: type })}
                />
            </div>
            <div className="sm:col-span-2">
                <TextField
                    label="Condition"
                    list="conditions"
                    maxLength={200}
                    value={item.condition}
                    onChange={(condition) => set({ condition })}
                />
            </div>
            <TextField
                label="Quantity"
                type="number"
                min={1}
                required
                value={String(item.quantity)}
                error={errorOf('quantity')}
                onChange={(quantity) => set({ quantity: Number(quantity) })}
            />
            <div className="sm:col-span-2">
                <MoneyField
                    label="Price"
                    currency={currency}
                    value={item.price}
                    error={errorOf('price')}
                    onChange={(price) => set({ price })}
                />
            </div>
            <div className="sm:col-span-2">
                <TextField
                    label="Owner's part, in %"
                    type="number"
                    min={0}
                    max={100}
                    step="any"
                    required
                    value={item.share}
                    error={errorOf('share_ppm')}
                    onChange={(share) => set({ share })}
                />
            </div>
            {onRemove && (
                <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    className="self-end justify-self-end"
                    aria-label={`Remove ${item.title || 'this item'}`}
                    onClick={onRemove}
                >
                    <Trash2 aria-hidden />
                </Button>
            )}
        </div>
    );
}

interface TermFieldsProps {
    endsOn: string;
    waitingDays: string;
    note: string;
    errors: Record<string, string | undefined>;
    onChange: (field: 'ends_on' | 'waiting_days' | 'note', value: string) => void;
}

function TermFields({ endsOn, waitingDays, note, errors, onChange }: TermFieldsProps) {
    return (
        <>
            <TextField
                label="On sale until"
                type="date"
                required
                value={endsOn}
                error={errors.ends_on ?? errors.ends_at}
                onChange={(value) => onChange('ends_on', value)}
            />
            <TextField
                label="Days before you pay the owner"
                help="Counted from the sale."
                type="number"
                min={0}
                max={365}
                required
                value={waitingDays}
                error={errors.waiting_days}
                onChange={(value) => onChange('waiting_days', value)}
            />
            <TextAreaField
                label="Note for staff"
                rows={2}
                value={note}
                error={errors.note}
                onChange={(value) => onChange('note', value)}
            />
        </>
    );
}

function Agreement({ consignment }: { consignment: Consignment }) {
    const manages = useCan()('consignment.manage');
    const form = useForm({
        ends_on: consignment.ends_at.slice(0, 10),
        waiting_days: String(consignment.waiting_days),
        note: consignment.note,
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({ ...data, waiting_days: Number(data.waiting_days) }));
        form.put(`/admin/consignments/${consignment.id}`, {
            preserveScroll: true,
            onSuccess: () => form.setDefaults(),
        });
    };

    return (
        <>
            <p className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                <Status value={stateOf(consignment)} />
                {[
                    `Brought in on ${formatDate(consignment.created_at)}`,
                    consignment.user && `taken in by ${consignment.user.name}`,
                    consignment.location?.name,
                ]
                    .filter(Boolean)
                    .join(', ')}
            </p>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardContent>
                        <ul className="divide-y text-sm">
                            {consignment.items.map((item) => (
                                <li key={item.id} className="py-4 first:pt-0 last:pb-0">
                                    <Item item={item} manages={manages} />
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
                <div className="grid gap-6">
                    <Card>
                        <CardContent className="grid gap-4 text-sm">
                            {consignment.customer && <CustomerField person={personOf(consignment.customer)} />}
                            {manages && (
                                <Link href={`/admin/consignors/${consignment.customer_id}`} className="w-fit underline">
                                    Sales and payouts
                                </Link>
                            )}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardContent>
                            <form onSubmit={submit} className="grid gap-4 text-sm">
                                <TermFields
                                    endsOn={form.data.ends_on}
                                    waitingDays={form.data.waiting_days}
                                    note={form.data.note}
                                    errors={form.errors as Record<string, string | undefined>}
                                    onChange={(field, value) => form.setData(field, value)}
                                />
                                <Button variant="outline" className="w-fit" disabled={form.processing || !form.isDirty}>
                                    Save
                                </Button>
                            </form>
                        </CardContent>
                    </Card>
                </div>
            </div>
        </>
    );
}

function Item({ item, manages }: { item: ConsignmentItem; manages: boolean }) {
    const { money } = useMoney();
    const can = useCan();
    const remaining = left(item);
    const price = item.variant?.price ?? item.price;

    return (
        <div className="grid gap-2">
            <div className="flex justify-between gap-4">
                <div className="min-w-0">
                    {can('products.view') && item.variant ? (
                        <Link
                            href={`/admin/products/${item.variant.product_id}`}
                            className="font-medium underline-offset-4 hover:underline"
                        >
                            {item.title}
                        </Link>
                    ) : (
                        <p className="font-medium">{item.title}</p>
                    )}
                    <p className="text-muted-foreground">
                        {[
                            item.condition,
                            item.variant?.sku,
                            `the owner gets ${item.share_ppm / 10_000}%`,
                            item.variant?.product?.status === 'draft' && 'a draft until you publish it',
                        ]
                            .filter(Boolean)
                            .join(', ')}
                    </p>
                    <p className="text-muted-foreground">
                        {[
                            `${remaining} of ${item.quantity} left`,
                            item.sold_quantity > 0 && `${item.sold_quantity} sold`,
                            item.returned_quantity > 0 && `${item.returned_quantity} given back`,
                        ]
                            .filter(Boolean)
                            .join(', ')}
                    </p>
                </div>
                <p className="tabular-nums">{money(price)}</p>
            </div>
            <div className="flex flex-wrap gap-2">
                {can('consignment.take') && remaining > 0 && (
                    <>
                        <EditDialog
                            title={`Sold in the store: ${item.title}`}
                            trigger={<Small>Sold in the store</Small>}
                        >
                            {(close) => (
                                <ChangeForm
                                    path={`/admin/consignment-items/${item.id}/sales`}
                                    most={remaining}
                                    price={price}
                                    button="Save sale"
                                    close={close}
                                />
                            )}
                        </EditDialog>
                        <EditDialog title={`Give back: ${item.title}`} trigger={<Small>Give back</Small>}>
                            {(close) => (
                                <ChangeForm
                                    path={`/admin/consignment-items/${item.id}/returns`}
                                    most={remaining}
                                    button="Give back to the owner"
                                    close={close}
                                />
                            )}
                        </EditDialog>
                    </>
                )}
                {manages && item.sold_quantity === 0 && remaining > 0 && (
                    <EditDialog title={`The owner's part of ${item.title}`} trigger={<Small>Change their part</Small>}>
                        {(close) => <ShareForm item={item} close={close} />}
                    </EditDialog>
                )}
            </div>
        </div>
    );
}

const Small = (props: React.ComponentProps<typeof Button>) => (
    <Button type="button" variant="outline" size="sm" {...props} />
);

interface ChangeFormProps {
    path: string;
    most: number;
    /** Only for sales. */
    price?: number;
    button: string;
    close: () => void;
}

function ChangeForm({ path, most, price, button, close }: ChangeFormProps) {
    const { currency } = useMoney();
    const [key] = useState(newKey);
    const form = useForm({ key, quantity: 1, price: price ?? 0 });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(path, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            {price !== undefined && (
                <p className="text-sm text-muted-foreground">
                    Only for a sale at a register that isn't connected to Slate. Orders in Slate and the systems it
                    syncs with are counted by themselves.
                </p>
            )}
            <TextField
                label="How many"
                type="number"
                min={1}
                max={most}
                required
                value={String(form.data.quantity)}
                error={form.errors.quantity}
                onChange={(quantity) => form.setData('quantity', Number(quantity))}
            />
            {price !== undefined && (
                <MoneyField
                    label="Sold for, each, before tax"
                    currency={currency}
                    value={form.data.price}
                    error={form.errors.price}
                    onChange={(value) => form.setData('price', value)}
                />
            )}
            <Button disabled={form.processing} className="w-fit">
                {button}
            </Button>
        </form>
    );
}

function ShareForm({ item, close }: { item: ConsignmentItem; close: () => void }) {
    const form = useForm({ share_ppm: String(item.share_ppm / 10_000) });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({ share_ppm: Math.round(Number(data.share_ppm) * 10_000) }));
        form.put(`/admin/consignment-items/${item.id}`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Owner's part, in percent"
                help="You can't change it anymore after the first sale."
                type="number"
                min={0}
                max={100}
                step="any"
                required
                value={form.data.share_ppm}
                error={form.errors.share_ppm}
                onChange={(value) => form.setData('share_ppm', value)}
            />
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}
