import { router, useForm, usePage } from '@inertiajs/react';
import { Gift, Medal } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader } from '@/components/admin';
import { CheckField, MoneyField, TextField } from '@/components/field';
import { CustomerField } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { decimalsOf, formatMoney, useMoney } from '@/lib/money';
import { formatMultiplier, formatPoints, type Level, type Program, type Reward } from '@/lib/rewards';

interface Channel {
    id: number;
    name: string;
}

interface Props {
    /** Null until staff save it for the first time. */
    program: Program | null;
    rewards: Reward[];
    levels: Level[];
    /** Synced systems whose orders are copied into Slate. */
    channels: Channel[];
}

export default function Index({ program, rewards, levels, channels }: Props) {
    const { auth, stores = [] } = usePage().props;
    const manages = auth?.role !== 'fulfillment';

    return (
        <>
            <PageHeader
                title="Rewards"
                description="Thank your regulars with points for what they buy, and choose what they can trade them for."
            />
            {stores.length > 1 && (
                <Notice tone="info">
                    Rewards only work in {stores[0]?.name} for now, whichever store you're working on.
                </Notice>
            )}
            {!program && (
                <Notice tone="info">
                    Nobody earns points yet.{' '}
                    {manages ? 'Choose how customers earn them, then save.' : 'A manager has to set it up first.'}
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
                <div className="grid gap-6 lg:col-span-2">
                    <Rewards rewards={rewards} manages={manages} />
                    <Levels levels={levels} program={program} manages={manages} />
                </div>
                {manages && <Earning program={program} channels={channels} />}
            </div>
        </>
    );
}

function Rewards({ rewards, manages }: { rewards: Reward[]; manages: boolean }) {
    const { money } = useMoney();

    return (
        <Card>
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
                        Add something your customers would like, such as 5 dollars off for 100 points, or a free booster
                        pack for 80.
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
                                        {reward.amount > 0 ? money(reward.amount) : 'You hand it over'}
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
                help="Your customers see this in their account."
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
                help="Customers can turn this into store credit online too. If it's something you hand over, leave it at zero."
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

function Levels({ levels, program, manages }: { levels: Level[]; program: Program | null; manages: boolean }) {
    const { money } = useMoney();
    const months = program?.level_months ?? 12;

    return (
        <Card>
            <CardHeader className="flex flex-wrap items-center justify-between gap-3">
                <CardTitle>
                    <h2>Levels</h2>
                </CardTitle>
                {manages && (
                    <EditDialog
                        title="Add level"
                        trigger={
                            <Button variant="outline" size="sm">
                                Add level
                            </Button>
                        }
                    >
                        {(close) => <LevelForm close={close} />}
                    </EditDialog>
                )}
            </CardHeader>
            <CardContent>
                {levels.length === 0 ? (
                    <Empty icon={Medal} title="No levels">
                        Everyone earns the same for now. Add a level to give your best customers more points.
                    </Empty>
                ) : (
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Level</TableHead>
                                <TableHead>{months > 0 ? `Spent in ${months} months` : 'Spent in all'}</TableHead>
                                <TableHead>Points</TableHead>
                                {manages && (
                                    <TableHead>
                                        <span className="sr-only">Actions</span>
                                    </TableHead>
                                )}
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {levels.map((level) => (
                                <TableRow key={level.id}>
                                    <TableCell className="font-medium whitespace-normal">{level.name}</TableCell>
                                    <TableCell className="tabular-nums">{money(level.spend)}</TableCell>
                                    <TableCell className="tabular-nums">
                                        {formatMultiplier(level.multiplier_milli)}
                                    </TableCell>
                                    {manages && (
                                        <TableCell className="text-right">
                                            <EditDialog
                                                title={level.name}
                                                trigger={
                                                    <Button variant="ghost" size="sm">
                                                        Edit
                                                    </Button>
                                                }
                                            >
                                                {(close) => <LevelForm level={level} close={close} />}
                                            </EditDialog>
                                            <Confirm
                                                label="Delete"
                                                question={`Delete ${level.name}?`}
                                                href={`/admin/rewards/levels/${level.id}`}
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

function LevelForm({ level, close }: { level?: Level; close: () => void }) {
    const { currency } = useMoney();
    const form = useForm({
        name: level?.name ?? '',
        spend: level?.spend ?? 0,
        multiplier: String((level?.multiplier_milli ?? 1500) / 1000),
    });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ multiplier, ...data }) => ({
            ...data,
            multiplier_milli: Math.round(Number(multiplier) * 1000),
        }));
        form.submit(level ? 'put' : 'post', `/admin/rewards/levels${level ? `/${level.id}` : ''}`, {
            preserveScroll: true,
            onSuccess: close,
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                help="Such as Gold. Your customers see this in their account."
                required
                maxLength={100}
                value={form.data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <MoneyField
                label="Spent at least"
                currency={currency}
                value={form.data.spend}
                error={errors.spend}
                onChange={(spend) => form.setData('spend', spend)}
            />
            <TextField
                label="Times the usual points"
                help="With 1.5, an order that usually earns 100 points earns 150."
                type="number"
                min={1}
                max={100}
                step={0.001}
                required
                value={form.data.multiplier}
                error={errors.multiplier_milli}
                onChange={(multiplier) => form.setData('multiplier', multiplier)}
            />
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}

/** What a date input shows, in local time. */
const toDay = (value: Date) =>
    [value.getFullYear(), value.getMonth() + 1, value.getDate()].map((n) => String(n).padStart(2, '0')).join('-');

const extras = [
    {
        name: 'join',
        field: 'join_points',
        label: 'For joining',
        help: 'Once, when they first sign in to their account online.',
    },
    { name: 'birthday', field: 'birthday_points', label: 'On their birthday', help: undefined },
    {
        name: 'referrer',
        field: 'referrer_points',
        label: 'For bringing a friend',
        help: 'After the friend’s first order.',
    },
    { name: 'friend', field: 'friend_points', label: 'For the friend', help: undefined },
] as const;

function Earning({ program, channels }: { program: Program | null; channels: Channel[] }) {
    const { currency } = useMoney();
    const form = useForm({
        rate: String((program?.rate_milli ?? 1000) / 1000),
        day: toDay(program ? new Date(program.starts_at) : new Date()),
        skipped: program?.skipped_connections ?? [],
        join: String(program?.join_points ?? 0),
        birthday: String(program?.birthday_points ?? 0),
        referrer: String(program?.referrer_points ?? 0),
        friend: String(program?.friend_points ?? 0),
        months: String(program?.level_months ?? 12),
    });
    const { data } = form;
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ rate, day, skipped, join, birthday, referrer, friend, months }) => ({
            rate_milli: Math.round(Number(rate) * 1000),
            starts_at: new Date(`${day}T00:00:00`).toISOString(),
            skipped_connections: skipped,
            join_points: Math.round(Number(join)),
            birthday_points: Math.round(Number(birthday)),
            referrer_points: Math.round(Number(referrer)),
            friend_points: Math.round(Number(friend)),
            level_months: Math.round(Number(months)),
            // Someone who manages the store from elsewhere doesn't move its birthdays...
            time_zone: program?.time_zone || Intl.DateTimeFormat().resolvedOptions().timeZone,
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
                        help="Goes by what they paid for the goods, without tax or delivery. If you change it, only new orders are affected."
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
                        help="Orders from before this day don't earn points."
                        type="date"
                        required
                        value={data.day}
                        error={errors.starts_at}
                        onChange={(day) => form.setData('day', day)}
                    />
                    <fieldset className="grid gap-4 border-t pt-4">
                        <legend className="sr-only">Extra points</legend>
                        <p className="text-sm text-muted-foreground">
                            Extra points. Leave any you don&apos;t want at zero.
                        </p>
                        {extras.map(({ name, field, label, help }) => (
                            <TextField
                                key={name}
                                label={label}
                                help={help}
                                type="number"
                                min={0}
                                max={1000000}
                                step={1}
                                required
                                value={data[name]}
                                error={errors[field]}
                                onChange={(points) => form.setData(name, points)}
                            />
                        ))}
                    </fieldset>
                    <TextField
                        label="Months that count for a level"
                        help="Whatever they spent before that doesn’t count anymore. Zero counts everything."
                        type="number"
                        min={0}
                        max={120}
                        step={1}
                        required
                        value={data.months}
                        error={errors.level_months}
                        onChange={(months) => form.setData('months', months)}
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
