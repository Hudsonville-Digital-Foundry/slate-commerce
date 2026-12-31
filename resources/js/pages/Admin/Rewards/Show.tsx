import { Link, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Empty, PageHeader } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { CustomerField, type Person } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { customerLabel, realName } from '@/lib/customers';
import { describeLimits } from '@/lib/goods';
import { formatDate, useMoney } from '@/lib/money';
import {
    type Coupon,
    describeReward,
    formatBirthday,
    formatMultiplier,
    formatPoints,
    isCoupon,
    type Level,
    months,
    type PointsEntry,
    type Reward,
} from '@/lib/rewards';
import { newKey } from '@/lib/utils';

interface Holder {
    id: number;
    name: string;
    email: string;
    phone: string;
    points: number;
    store_credit: number;
    /** A month and a day, such as 12-31, or empty. */
    birthday: string;
}

interface Standing {
    spent: number;
    level: Level | null;
    next: Level | null;
}

interface Props {
    customer: Holder;
    entries: PointsEntry[];
    rewards: Reward[];
    /** What they got for points and haven’t used online yet. */
    coupons: Coupon[];
    /** Null when there are no levels. */
    standing: Standing | null;
    referrer: { id: number; name: string; rewarded: boolean } | null;
    /** Whether bringing friends is worth points. */
    refers: boolean;
}

