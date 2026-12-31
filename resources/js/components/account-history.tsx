import type {
    Booking,
    Consignment,
    ConsignmentPage,
    CreditChange,
    Order,
    OwnReview,
    Page,
    Repair,
    Rewards,
    Subscription,
    TradeIn,
} from '@slate-commerce/storefront';
import { type FormEvent, useState } from 'react';

import { HistoryList, LinkButton, Row, useAttempt } from '@/components/account';
import { SelectField, TextField } from '@/components/field';
import { Stars } from '@/components/stars';
import { Button } from '@/components/ui/button';
import { account, type History, repairStates, slate, stateOfOrder, stateOfSubscription } from '@/lib/account';
import { endDay } from '@/lib/consignment';
import { span } from '@/lib/events';
import { describeLimits } from '@/lib/goods';
import { formatDay, formatMoney } from '@/lib/money';
import { newKey } from '@/lib/utils';

const several = (quantity: number, title: string) => (quantity > 1 ? `${quantity} × ${title}` : title);

export function Orders({ history }: { history: History<Page<Order>> }) {
    return (
        <HistoryList history={history} empty="You haven't ordered anything yet.">
            {(order) => (
                <Row
                    key={order.number}
                    title={`Order ${order.number}`}
                    href={order.url}
                    about={order.items.map((item) => several(item.quantity, item.title)).join(', ')}
                    value={formatMoney(order.total, order.currency)}
                    state={`${stateOfOrder(order)} · ${formatDay(order.placed_at)}`}
                >
                    {order.parcels.length > 0 && (
                        <ul className="grid gap-1 rounded-lg bg-muted px-3 py-2">
                            {order.parcels.map((parcel, index) => (
                                <ParcelLine key={index} parcel={parcel} />
                            ))}
                        </ul>
                    )}
                </Row>
            )}
        </HistoryList>
    );
}

function ParcelLine({ parcel: { company, number, url, sent_at: sentAt } }: { parcel: Order['parcels'][number] }) {
    const name = [company, number].filter(Boolean).join(' ');

    return (
        <li className="flex flex-wrap justify-between gap-x-4 wrap-anywhere">
            <span>
                Sent {formatDay(sentAt)}
                {name && `, ${name}`}
            </span>
            {url && (
                <a href={url} className="underline underline-offset-4" aria-label={`Track it: ${name}`}>
                    Track it
                </a>
            )}
        </li>
    );
}

export function Repairs({ history }: { history: History<Page<Repair>> }) {
    return (
        <HistoryList history={history} empty="You have no repairs.">
            {(repair) => (
                <Row
                    key={repair.number}
                    title={repair.device}
                    href={repair.url}
                    about={
                        <>
                            <p>{repair.problem}</p>
                            <p>
                                Repair {repair.number}, brought in on {formatDay(repair.created_at)}
                            </p>
                        </>
                    }
                    value={repair.total !== null && formatMoney(repair.total, repair.currency)}
                    state={repairStates[repair.status]}
                >
                    {repair.amount_due > 0 && (
                        <p>
                            You can pay {formatMoney(repair.amount_due, repair.currency)} now.{' '}
                            <a href={repair.url} className="underline underline-offset-4">
                                Pay online
                            </a>
                        </p>
                    )}
                </Row>
            )}
        </HistoryList>
    );
}

export function Subscriptions({ history }: { history: History<Page<Subscription>> }) {
    return (
        <HistoryList history={history} empty="You have no subscriptions.">
            {(subscription) => (
                <Row
                    key={subscription.url}
                    title={subscription.items.map((item) => several(item.quantity, item.title)).join(', ')}
                    href={subscription.url}
                    about="Skip an order, take a break, or cancel on its page."
                    value={`${formatMoney(subscription.subtotal, subscription.currency)} ${subscription.every}`}
                    state={stateOfSubscription(subscription)}
                />
            )}
        </HistoryList>
    );
}

export function Tickets({ history }: { history: History<Page<Booking>> }) {
    return (
        <HistoryList history={history} empty="You have no tickets.">
            {(booking) => (
                <Row
                    key={booking.url}
                    title={booking.title}
                    href={booking.url}
                    about={
                        <>
                            <p>{span(booking.starts_at, booking.ends_at, booking.time_zone)}</p>
                            {booking.place && <p>{booking.place}</p>}
                        </>
                    }
                    state={
                        booking.canceled
                            ? 'Canceled'
                            : [
                                  booking.tickets === 1 ? '1 ticket' : `${booking.tickets} tickets`,
                                  booking.over && 'over',
                              ]
                                  .filter(Boolean)
                                  .join(', ')
                    }
                />
            )}
        </HistoryList>
    );
}

