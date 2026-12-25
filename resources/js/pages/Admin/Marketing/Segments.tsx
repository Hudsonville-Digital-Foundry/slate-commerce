import { useForm, useHttp } from '@inertiajs/react';
import { Trash2, UsersRound } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Empty, PageHeader, Pager } from '@/components/admin';
import { MoneyField, SelectField, TextField } from '@/components/field';
import { ProductPicker } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { type Condition, describe, fields, type Segment } from '@/lib/campaigns';
import { useMoney } from '@/lib/money';
import type { Paginated } from '@/types';

interface Props {
    segments: Paginated<Segment>;
    counts: Record<number, number>;
    products: Record<string, string>;
    subscribers: number;
}

export default function Segments({ segments, counts, products, subscribers }: Props) {
    const { money } = useMoney();

    return (
        <>
            <PageHeader
                ofStore
                title="Segments"
                description={`Groups of your ${subscribers.toLocaleString()} subscribers, for campaigns.`}
                back={{ href: '/admin/marketing', label: 'Marketing' }}
            >
                <EditDialog title="Add segment" trigger={<Button>Add segment</Button>}>
                    {(close) => <SegmentForm products={products} close={close} />}
                </EditDialog>
            </PageHeader>
            {segments.data.length === 0 ? (
                <Empty icon={UsersRound} title="No segments yet">
                    Write to some of your subscribers, such as those who ordered twice or haven&apos;t ordered for
                    months.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Segment</TableHead>
                                    <TableHead className="text-right">People now</TableHead>
                                    <TableHead />
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {segments.data.map((segment) => (
                                    <TableRow key={segment.id}>
                                        <TableCell className="whitespace-normal">
                                            <span className="font-medium">{segment.name}</span>
                                            <span className="block text-muted-foreground">
                                                {segment.conditions
                                                    .map((condition) => describe(condition, products, money))
                                                    .join(' · ')}
                                            </span>
                                        </TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            {(counts[segment.id] ?? 0).toLocaleString()}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <EditDialog
                                                title="Edit segment"
                                                trigger={
                                                    <Button variant="ghost" size="sm">
                                                        Edit
                                                    </Button>
                                                }
                                            >
                                                {(close) => (
                                                    <SegmentForm segment={segment} products={products} close={close} />
                                                )}
                                            </EditDialog>
                                            <Confirm
                                                label="Delete"
                                                question={`Delete "${segment.name}"?`}
                                                href={`/admin/marketing/segments/${segment.id}`}
                                            />
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={segments} />
        </>
    );
}

interface SegmentFormProps {
    segment?: Segment;
    products: Record<string, string>;
    close: () => void;
}

function SegmentForm({ segment, products, close }: SegmentFormProps) {
    const [names, setNames] = useState(products);
    const [people, setPeople] = useState<number | null>(null);
    const count = useHttp<{ conditions: Condition[] }, { people: number }>({ conditions: [] });
    const form = useForm({
        name: segment?.name ?? '',
        conditions: segment?.conditions ?? [{ field: 'orders', operator: 'at_least', value: '1' }],
    });
    const { data, errors } = form;

    const setConditions = (conditions: Condition[]) => {
        setPeople(null);
        form.setData('conditions', conditions);
    };
    const change = (index: number, values: Partial<Condition>) =>
        setConditions(data.conditions.map((each, i) => (i === index ? { ...each, ...values } : each)));

    const look = () => {
        count.transform(() => ({ conditions: data.conditions }));
        void count.post('/admin/marketing/segments/counts', { onSuccess: (answer) => setPeople(answer.people) });
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(
            segment ? 'put' : 'post',
            segment ? `/admin/marketing/segments/${segment.id}` : '/admin/marketing/segments',
            { preserveScroll: true, onSuccess: close },
        );
    };

    const problem = errors.conditions ?? count.errors.conditions;

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                value={data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <p className="text-sm text-muted-foreground">Subscribers for whom all of this is true:</p>
            <ol className="grid gap-3">
                {data.conditions.map((condition, index) => (
                    // Conditions have no name of their own, and their fields are filled from the form...
                    // oxlint-disable-next-line react/no-array-index-key
                    <li key={`${index}-${condition.field}`} className="grid gap-3 rounded-md border p-3">
                        <div className="flex items-end gap-2">
                            <SelectField
                                className="flex-1"
                                label="What"
                                value={condition.field}
                                options={Object.entries(fields).map(([value, { label }]) => [value, label])}
                                onChange={(field) =>
                                    change(index, {
                                        field,
                                        operator: fields[field]?.operators[0]?.[0] ?? '',
                                        value: '',
                                    })
                                }
                            />
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                aria-label="Remove condition"
                                onClick={() => setConditions(data.conditions.filter((_, i) => i !== index))}
                            >
                                <Trash2 aria-hidden />
                            </Button>
                        </div>
                        <SelectField
                            label="How"
                            value={condition.operator}
                            options={fields[condition.field]?.operators ?? []}
                            onChange={(operator) => change(index, { operator })}
                        />
                        <Value
                            condition={condition}
                            name={names[condition.value] ?? ''}
                            onChange={(value) => change(index, { value })}
                            onName={(id, title) => setNames((now) => ({ ...now, [id]: title }))}
                        />
                    </li>
                ))}
            </ol>
            {problem && (
                <p role="alert" className="text-sm text-destructive">
                    {problem}
                </p>
            )}
            <div className="flex flex-wrap items-center gap-2">
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() =>
                        setConditions([...data.conditions, { field: 'orders', operator: 'at_least', value: '1' }])
                    }
                >
                    Add condition
                </Button>
                <Button type="button" variant="outline" size="sm" disabled={count.processing} onClick={look}>
                    Count people
                </Button>
                {people !== null && (
                    <span role="status" className="text-sm">
                        {people.toLocaleString()} {people === 1 ? 'person' : 'people'} now
                    </span>
                )}
            </div>
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}

interface ValueProps {
    condition: Condition;
    name: string;
    onChange: (value: string) => void;
    onName: (id: number, title: string) => void;
}

function Value({ condition, name, onChange, onName }: ValueProps) {
    const { currency } = useMoney();
    const { value } = condition;

    switch (fields[condition.field]?.kind) {
        case 'money':
            return (
                <MoneyField
                    label="Amount"
                    currency={currency}
                    optional
                    value={value === '' ? null : Number(value)}
                    onChange={(amount) => onChange(amount === null ? '' : String(amount))}
                />
            );
        case 'product':
            return (
                <ProductPicker
                    title={name}
                    onChoose={(product) => {
                        onName(product.id, product.title);
                        onChange(String(product.id));
                    }}
                />
            );
        case 'country':
            return (
                <TextField
                    label="Country"
                    help="Its code, such as US."
                    maxLength={2}
                    required
                    value={value}
                    onChange={(code) => onChange(code.toUpperCase())}
                />
            );
        case 'number':
        case 'days':
            return (
                <TextField
                    label={condition.field === 'orders' ? 'Number of orders' : 'Days'}
                    help={
                        condition.field === 'last_order' && condition.operator === 'before'
                            ? 'Ago. People who never ordered are not in it.'
                            : undefined
                    }
                    type="number"
                    min={condition.field === 'orders' ? 0 : 1}
                    required
                    value={value}
                    onChange={onChange}
                />
            );
        default:
            return <TextField label="Tag" required value={value} onChange={onChange} />;
    }
}