export default function Show({ customer, entries, rewards, coupons, standing, referrer, refers }: Props) {
    const { money } = useMoney();
    const can = useCan();

    return (
        <>
            <PageHeader
                title={customerLabel(customer)}
                description={[realName(customer.name) && customer.email, customer.phone].filter(Boolean).join(', ')}
                back={{ href: '/admin/rewards', label: 'Rewards' }}
            >
                {can('customers.view') && (
                    <Button asChild variant="outline">
                        <Link href={`/admin/customers/${customer.id}`}>Orders and details</Link>
                    </Button>
                )}
            </PageHeader>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardHeader>
                        <CardTitle>
                            <h2 className="text-2xl tabular-nums">{formatPoints(customer.points)}</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-4 text-sm">
                        <p className="text-muted-foreground">
                            {customer.points < 0
                                ? 'They got a refund after spending the points from it. What they buy next makes up for it.'
                                : `They also have ${money(customer.store_credit)} of store credit.`}
                        </p>
                        {rewards.length === 0 ? (
                            <Empty>There aren't any rewards yet. A manager can add some under Rewards.</Empty>
                        ) : (
                            <ul className="grid gap-2">
                                {rewards.map((reward) => (
                                    <li
                                        key={reward.id}
                                        className="flex items-center justify-between gap-3 rounded-lg border p-3"
                                    >
                                        <div className="min-w-0">
                                            <p className="font-medium break-words">{reward.name}</p>
                                            {(reward.kind !== 'amount' || isCoupon(reward)) && (
                                                <p>{describeReward(reward, money).filter(Boolean).join('. ')}</p>
                                            )}
                                            <p className="text-muted-foreground">
                                                {formatPoints(reward.points)}
                                                {customer.points < reward.points &&
                                                    `, ${(reward.points - customer.points).toLocaleString()} to go`}
                                            </p>
                                        </div>
                                        <EditDialog
                                            title={reward.name}
                                            trigger={<Button disabled={customer.points < reward.points}>Redeem</Button>}
                                        >
                                            {(close) => <RedeemForm {...{ customer, reward, close }} />}
                                        </EditDialog>
                                    </li>
                                ))}
                            </ul>
                        )}
                        {coupons.length > 0 && (
                            <section className="grid gap-2" aria-labelledby="coupons">
                                <h3 id="coupons" className="font-medium">
                                    Coupons they can still use online
                                </h3>
                                <ul className="grid gap-2">
                                    {coupons.map((coupon) => (
                                        <li
                                            key={coupon.id}
                                            className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-3"
                                        >
                                            <div className="min-w-0">
                                                <p className="break-words">{coupon.title}</p>
                                                <p className="font-mono text-xs">{coupon.codes[0]?.code}</p>
                                                <p className="text-muted-foreground">{describeLimits(coupon, money)}</p>
                                            </div>
                                            {can('rewards.use') && (
                                                <Confirm
                                                    label="Give points back"
                                                    question={`Give back the points for ${coupon.title}? The code stops working.`}
                                                    href={`/admin/rewards/customers/${customer.id}/coupons/${coupon.id}`}
                                                />
                                            )}
                                        </li>
                                    ))}
                                </ul>
                            </section>
                        )}
                    </CardContent>
                </Card>
                <About {...{ customer, standing, referrer, refers }} />
                <Card className="lg:col-span-3">
                    <CardHeader>
                        <CardTitle>
                            <h2>Changes</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-4 text-sm">
                        {can('rewards.manage') && (
                            <EditDialog
                                title="Change points"
                                trigger={
                                    <Button variant="outline" size="sm" className="w-fit">
                                        Add or take points
                                    </Button>
                                }
                            >
                                {(close) => <AdjustForm customer={customer} close={close} />}
                            </EditDialog>
                        )}
                        {entries.length === 0 && <p className="text-muted-foreground">Nothing yet.</p>}
                        <ul className="grid max-h-120 gap-3 overflow-y-auto">
                            {entries.map((entry) => (
                                <li key={entry.id} className="flex justify-between gap-3">
                                    <div className="min-w-0">
                                        {entry.order_id ? (
                                            <Link href={`/admin/orders/${entry.order_id}`} className="underline">
                                                {entry.note}
                                            </Link>
                                        ) : (
                                            <p className="break-words">{entry.note}</p>
                                        )}
                                        <p className="text-muted-foreground">
                                            {[formatDate(entry.happened_at), entry.user && `by ${entry.user.name}`]
                                                .filter(Boolean)
                                                .join(', ')}
                                        </p>
                                    </div>
                                    <p className="tabular-nums">
                                        {entry.points > 0 && '+'}
                                        {entry.points.toLocaleString()}
                                    </p>
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
            </div>
        </>
    );
}

function About({ customer, standing, referrer, refers }: Omit<Props, 'entries' | 'rewards' | 'coupons'>) {
    const { money } = useMoney();

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>About them</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-5 text-sm">
                {standing && (
                    <div>
                        <p className="text-muted-foreground">Level</p>
                        <p className="font-medium">
                            {standing.level
                                ? `${standing.level.name}, ${formatMultiplier(standing.level.multiplier_milli)} points`
                                : 'None yet'}
                        </p>
                        {standing.next && (
                            <p className="text-muted-foreground">
                                {money(standing.next.spend - standing.spent)} more to reach {standing.next.name}
                            </p>
                        )}
                    </div>
                )}
                <div className="flex items-start justify-between gap-3">
                    <div>
                        <p className="text-muted-foreground">Birthday</p>
                        <p className="font-medium">
                            {customer.birthday ? formatBirthday(customer.birthday) : 'Not known'}
                        </p>
                    </div>
                    <EditDialog
                        title="Birthday"
                        trigger={
                            <Button variant="outline" size="sm">
                                {customer.birthday ? 'Change' : 'Add'}
                            </Button>
                        }
                    >
                        {(close) => <BirthdayForm customer={customer} close={close} />}
                    </EditDialog>
                </div>
                {(refers || referrer) && (
                    <div className="flex items-start justify-between gap-3">
                        <div className="min-w-0">
                            <p className="text-muted-foreground">Who brought them</p>
                            {referrer ? (
                                <>
                                    <Link
                                        href={`/admin/rewards/customers/${referrer.id}`}
                                        className="font-medium underline"
                                    >
                                        {referrer.name}
                                    </Link>
                                    {!referrer.rewarded && (
                                        <p className="text-muted-foreground">Both get points after the first order.</p>
                                    )}
                                </>
                            ) : (
                                <p className="font-medium">Nobody</p>
                            )}
                        </div>
                        {!referrer && (
                            <EditDialog
                                title="Who brought them?"
                                trigger={
                                    <Button variant="outline" size="sm">
                                        Add
                                    </Button>
                                }
                            >
                                {(close) => <ReferralForm customer={customer} close={close} />}
                            </EditDialog>
                        )}
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

function BirthdayForm({ customer, close }: { customer: Holder; close: () => void }) {
    const [month = '', day = ''] = customer.birthday.split('-');
    const form = useForm({ month, day });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ month, day }) => ({ birthday: month || day ? `${month}-${day}` : '' }));
        form.put(`/admin/rewards/customers/${customer.id}/birthday`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <div className="grid grid-cols-2 gap-3">
                <SelectField
                    label="Month"
                    value={form.data.month}
                    options={[['', 'Not known'], ...months]}
                    onChange={(month) => form.setData('month', month)}
                />
                <SelectField
                    label="Day"
                    value={form.data.day}
                    options={[
                        ['', 'Not known'],
                        ...Array.from({ length: 31 }, (_, index): [string, string] => [
                            String(index + 1).padStart(2, '0'),
                            String(index + 1),
                        ]),
                    ]}
                    onChange={(day) => form.setData('day', day)}
                />
            </div>
            {errors.birthday && (
                <p role="alert" className="text-sm text-destructive">
                    {errors.birthday}
                </p>
            )}
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}

function ReferralForm({ customer, close }: { customer: Holder; close: () => void }) {
    const [person, setPerson] = useState<Person | null>(null);
    const form = useForm({});
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(() => ({ referrer_id: person?.id }));
        form.post(`/admin/rewards/customers/${customer.id}/referral`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4 text-sm">
            <p className="text-muted-foreground">Only for new customers, up to 30 days after their first order.</p>
            <CustomerField person={person} error={errors.referrer_id} onChoose={setPerson} />
            <Button disabled={form.processing || !person} className="w-fit">
                Save
            </Button>
        </form>
    );
}

function RedeemForm({ customer, reward, close }: { customer: Holder; reward: Reward; close: () => void }) {
    const { money } = useMoney();
    const [key] = useState(newKey);
    const form = useForm({ how: 'now' });
    const errors = form.errors as Record<string, string | undefined>;
    const coupon = isCoupon(reward);
    const [gives, terms] = describeReward(reward, money);
    const refused = errors.points ?? errors.reward_id;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ how }) => ({ key, reward_id: reward.id, as_credit: how === 'credit' }));
        form.post(`/admin/rewards/customers/${customer.id}/redemptions`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4 text-sm">
            <p>
                This takes {formatPoints(reward.points)} and leaves {(customer.points - reward.points).toLocaleString()}
                .
            </p>
            {coupon && <p>{[gives, terms].filter(Boolean).join('. ')}.</p>}
            {(coupon || reward.amount > 0) && (
                <SelectField
                    label="How they get it"
                    value={form.data.how}
                    options={
                        coupon
                            ? [
                                  ['now', 'Here in the store, now'],
                                  ['credit', 'A coupon for the website'],
                              ]
                            : [
                                  ['now', `${money(reward.amount)} off what they buy now`],
                                  ['credit', `${money(reward.amount)} of store credit for later`],
                              ]
                    }
                    help={
                        form.data.how === 'now'
                            ? 'Enter the discount at the register yourself.'
                            : coupon
                              ? 'They’ll find it in their account and at checkout, once they’re signed in.'
                              : undefined
                    }
                    onChange={(how) => form.setData('how', how)}
                />
            )}
            {refused && (
                <p role="alert" className="text-destructive">
                    {refused}
                </p>
            )}
            <Button disabled={form.processing} className="w-fit">
                Take the points
            </Button>
        </form>
    );
}

function AdjustForm({ customer, close }: { customer: Holder; close: () => void }) {
    const [key] = useState(newKey);
    const form = useForm({ change: 'add', points: '', note: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ change, points, note }) => ({
            key,
            points: Math.round(Number(points)) * (change === 'add' ? 1 : -1),
            note,
        }));
        form.post(`/admin/rewards/customers/${customer.id}/adjustments`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <SelectField
                label="Change"
                value={form.data.change}
                options={[
                    ['add', 'Add points'],
                    ['take', 'Take points away'],
                ]}
                onChange={(change) => form.setData('change', change)}
            />
            <TextField
                label="Points"
                type="number"
                min={1}
                step={1}
                required
                value={form.data.points}
                error={form.errors.points}
                onChange={(points) => form.setData('points', points)}
            />
            <TextField
                label="Note"
                help="Only staff see it."
                maxLength={200}
                required
                value={form.data.note}
                error={form.errors.note}
                onChange={(note) => form.setData('note', note)}
            />
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}
