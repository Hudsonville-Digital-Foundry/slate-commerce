import { router, useForm, usePage } from '@inertiajs/react';
import { Gift } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader } from '@/components/admin';
import { CheckField, MoneyField, TextField } from '@/components/field';
import { CustomerField } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { decimalsOf, formatMoney, useMoney } from '@/lib/money';
import { formatPoints, type Program, type Reward } from '@/lib/rewards';

interface Channel {
    id: number;
    name: string;
}

interface Props {
    /** Null until staff save it for the first time. */
    program: Program | null;
    rewards: Reward[];
    /** Synced systems whose orders are copied into Slate. */
    channels: Channel[];
}

export default function Index({ program, rewards, channels }: Props) {
    const manages = usePage().props.auth?.role !== 'fulfillment';

    return (
        <>
            <PageHeader title="Rewards" description="Points for what customers buy, and what they get for them." />
            {!program && (
                <Notice tone="info">
                    Nobody earns points yet.{' '}
                    {manages ? 'Save how customers earn them to start.' : 'A manager has to set it up first.'}
                </Notice>
            )}
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Find a customer</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="grid gap-4 text-sm">
                    <p className="text-muted-foreground">See someone’s points and give them a reward.</p>
                    <CustomerField
                        person={null}
                        onChoose={(person) => person && router.visit(`/admin/rewards/customers/${person.id}`)}
                    />
                </CardContent>
            </Card>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Rewards rewards={rewards} manages={manages} />
                {manages && <Earning program={program} channels={channels} />}
            </div>
        </>
    );
}

function Rewards({ rewards, manages }: { rewards: Reward[]; manages: boolean }) {
    const { money } = useMoney();

    return (
        <Card className="lg:col-span-2">
            <CardHeader className="flex flex-wrap items-center justify-between gap-3">
                <CardTitle>
                    <h2>What points buy</h2>
                </CardTitle>
                {manages && (
                    <EditDialog
                        title="Add reward"
                        trigger={
                            <Button variant="outline" size="sm">
                                Add reward
                            </Button>
                        }
                    >
                        {(close) => <RewardForm close={close} />}
                    </EditDialog>
                )}
            </CardHeader>
            <CardContent>
                {rewards.length === 0 ? (
                    <Empty icon={Gift} title="No rewards yet">
                        Such as 5 dollars off for 100 points, or a free booster pack for 80.
                    </Empty>
                ) : (
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Reward</TableHead>
                                <TableHead className="text-right">Takes</TableHead>
                                <TableHead>Worth</TableHead>
                                {manages && (
                                    <TableHead>
                                        <span className="sr-only">Actions</span>
                                    </TableHead>
                                )}
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {rewards.map((reward) => (
                                <TableRow key={reward.id}>
                                    <TableCell className="font-medium whitespace-normal">
                                        {reward.name}
                                        {!reward.active && <span className="text-muted-foreground"> (off)</span>}
                                    </TableCell>
                                    <TableCell className="text-right tabular-nums">
                                        {formatPoints(reward.points)}
                                    </TableCell>
                                    <TableCell>
                                        {reward.amount > 0 ? money(reward.amount) : 'Handed over in person'}
                                    </TableCell>
                                    {manages && (
                                        <TableCell className="text-right">
                                            <EditDialog
                                                title={reward.name}
                                                trigger={
                                                    <Button variant="ghost" size="sm">
                                                        Edit
                                                    </Button>
                                                }
                                            >
                                                {(close) => <RewardForm reward={reward} close={close} />}
                                            </EditDialog>
                                            <Confirm
                                                label="Delete"
                                                question={`Delete ${reward.name}?`}
                                                href={`/admin/rewards/${reward.id}`}
                                            />
                                        </TableCell>
                                    )}
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                )}
            </CardContent>
        </Card>
    );
}

function RewardForm({ reward, close }: { reward?: Reward; close: () => void }) {
    const { currency } = useMoney();
    const form = useForm({
        name: reward?.name ?? '',
        points: reward ? String(reward.points) : '',
        amount: reward?.amount ?? 0,
        active: reward?.active ?? true,
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({ ...data, points: Math.round(Number(data.points)) }));
        form.submit(reward ? 'put' : 'post', `/admin/rewards${reward ? `/${reward.id}` : ''}`, {
            preserveScroll: true,
            onSuccess: close,
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                help="Customers see it in their account."
                required
                maxLength={200}
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Points it takes"
                type="number"
                min={1}
                step={1}
                required
                value={form.data.points}
                error={form.errors.points}
                onChange={(points) => form.setData('points', points)}
            />
            <MoneyField
                label="Money off"
                help="Customers can also turn it into store credit online. Leave it at zero for something that staff hand over."
                currency={currency}
                value={form.data.amount}
                error={form.errors.amount}
                onChange={(amount) => form.setData('amount', amount)}
            />
            <CheckField label="On" checked={form.data.active} onChange={(active) => form.setData('active', active)} />
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}

/** What a date input shows, in local time. */
const toDay = (value: Date) =>
    [value.getFullYear(), value.getMonth() + 1, value.getDate()].map((n) => String(n).padStart(2, '0')).join('-');

function Earning({ program, channels }: { program: Program | null; channels: Channel[] }) {
    const { currency } = useMoney();
    const form = useForm({
        rate: String((program?.rate_milli ?? 1000) / 1000),
        day: toDay(program ? new Date(program.starts_at) : new Date()),
        skipped: program?.skipped_connections ?? [],
    });
    const { data } = form;
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ rate, day, skipped }) => ({
            rate_milli: Math.round(Number(rate) * 1000),
            starts_at: new Date(`${day}T00:00:00`).toISOString(),
            skipped_connections: skipped,
        }));
        form.put('/admin/rewards/program', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>How customers earn</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid gap-4">
                    <TextField
                        label={`Points for each ${formatMoney(10 ** decimalsOf(currency), currency)}`}
                        help="Counts what was paid for the goods, without tax and delivery. A change applies to new orders."
                        type="number"
                        min={0}
                        max={1000}
                        step={0.001}
                        required
                        value={data.rate}
                        error={errors.rate_milli}
                        onChange={(rate) => form.setData('rate', rate)}
                    />
                    <TextField
                        label="First day that counts"
                        help="Orders from before this day earn nothing."
                        type="date"
                        required
                        value={data.day}
                        error={errors.starts_at}
                        onChange={(day) => form.setData('day', day)}
                    />
                    {channels.length > 0 && (
                        <fieldset className="grid gap-3">
                            <legend className="mb-2 text-sm font-medium">Orders from other systems that earn</legend>
                            {channels.map(({ id, name }) => (
                                <CheckField
                                    key={id}
                                    label={name}
                                    checked={!data.skipped.includes(id)}
                                    onChange={(earns) =>
                                        form.setData(
                                            'skipped',
                                            earns ? data.skipped.filter((s) => s !== id) : [...data.skipped, id],
                                        )
                                    }
                                />
                            ))}
                            <p className="text-xs text-muted-foreground">
                                If one system copies its orders to another, switch one of them off here. The same order
                                would earn twice.
                            </p>
                        </fieldset>
                    )}
                    <Button disabled={form.processing} className="w-fit">
                        {program ? 'Save' : 'Start giving points'}
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}
