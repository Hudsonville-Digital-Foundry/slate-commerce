import { Link, useForm } from '@inertiajs/react';
import { Trash2 } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { EditDialog, Notice, PageHeader, Status } from '@/components/admin';
import { CheckField, MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { CustomerField, type FoundVariant, type Person, personOf, VariantFinder } from '@/components/lookups';
import { RepairHelp } from '@/components/repair-guides';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { type Guide, titleOf } from '@/lib/guides';
import { formatDate, useMoney } from '@/lib/money';
import { nameOf } from '@/lib/parts';
import { isOver, paidOf, type Repair, type RepairItem, type Supply, subtotal, totalOf } from '@/lib/repairs';
import { newKey } from '@/lib/utils';
import type { Location } from '@/types';

interface Props {
    /** Null while someone writes down a new repair. */
    repair: Repair | null;
    /** The customer's page. */
    url: string;
    locations: Location[];
    staff: { id: number; name: string }[];
    supplies: Supply[];
    /** The guides that were used for it. */
    guides: { id: number; title: string }[];
    /** Whether a new line is taxed. */
    taxable: Record<RepairItem['kind'], boolean>;
    /** Whether the prices of a new repair have the tax in them. */
    taxes_included: boolean;
    /** What a customer agrees to when they want texts. Empty when the store sends none. */
    texts: string;
}

const back = { href: '/admin/repairs', label: 'Repairs' };

export default function Show(props: Props) {
    const { repair } = props;

    if (!repair) {
        return (
            <>
                <PageHeader ofStore title="New repair" back={back} />
                <TicketForm {...props} />
            </>
        );
    }

    const total = totalOf(repair);
    const deposit = repair.deposit - paidOf(repair);

    return (
        <>
            <PageHeader
                ofStore={repair.store_id}
                title={`Repair ${repair.number}`}
                description={repair.device}
                back={back}
            >
                <Button asChild variant="outline">
                    <a href={props.url} target="_blank" rel="noreferrer">
                        Customer's page
                    </a>
                </Button>
            </PageHeader>
            {repair.approved_total !== null && total > repair.approved_total && !isOver(repair) && (
                <Notice>
                    This costs more than the customer agreed to. Ask them again: change the status to waiting for
                    approval.
                </Notice>
            )}
            {['working', 'waiting_for_parts'].includes(repair.status) && deposit > 0 && (
                <Notice>The customer hasn't paid the whole deposit yet.</Notice>
            )}
            {/* A saved repair starts over with what the server has... */}
            <TicketForm key={repair.id} {...props} />
        </>
    );
}

type DraftItem = Omit<RepairItem, 'id' | 'tax'> & { key: string };

function TicketForm({
    repair,
    locations,
    staff,
    supplies,
    guides,
    taxable,
    taxes_included: taxesIncluded,
    texts,
}: Props) {
    const { currency } = useMoney();
    const [person, setPerson] = useState<Person | null>(repair?.customer ? personOf(repair.customer) : null);
    const [key] = useState(newKey);
    const [used, setUsed] = useState(guides);
    const form = useForm({
        key,
        customer_id: repair?.customer_id ?? 0,
        location_id: repair?.location_id ?? locations[0]?.id ?? 0,
        technician_id: repair?.technician_id ?? null,
        device: repair?.device ?? '',
        serial: repair?.serial ?? '',
        belongings: repair?.belongings ?? '',
        problem: repair?.problem ?? '',
        note: repair?.note ?? '',
        findings: repair?.findings ?? '',
        guides: guides.map(({ id }) => id),
        due_on: repair?.due_at?.slice(0, 10) ?? '',
        deposit: repair?.deposit ?? 0,
        items: (repair?.items ?? []).map(
            ({ id, kind, variant_id, title, quantity, price, taxable: taxed }): DraftItem => ({
                key: String(id),
                kind,
                variant_id,
                title,
                quantity,
                price,
                taxable: taxed,
            }),
        ),
        notify: true,
        text_phone: repair?.text_phone ?? '',
    });
    const [wantsTexts, setWantsTexts] = useState(form.data.text_phone !== '');
    const errors = form.errors as Record<string, string | undefined>;
    const { items } = form.data;
    const locked = repair !== null && isOver(repair);

    const add = (kind: RepairItem['kind'], values: Partial<DraftItem> = {}) =>
        form.setData('items', [
            ...items,
            {
                key: newKey(),
                kind,
                variant_id: null,
                title: kind === 'labor' ? 'Labor' : '',
                quantity: 1,
                price: 0,
                taxable: taxable[kind],
                ...values,
            },
        ]);

    /** Fills in what the guide says that the work and the parts usually are. */
    const applyGuide = (guide: Guide) => {
        setUsed([...used, { id: guide.id, title: titleOf(guide) }]);
        form.setData({
            ...form.data,
            guides: [...form.data.guides, guide.id],
            items: [
                ...items,
                {
                    key: newKey(),
                    kind: 'labor',
                    variant_id: null,
                    title: guide.labor_title || 'Labor',
                    quantity: 1,
                    price: guide.labor_price,
                    taxable: taxable.labor,
                },
                ...(guide.parts ?? []).map(({ variant_id, quantity, variant }): DraftItem => ({
                    key: newKey(),
                    kind: 'part',
                    variant_id,
                    title: nameOf(variant).slice(0, 200),
                    quantity,
                    price: variant?.price ?? 0,
                    taxable: taxable.part,
                })),
            ],
        });
    };

    const addFromStock = (found: FoundVariant) =>
        add('part', {
            variant_id: found.id,
            title: [found.title, found.variant].filter(Boolean).join(', ').slice(0, 200),
            price: found.price,
        });

    const submit = (event: FormEvent) => {
        event.preventDefault();

        if (repair) {
            form.put(`/admin/repairs/${repair.id}`, { preserveScroll: true, onSuccess: () => form.setDefaults() });
        } else {
            form.post('/admin/repairs');
        }
    };

    return (
        <div className="grid items-start gap-6 lg:grid-cols-3">
            <form id="ticket" onSubmit={submit} className="lg:col-span-2">
                <fieldset disabled={locked} className="grid min-w-0 gap-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Device</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4 sm:grid-cols-2">
                            <TextField
                                label="What is it?"
                                required
                                maxLength={255}
                                value={form.data.device}
                                error={errors.device}
                                onChange={(device) => form.setData('device', device)}
                            />
                            <TextField
                                label="Serial number"
                                maxLength={255}
                                value={form.data.serial}
                                error={errors.serial}
                                onChange={(serial) => form.setData('serial', serial)}
                            />
                            <div className="sm:col-span-2">
                                <TextAreaField
                                    label="What is wrong with it?"
                                    rows={3}
                                    value={form.data.problem}
                                    error={errors.problem}
                                    onChange={(problem) => form.setData('problem', problem)}
                                />
                            </div>
                            <TextField
                                label="What came with it"
                                help="Such as a charger or a case."
                                maxLength={255}
                                value={form.data.belongings}
                                error={errors.belongings}
                                onChange={(belongings) => form.setData('belongings', belongings)}
                            />
                            <TextField
                                label="Promised for"
                                type="date"
                                value={form.data.due_on}
                                error={errors.due_on}
                                onChange={(day) => form.setData('due_on', day)}
                            />
                            <SelectField
                                label="Who repairs it"
                                value={String(form.data.technician_id ?? '')}
                                error={errors.technician_id}
                                options={[
                                    ['', 'Nobody yet'],
                                    ...staff.map(({ id, name }): [string, string] => [String(id), name]),
                                ]}
                                onChange={(id) => form.setData('technician_id', id ? Number(id) : null)}
                            />
                            {locations.length > 1 && (
                                <SelectField
                                    label="Where"
                                    value={String(form.data.location_id)}
                                    error={errors.location_id}
                                    options={locations.map((l) => [String(l.id), l.name])}
                                    onChange={(id) => form.setData('location_id', Number(id))}
                                />
                            )}
                            <div className="sm:col-span-2">
                                <TextAreaField
                                    label="Note for staff"
                                    rows={2}
                                    value={form.data.note}
                                    error={errors.note}
                                    onChange={(note) => form.setData('note', note)}
                                />
                            </div>
                            {repair && (
                                <div className="sm:col-span-2">
                                    <TextAreaField
                                        label="What it was, and what helped"
                                        help="Staff see this when a similar device comes in. Customers never do."
                                        rows={2}
                                        value={form.data.findings}
                                        error={errors.findings}
                                        onChange={(findings) => form.setData('findings', findings)}
                                    />
                                </div>
                            )}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>What it costs</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-5">
                            {items.length > 0 && (
                                <ul className="grid gap-5 divide-y [&>li:not(:last-child)]:pb-5">
                                    {items.map((item, index) => (
                                        <li key={item.key}>
                                            <ItemFields
                                                item={item}
                                                supply={supplies.find((s) => s.variant_id === item.variant_id)}
                                                errorOf={(field) => errors[`items.${index}.${field}`]}
                                                onChange={(next) => form.setData('items', items.with(index, next))}
                                                onRemove={() =>
                                                    form.setData(
                                                        'items',
                                                        items.filter((each) => each !== item),
                                                    )
                                                }
                                            />
                                        </li>
                                    ))}
                                </ul>
                            )}
                            {!locked && (
                                <div className="grid gap-2">
                                    <p className="text-sm font-medium">Add a part from your stock</p>
                                    <VariantFinder onChoose={addFromStock} />
                                    <div className="flex flex-wrap gap-2">
                                        <Button type="button" variant="outline" size="sm" onClick={() => add('labor')}>
                                            Add labor
                                        </Button>
                                        <Button type="button" variant="outline" size="sm" onClick={() => add('part')}>
                                            Add a part you don't stock
                                        </Button>
                                    </div>
                                </div>
                            )}
                            <div className="max-w-56">
                                <MoneyField
                                    label="Deposit"
                                    help="Leave it at zero for repairs without one."
                                    currency={currency}
                                    value={form.data.deposit}
                                    error={errors.deposit}
                                    onChange={(deposit) => form.setData('deposit', deposit)}
                                />
                            </div>
                        </CardContent>
                    </Card>
                </fieldset>
            </form>
            <div className="grid gap-6">
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Customer</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <CustomerField
                            person={person}
                            error={errors.customer_id}
                            onChoose={
                                locked
                                    ? undefined
                                    : (chosen) => {
                                          setPerson(chosen);
                                          // They agreed for themselves, not for whoever it is now...
                                          setWantsTexts(false);
                                          form.setData((now) => ({
                                              ...now,
                                              customer_id: chosen?.id ?? 0,
                                              text_phone: '',
                                          }));
                                      }
                            }
                        />
                        {person && (texts || form.data.text_phone) && !locked && (
                            <div className="grid gap-4 pt-4">
                                <CheckField
                                    label="They want texts about this repair"
                                    help={texts && `Ask them first. This is what they agree to: ${texts}`}
                                    checked={wantsTexts}
                                    onChange={(wants) => {
                                        setWantsTexts(wants);
                                        form.setData('text_phone', wants ? (person.phone ?? '') : '');
                                    }}
                                />
                                {wantsTexts && (
                                    <TextField
                                        label="Mobile number"
                                        type="tel"
                                        form="ticket"
                                        required
                                        maxLength={30}
                                        value={form.data.text_phone}
                                        error={errors.text_phone}
                                        onChange={(phone) => form.setData('text_phone', phone)}
                                    />
                                )}
                            </div>
                        )}
                    </CardContent>
                </Card>
                <Card>
                    <CardContent className="grid gap-4 text-sm">
                        {!repair && (person?.email || form.data.text_phone) && (
                            <CheckField
                                label={`${waysToTell(person?.email, form.data.text_phone)} them a link to follow it`}
                                checked={form.data.notify}
                                onChange={(notify) => form.setData('notify', notify)}
                            />
                        )}
                        <Sums repair={repair} items={items} taxesIncluded={taxesIncluded} />
                        {!locked && (
                            <Button
                                form="ticket"
                                variant={repair && !form.isDirty ? 'outline' : 'default'}
                                disabled={form.processing || (repair !== null && !form.isDirty)}
                            >
                                Save repair
                            </Button>
                        )}
                        {repair &&
                            (form.isDirty ? (
                                <p className="text-muted-foreground">Save your changes before you go on.</p>
                            ) : (
                                <Progress repair={repair} />
                            ))}
                    </CardContent>
                </Card>
                <RepairHelp
                    device={form.data.device}
                    problem={form.data.problem}
                    repairId={repair?.id ?? 0}
                    used={used}
                    onUse={locked ? undefined : applyGuide}
                />
                {repair && <Payments repair={repair} />}
                {repair && <History repair={repair} />}
            </div>
        </div>
    );
}

interface ItemFieldsProps {
    item: DraftItem;
    /** Left out for parts that aren't kept in stock, and before the repair is saved. */
    supply?: Supply;
    errorOf: (field: string) => string | undefined;
    onChange: (item: DraftItem) => void;
    onRemove: () => void;
}

function ItemFields({ item, supply, errorOf, onChange, onRemove }: ItemFieldsProps) {
    const { currency } = useMoney();
    const set = (values: Partial<DraftItem>) => onChange({ ...item, ...values });

    return (
        <div className="grid grid-cols-2 items-start gap-3 sm:grid-cols-6">
            <div className="col-span-2 sm:col-span-3">
                <TextField
                    label={item.kind === 'labor' ? 'Work' : 'Part'}
                    required
                    maxLength={200}
                    value={item.title}
                    error={errorOf('title')}
                    onChange={(title) => set({ title })}
                />
                {item.variant_id !== null && (
                    <p className="mt-1.5 text-xs text-muted-foreground">
                        {supply ? <Stand supply={supply} /> : 'From your stock.'}
                    </p>
                )}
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
            <div className="col-span-2 flex items-center justify-between sm:col-span-6">
                <CheckField label="Charge tax" checked={item.taxable} onChange={(taxed) => set({ taxable: taxed })} />
                <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Remove ${item.title || 'this line'}`}
                    onClick={onRemove}
                >
                    <Trash2 aria-hidden />
                </Button>
            </div>
        </div>
    );
}

function Stand({ supply }: { supply: Supply }) {
    const { sku, tracked, on_hand, held, missing, on_order } = supply;
    const start = sku && `${sku}. `;

    if (!tracked) {
        return `${start}Slate doesn't count this part.`;
    }

    if (missing > 0) {
        return (
            <>
                {start}
                <span className="font-medium text-warning">
                    {missing} missing, {on_order > 0 ? `${on_order} on order.` : 'none on order.'}
                </span>{' '}
                {on_order === 0 && (
                    <Link href="/admin/parts/orders/create" className="underline underline-offset-4">
                        Order parts
                    </Link>
                )}
            </>
        );
    }

    return held > 0 ? `${start}Held for this repair.` : `${start}${on_hand} on hand.`;
}

interface SumsProps {
    repair: Repair | null;
    items: DraftItem[];
    /** For a repair that isn't saved yet. */
    taxesIncluded: boolean;
}

function Sums({ repair, items, taxesIncluded }: SumsProps) {
    const { money } = useMoney();
    const sum = subtotal(items);

    if (!repair) {
        return (
            <p className="flex justify-between">
                {taxesIncluded ? 'Total with tax' : 'Before tax'} <strong className="tabular-nums">{money(sum)}</strong>
            </p>
        );
    }

    const total = totalOf(repair);
    const paid = paidOf(repair);
    const tax = repair.tax_pending ? 'Not known' : money(repair.tax_total);

    return (
        <>
            <dl className="grid grid-cols-[1fr_auto] gap-2 tabular-nums">
                {!repair.taxes_included && (
                    <>
                        <dt className="text-muted-foreground">Before tax</dt>
                        <dd className="text-right">{money(subtotal(repair.items))}</dd>
                        <dt className="text-muted-foreground">Tax</dt>
                        <dd className="text-right">{tax}</dd>
                    </>
                )}
                <dt className="font-medium">Total</dt>
                <dd className="text-right font-medium">{money(total)}</dd>
                {repair.taxes_included && (
                    <>
                        <dt className="text-muted-foreground">Tax included in the total</dt>
                        <dd className="text-right">{tax}</dd>
                    </>
                )}
                <dt className="text-muted-foreground">Paid</dt>
                <dd className="text-right">{money(paid)}</dd>
                <dt className="font-medium">{total < paid ? 'To give back' : 'Left to pay'}</dt>
                <dd className="text-right text-lg font-semibold">{money(Math.abs(total - paid))}</dd>
            </dl>
            {repair.tax_pending && (
                <p className="text-warning">
                    Slate can't work out the tax. Enter the address of this location under Settings, then save this
                    repair again. Until then the customer can only pay the deposit online.
                </p>
            )}
        </>
    );
}

const steps: [Repair['status'], string][] = [
    ['received', 'Received'],
    ['estimated', 'Waiting for approval'],
    ['working', 'Being repaired'],
    ['waiting_for_parts', 'Waiting for parts'],
    ['ready', 'Ready to pick up'],
    ['picked_up', 'Picked up'],
    ['canceled', 'Canceled'],
];

/** How the customer hears about their repair, or nothing when they have to be called. */
const waysToTell = (email: string | null | undefined, phone: string) =>
    [email && 'Email', phone && (email ? 'text' : 'Text')].filter(Boolean).join(' and ');

function Progress({ repair }: { repair: Repair }) {
    const form = useForm<{ status: string; notify: boolean }>({ status: repair.status, notify: true });
    const way = waysToTell(repair.customer?.email, repair.text_phone);
    const tells = ['estimated', 'ready'].includes(form.data.status);

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/repairs/${repair.id}/status`, { preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-3 border-t pt-4">
            <div>
                <Status value={repair.status} />
            </div>
            <SelectField
                label="Status"
                value={form.data.status}
                error={form.errors.status}
                options={steps}
                onChange={(status) => form.setData('status', status)}
            />
            {tells && way && (
                <CheckField
                    label={form.data.status === 'ready' ? `${way} them that it's ready` : `${way} them the estimate`}
                    checked={form.data.notify}
                    onChange={(notify) => form.setData('notify', notify)}
                />
            )}
            {tells && !way && (
                <p className="text-muted-foreground">
                    This customer has no email address and gets no texts about this repair, so call them.
                </p>
            )}
            <Button
                variant="outline"
                className="w-fit"
                disabled={form.processing || (form.data.status === repair.status && !tells)}
            >
                {form.data.status === repair.status && tells ? 'Tell them again' : 'Change status'}
            </Button>
        </form>
    );
}

