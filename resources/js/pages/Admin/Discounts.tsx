import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { TicketPercent } from 'lucide-react';

import { Confirm, EditDialog, Empty, PageHeader, Pager } from '@/components/admin';
import { CheckField, MoneyField, SelectField, TextField } from '@/components/field';
import { LimitFields } from '@/components/goods';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { describeLimits, type Limits } from '@/lib/goods';
import { useMoney } from '@/lib/money';
import type { Paginated } from '@/types';

interface Discount extends Limits {
    id: number;
    title: string;
    codes: { id: number; code: string; used_count: number }[];
    kind: string;
    value: number;
    minimum_subtotal: number;
    usage_limit: number | null;
    used_count: number;
    active: boolean;
    starts_at: string | null;
    ends_at: string | null;
}

export default function Discounts({ discounts }: { discounts: Paginated<Discount> }) {
    const { money } = useMoney();

    const worth = ({ kind, value }: Discount) =>
        kind === 'percentage'
            ? `${value / 100}% off`
            : kind === 'fixed_amount'
              ? `${money(value)} off`
              : 'Free delivery';

    return (
        <>
            <PageHeader ofStore title="Discounts">
                <EditDialog title="Add discount" trigger={<Button>Add discount</Button>}>
                    {(close) => <DiscountForm close={close} />}
                </EditDialog>
            </PageHeader>
            {discounts.data.length === 0 ? (
                <Empty icon={TicketPercent} title="No discounts yet">
                    Shoppers enter discount codes at checkout.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Discount</TableHead>
                                    <TableHead>Gives</TableHead>
                                    <TableHead>Used</TableHead>
                                    <TableHead>State</TableHead>
                                    <TableHead>
                                        <span className="sr-only">Actions</span>
                                    </TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {discounts.data.map((discount) => (
                                    <TableRow key={discount.id}>
                                        <TableCell>
                                            <p className="font-medium">{discount.title}</p>
                                            {codesOf(discount) && (
                                                <p className="text-xs text-muted-foreground">{codesOf(discount)}</p>
                                            )}
                                        </TableCell>
                                        <TableCell>
                                            {worth(discount)}
                                            {discount.minimum_subtotal > 0 &&
                                                ` over ${money(discount.minimum_subtotal)}`}
                                            <Terms limits={discount} />
                                        </TableCell>
                                        <TableCell>
                                            {discount.used_count}
                                            {discount.usage_limit !== null && ` of ${discount.usage_limit}`}
                                        </TableCell>
                                        <TableCell>{discount.active ? 'On' : 'Off'}</TableCell>
                                        <TableCell className="text-right">
                                            <EditDialog
                                                title={discount.title}
                                                trigger={
                                                    <Button variant="ghost" size="sm">
                                                        Edit
                                                    </Button>
                                                }
                                            >
                                                {(close) => <DiscountForm discount={discount} close={close} />}
                                            </EditDialog>
                                            <Confirm
                                                label="Delete"
                                                question={`Delete ${discount.title}?`}
                                                href={`/admin/discounts/${discount.id}`}
                                            />
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={discounts} />
        </>
    );
}

function Terms({ limits }: { limits: Limits }) {
    const { money } = useMoney();
    const terms = describeLimits(limits, money);

    return terms && <p className="text-xs whitespace-normal text-muted-foreground">{terms}</p>;
}

/** Lists a discount's codes, unless its name says enough. */
function codesOf({ title, codes }: Discount) {
    if (codes.length === 1) {
        return codes[0]?.code === title ? '' : codes[0]?.code;
    }

    return codes.map(({ code, used_count: used }) => `${code} (${used})`).join(', ');
}

/** Turns a stored time into what a date and time input shows, in local time. */
function toInput(value: string | null) {
    if (!value) {
        return '';
    }

    const date = new Date(value);

    return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

function DiscountForm({ discount, close }: { discount?: Discount; close: () => void }) {
    const { currency } = useMoney();
    const form = useForm({
        title: discount?.title ?? '',
        codes: discount?.codes.map(({ code }) => code).join(', ') ?? '',
        kind: discount?.kind ?? 'percentage',
        value: discount?.value ?? 1000,
        minimum_subtotal: discount?.minimum_subtotal ?? 0,
        usage_limit: discount?.usage_limit ?? null,
        active: discount?.active ?? true,
        starts_at: discount?.starts_at ?? null,
        ends_at: discount?.ends_at ?? null,
        applies_to: discount?.applies_to ?? [],
        highest_price: discount?.highest_price ?? 0,
        most_off: discount?.most_off ?? 0,
    });
    const { data } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((now) => ({
            ...now,
            codes: now.codes.split(/[\s,]+/),
            most_off: now.kind === 'percentage' ? now.most_off : 0,
        }));
        form.submit(discount ? 'put' : 'post', `/admin/discounts${discount ? `/${discount.id}` : ''}`, {
            onSuccess: close,
        });
    };

    const time = (key: 'starts_at' | 'ends_at', label: string) => (
        <TextField
            label={label}
            type="datetime-local"
            value={toInput(data[key])}
            error={form.errors[key]}
            onChange={(value) => form.setData(key, value ? new Date(value).toISOString() : null)}
        />
    );

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Codes"
                help="Put a comma between several codes. They share the limit below."
                required
                value={data.codes}
                error={form.errors.codes}
                onChange={(codes) => form.setData('codes', codes.toUpperCase())}
            />
            <TextField
                label="Name"
                help="Shown on orders. Without one, it's the first code."
                value={data.title}
                error={form.errors.title}
                onChange={(title) => form.setData('title', title)}
            />
            <SelectField
                label="Gives"
                value={data.kind}
                error={form.errors.kind}
                options={[
                    ['percentage', 'A percentage off'],
                    ['fixed_amount', 'An amount off'],
                    ['free_shipping', 'Free delivery'],
                ]}
                onChange={(kind) => form.setData('kind', kind)}
            />
            {data.kind === 'percentage' && (
                <TextField
                    label="Percent"
                    type="number"
                    min={0}
                    max={100}
                    step={0.01}
                    value={String(data.value / 100)}
                    error={form.errors.value}
                    onChange={(value) => form.setData('value', Math.round(Number(value) * 100))}
                />
            )}
            {data.kind === 'fixed_amount' && (
                <MoneyField
                    label="Amount"
                    currency={currency}
                    value={data.value}
                    error={form.errors.value}
                    onChange={(value) => form.setData('value', value)}
                />
            )}
            {data.kind !== 'free_shipping' && (
                <LimitFields
                    limits={data}
                    errors={form.errors}
                    capped={data.kind === 'percentage'}
                    onChange={(changed) => form.setData((now) => ({ ...now, ...changed }))}
                />
            )}
            <MoneyField
                label="Smallest order"
                currency={currency}
                value={data.minimum_subtotal}
                error={form.errors.minimum_subtotal}
                onChange={(value) => form.setData('minimum_subtotal', value)}
            />
            <TextField
                label="How many times it can be used"
                help="Leave it empty for no limit."
                type="number"
                min={1}
                value={data.usage_limit === null ? '' : String(data.usage_limit)}
                error={form.errors.usage_limit}
                onChange={(value) => form.setData('usage_limit', value === '' ? null : Number(value))}
            />
            {time('starts_at', 'Starts')}
            {time('ends_at', 'Ends')}
            <CheckField label="On" checked={data.active} onChange={(active) => form.setData('active', active)} />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