const paidIn: Record<TradeIn['payout'], string> = {
    '': '',
    cash: 'Paid in cash',
    credit: 'Paid in store credit',
    check: 'Paid by check',
};

export function TradeIns({ history }: { history: History<Page<TradeIn>> }) {
    return (
        <HistoryList history={history} empty="You haven't traded anything in yet.">
            {(trade) => {
                const money = (amount: number) => formatMoney(amount, trade.currency);

                return (
                    <Row
                        key={trade.number}
                        title={`Trade-in ${trade.number}`}
                        about={trade.items
                            .map(
                                (item) =>
                                    several(item.quantity, item.title) + (item.condition && ` (${item.condition})`),
                            )
                            .join(', ')}
                        value={
                            trade.status === 'accepted'
                                ? money(trade.total)
                                : `${money(trade.credit)} credit or ${money(trade.cash)} cash`
                        }
                        state={`${
                            {
                                offered: 'Our offer',
                                accepted: paidIn[trade.payout],
                                declined: 'You kept it',
                            }[trade.status]
                        } · ${formatDay(trade.decided_at ?? trade.created_at)}`}
                    >
                        {trade.status === 'offered' && <p>Tell us at the counter which one you'd like.</p>}
                    </Row>
                );
            }}
        </HistoryList>
    );
}

export function Consignments({ history }: { history: History<ConsignmentPage> }) {
    const { page } = history;
    const money = (amount: number) => formatMoney(amount, page?.currency ?? 'USD');

    return (
        <div className="grid gap-6">
            {page && (
                <div className="grid gap-1">
                    <p className="text-2xl font-semibold tabular-nums">{money(page.owed)}</p>
                    <p className="text-muted-foreground">
                        {page.owed === 0
                            ? "We don't owe you anything right now."
                            : page.payable === page.owed
                              ? "That's what we owe you, and you can have it now."
                              : `That's what we owe you. You can have ${money(page.payable)} now. We hold the rest for a while, in case a buyer returns something.`}
                    </p>
                </div>
            )}
            <HistoryList history={history} empty="We aren't selling anything for you right now.">
                {(consignment) => (
                    <Row
                        key={consignment.number}
                        title={`Consignment ${consignment.number}`}
                        about={`On sale until ${endDay(consignment.ends_at)}`}
                    >
                        <ul className="grid gap-2">
                            {consignment.items.map((item, index) => (
                                <li key={index} className="flex flex-wrap justify-between gap-x-6">
                                    <span className="min-w-0 flex-1 basis-52 break-words">
                                        {several(item.quantity, item.title)}
                                        {item.condition && ` (${item.condition})`}
                                        <span className="block text-muted-foreground">
                                            {money(item.price)}, and you get {item.share_percent}%
                                        </span>
                                    </span>
                                    <span className="text-muted-foreground">{whereabouts(item)}</span>
                                </li>
                            ))}
                        </ul>
                    </Row>
                )}
            </HistoryList>
            {page && page.payouts.length > 0 && (
                <section className="grid gap-4 border-t pt-5" aria-labelledby="payouts">
                    <h3 id="payouts" className="font-semibold">
                        What we've paid you
                    </h3>
                    <ul className="divide-y">
                        {page.payouts.map((payout) => (
                            <Row
                                key={payout.number}
                                title={paidIn[payout.method]}
                                value={money(payout.amount)}
                                state={formatDay(payout.paid_at)}
                            />
                        ))}
                    </ul>
                </section>
            )}
        </div>
    );
}

function whereabouts({ quantity, sold, returned }: Consignment['items'][number]): string {
    const left = quantity - sold - returned;

    if (quantity === 1) {
        return sold ? 'Sold' : returned ? 'Back with you' : 'On sale';
    }

    return [sold > 0 && `${sold} sold`, left > 0 && `${left} on sale`, returned > 0 && `${returned} back with you`]
        .filter(Boolean)
        .join(', ');
}

const reasons: Record<CreditChange['kind'], string> = {
    trade_in: 'Trade-in',
    consignment: 'Consignment payout',
    order: 'Used for an order',
    released: "Back from an order that wasn't paid",
    refund: 'Refund',
    used: 'Used in the store',
    adjusted: 'Changed by the store',
    reward: 'For your points',
};

export function StoreCredit({ history, balance }: { history: History<Page<CreditChange>>; balance: string }) {
    const { account: found } = account.getState();

    return (
        <div className="grid gap-6">
            <div className="grid gap-1">
                <p className="text-2xl font-semibold tabular-nums">{balance}</p>
                <p className="text-muted-foreground">That's what you have to spend.</p>
            </div>
            <HistoryList history={history} empty="Nothing has changed yet.">
                {(change) => (
                    <Row
                        key={`${change.happened_at} ${change.kind} ${change.amount}`}
                        title={reasons[change.kind]}
                        value={(change.amount > 0 ? '+' : '') + formatMoney(change.amount, found?.currency ?? 'USD')}
                        state={formatDay(change.happened_at)}
                    />
                )}
            </HistoryList>
        </div>
    );
}

const verdicts: Record<OwnReview['status'], string> = {
    pending: "We'll have a look at it first",
    published: 'Published',
    rejected: 'Not shown',
};

export function Reviews({ history }: { history: History<Page<OwnReview>> }) {
    const { busy, attempt, says } = useAttempt();

    return (
        <div className="grid gap-4">
            <HistoryList history={history} empty="You haven't reviewed anything yet.">
                {(review) => (
                    <Row
                        key={review.id}
                        title={review.product.title}
                        about={
                            <>
                                <Stars rating={review.rating} />
                                <p>{review.body}</p>
                            </>
                        }
                        state={verdicts[review.status]}
                    >
                        <LinkButton
                            disabled={busy}
                            label={`Delete your review of ${review.product.title}`}
                            onClick={() =>
                                attempt(async () => {
                                    await slate.account.deleteReview(review.id);
                                    await history.reload();
                                })
                            }
                        >
                            Delete
                        </LinkButton>
                    </Row>
                )}
            </HistoryList>
            {says}
        </div>
    );
}

const points = (count: number) => (count === 1 ? '1 point' : `${count.toLocaleString()} points`);

export function RewardsPanel({ rewards, onChange }: { rewards: Rewards; onChange: (rewards: Rewards) => void }) {
    const { busy, attempt, says } = useAttempt();
    const { standing, birthday, referral } = rewards;
    const money = (amount: number) => formatMoney(amount, rewards.currency);

    const redeem = ({ id, amount, gives }: Offered, key: string, onRedeemed: () => void) =>
        attempt(
            async () => {
                const changed = await slate.account.redeem(id, key);
                onRedeemed();
                onChange(changed);
                await account.load();
            },
            gives === 'coupon'
                ? 'It’s yours. Add what you want to your cart, and use it at checkout.'
                : `You have ${money(amount)} more store credit.`,
        );

    return (
        <div className="grid gap-6">
            <div className="grid gap-1">
                <p className="text-2xl font-semibold tabular-nums">{points(rewards.points)}</p>
                <p className="text-muted-foreground">
                    {[
                        standing?.level &&
                            `You're on the ${standing.level} level, so your orders earn ${standing.multiplier} times the points.`,
                        standing?.next &&
                            `Spend ${money(standing.next.spend - standing.spent)} more to reach ${standing.next.name}.`,
                        !standing && "You'll earn more when you buy something.",
                    ]
                        .filter(Boolean)
                        .join(' ')}
                </p>
            </div>
            {says}
            {rewards.rewards.length > 0 && (
                <ul className="divide-y">
                    {rewards.rewards.map((reward) => (
                        <Offer
                            key={reward.id}
                            reward={reward}
                            missing={reward.points - rewards.points}
                            money={money}
                            busy={busy}
                            onRedeem={(key, onRedeemed) => redeem(reward, key, onRedeemed)}
                        />
                    ))}
                </ul>
            )}
            {rewards.coupons.length > 0 && (
                <section className="grid gap-3 border-t pt-5" aria-labelledby="coupons">
                    <h3 id="coupons" className="font-semibold">
                        Ready to use
                    </h3>
                    <p>You’ll find these at checkout. Each one works once.</p>
                    <ul className="divide-y">
                        {rewards.coupons.map((coupon) => (
                            <Row
                                key={coupon.id}
                                title={coupon.name}
                                about={describeLimits(coupon, money)}
                                state={coupon.code}
                            >
                                <LinkButton
                                    disabled={busy}
                                    onClick={() =>
                                        void attempt(
                                            async () => onChange(await slate.account.returnCoupon(coupon.id)),
                                            'You have your points back.',
                                        )
                                    }
                                >
                                    Give it back for the points
                                </LinkButton>
                            </Row>
                        ))}
                    </ul>
                </section>
            )}
            {referral && (
                <section className="grid gap-3 border-t pt-5" aria-labelledby="friends">
                    <h3 id="friends" className="font-semibold">
                        Bring a friend
                    </h3>
                    <p>
                        {[
                            `Your code is ${referral.code}.`,
                            referral.points > 0 && `You get ${points(referral.points)} after a friend's first order.`,
                            referral.friend_points > 0 && `Your friend gets ${points(referral.friend_points)}.`,
                        ]
                            .filter(Boolean)
                            .join(' ')}
                    </p>
                    {referral.takes_code && <ReferralForm onChange={onChange} />}
                </section>
            )}
            {birthday && birthday.date === '' && <BirthdayForm points={birthday.points} onChange={onChange} />}
            {rewards.changes.length > 0 && (
                <section className="grid gap-4 border-t pt-5" aria-labelledby="points">
                    <h3 id="points" className="font-semibold">
                        How you got here
                    </h3>
                    <ul className="divide-y">
                        {rewards.changes.map((change, index) => (
                            <Row
                                key={index}
                                title={change.note}
                                value={(change.points > 0 ? '+' : '') + change.points.toLocaleString()}
                                state={formatDay(change.happened_at)}
                            />
                        ))}
                    </ul>
                </section>
            )}
        </div>
    );
}

type Offered = Rewards['rewards'][number];

interface OfferProps {
    reward: Offered;
    /** How many points the customer still needs. */
    missing: number;
    money: (amount: number) => string;
    busy: boolean;
    onRedeem: (key: string, onRedeemed: () => void) => Promise<void>;
}

function Offer({ reward, missing, money, busy, onRedeem }: OfferProps) {
    // Pressing twice, or again after the connection dropped, uses the points once...
    const [key, setKey] = useState(newKey);

    return (
        <Row
            title={reward.name}
            about={[points(reward.points), describeLimits(reward, money)].filter(Boolean).join('. ')}
            state={
                missing > 0 ? `${missing.toLocaleString()} to go` : reward.gives === '' && 'Ask for it at the counter'
            }
        >
            {missing <= 0 && reward.gives !== '' && (
                <Button
                    size="sm"
                    className="w-fit"
                    disabled={busy}
                    onClick={() => onRedeem(key, () => setKey(newKey()))}
                >
                    {reward.gives === 'credit' ? `Get ${money(reward.amount)} of store credit` : 'Get this'}
                </Button>
            )}
        </Row>
    );
}

function ReferralForm({ onChange }: { onChange: (rewards: Rewards) => void }) {
    const [code, setCode] = useState('');
    const { busy, attempt, says } = useAttempt();

    const submit = (event: FormEvent) => {
        event.preventDefault();
        void attempt(async () => onChange(await slate.account.enterReferral(code)));
    };

    return (
        <form onSubmit={submit} className="grid max-w-sm gap-3">
            <TextField
                label="Did a friend bring you? Enter their code"
                autoComplete="off"
                required
                maxLength={20}
                value={code}
                onChange={setCode}
            />
            {says}
            <Button variant="outline" disabled={busy} className="w-fit">
                Save code
            </Button>
        </form>
    );
}

const twoDigits = (number: number) => String(number).padStart(2, '0');
const months = Array.from({ length: 12 }, (_, index): [string, string] => [
    twoDigits(index + 1),
    new Date(2000, index).toLocaleDateString(undefined, { month: 'long' }),
]);
const days = Array.from({ length: 31 }, (_, index): [string, string] => [twoDigits(index + 1), String(index + 1)]);

function BirthdayForm({ points: gift, onChange }: { points: number; onChange: (rewards: Rewards) => void }) {
    const [month, setMonth] = useState('01');
    const [day, setDay] = useState('01');
    const { busy, attempt, says } = useAttempt();

    const submit = (event: FormEvent) => {
        event.preventDefault();
        void attempt(async () => onChange(await slate.account.setBirthday(`${month}-${day}`)));
    };

    return (
        <form onSubmit={submit} className="grid gap-3 border-t pt-5">
            <h3 className="font-semibold">Your birthday</h3>
            <p>Get {points(gift)} each year. You can only enter it once, so check it first.</p>
            <div className="flex flex-wrap gap-3">
                <SelectField label="Month" value={month} options={months} onChange={setMonth} />
                <SelectField label="Day" value={day} options={days} onChange={setDay} />
            </div>
            {says}
            <Button variant="outline" disabled={busy} className="w-fit">
                Save birthday
            </Button>
        </form>
    );
}