const methods: Record<Repair['payments'][number]['method'], string> = {
    cash: 'Cash',
    check: 'Check',
    register: 'Paid at the register',
    credit: 'Store credit',
    online: 'Online',
};

function Payments({ repair }: { repair: Repair }) {
    const { money } = useMoney();

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Payments</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4 text-sm">
                {repair.payments.length > 0 && (
                    <ul className="grid gap-3">
                        {repair.payments.map((payment) => (
                            <li key={payment.id} className="flex justify-between gap-3">
                                <div className="min-w-0">
                                    <p>
                                        {payment.order_id ? (
                                            <Link href={`/admin/orders/${payment.order_id}`} className="underline">
                                                {payment.note}
                                            </Link>
                                        ) : (
                                            methods[payment.method]
                                        )}
                                    </p>
                                    <p className="break-words text-muted-foreground">
                                        {[formatDate(payment.paid_at), !payment.order_id && payment.note]
                                            .filter(Boolean)
                                            .join(', ')}
                                    </p>
                                </div>
                                <p className="tabular-nums">{money(payment.amount)}</p>
                            </li>
                        ))}
                    </ul>
                )}
                <EditDialog
                    title="Add a payment"
                    trigger={
                        <Button variant="outline" size="sm" className="w-fit">
                            Add a payment
                        </Button>
                    }
                >
                    {(close) => <PaymentForm repair={repair} close={close} />}
                </EditDialog>
            </CardContent>
        </Card>
    );
}

function PaymentForm({ repair, close }: { repair: Repair; close: () => void }) {
    const { currency } = useMoney();
    const manages = useCan()('repairs.manage');
    const paid = paidOf(repair);
    const [key] = useState(newKey);
    const form = useForm({
        method: 'register',
        back: false,
        amount: Math.max(
            ['ready', 'picked_up'].includes(repair.status) ? totalOf(repair) - paid : repair.deposit - paid,
            0,
        ),
        note: '',
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ method, amount, note, back: returned }) => ({
            key,
            method,
            note,
            amount: returned ? -amount : amount,
        }));
        form.post(`/admin/repairs/${repair.id}/payments`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <SelectField
                label="How"
                value={form.data.method}
                error={form.errors.method}
                options={[
                    ['register', methods.register],
                    ['cash', methods.cash],
                    ['check', methods.check],
                    ['credit', methods.credit],
                ]}
                onChange={(method) => form.setData('method', method)}
            />
            <MoneyField
                label="Amount"
                currency={currency}
                value={form.data.amount}
                error={form.errors.amount}
                onChange={(amount) => form.setData('amount', amount)}
            />
            <TextField
                label="Note (optional)"
                maxLength={255}
                value={form.data.note}
                error={form.errors.note}
                onChange={(note) => form.setData('note', note)}
            />
            {manages && paid > 0 && (
                <CheckField
                    label="We gave this money back"
                    checked={form.data.back}
                    onChange={(returned) => form.setData('back', returned)}
                />
            )}
            <p className="text-sm text-muted-foreground">
                {form.data.method === 'credit'
                    ? 'Slate changes their store credit.'
                    : 'Slate only writes this down. Refund online payments on their order.'}
            </p>
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}

function History({ repair }: { repair: Repair }) {
    const form = useForm({ body: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/admin/repairs/${repair.id}/notes`, { preserveScroll: true, onSuccess: () => form.reset() });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>History</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4 text-sm">
                <form onSubmit={submit} className="grid gap-3">
                    <TextAreaField
                        label="Add a note"
                        rows={2}
                        value={form.data.body}
                        error={form.errors.body}
                        onChange={(body) => form.setData('body', body)}
                    />
                    <Button variant="outline" size="sm" className="w-fit" disabled={form.processing || !form.data.body}>
                        Add note
                    </Button>
                </form>
                <ul className="grid gap-3">
                    {repair.events?.map((event) => (
                        <li key={event.id}>
                            <p className="break-words whitespace-pre-line">{event.body}</p>
                            <p className="text-muted-foreground">
                                {[formatDate(event.created_at), event.user && `by ${event.user.name}`]
                                    .filter(Boolean)
                                    .join(', ')}
                            </p>
                        </li>
                    ))}
                </ul>
            </CardContent>
        </Card>
    );
}
