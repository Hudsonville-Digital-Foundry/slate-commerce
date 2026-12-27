import { Link } from '@inertiajs/react';
import { ChevronLeft, ChevronRight, ImageIcon, Mail, Plus, Share2 } from 'lucide-react';

import { Empty, Notice, PageHeader, Status, ToneIcon, toneOf } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { dayOf, monthFrom, type NetworkNames, type SocialAccount, type SocialPost, weeksOf } from '@/lib/social';
import { cn } from '@/lib/utils';

interface CampaignEntry {
    id: number;
    name: string;
    status: string;
    at: string;
}

interface Props {
    month: string;
    posts: SocialPost[];
    unplanned: SocialPost[];
    campaigns: CampaignEntry[];
    accounts: SocialAccount[];
    networks: NetworkNames;
}

interface Entry {
    key: string;
    href: string;
    at: Date;
    title: string;
    note: string;
    status: string;
    image: string;
    campaign: boolean;
}

const root = '/admin/marketing/social';
const weekdays = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

const titleOf = (post: SocialPost) => post.text || post.link_title || post.link || 'Empty post';

export default function Index({ month, posts, unplanned, campaigns, accounts, networks }: Props) {
    const networkName = (id: string) => networks[id] ?? id;
    const networksOf = (post: SocialPost) =>
        [...new Set(post.deliveries.map(({ network }) => networkName(network)))].join(', ') || 'No account yet';
    const owner = useCan()('modules.manage');
    const connected = accounts.length > 0;
    const entries: Entry[] = [
        ...posts.map((post) => ({
            key: `post-${post.id}`,
            href: `${root}/posts/${post.id}`,
            at: new Date(post.scheduled_at ?? 0),
            title: titleOf(post),
            note: networksOf(post),
            status: post.status,
            image: post.images[0]?.url ?? '',
            campaign: false,
        })),
        ...campaigns.map((campaign) => ({
            key: `campaign-${campaign.id}`,
            href: `/admin/marketing/campaigns/${campaign.id}`,
            at: new Date(campaign.at),
            title: campaign.name,
            note: 'Email campaign',
            status: campaign.status,
            image: '',
            campaign: true,
        })),
    ].toSorted((a, b) => a.at.getTime() - b.at.getTime());

    return (
        <>
            <PageHeader
                ofStore
                title="Social media"
                description="Plan posts for your accounts, next to your email campaigns."
                back={{ href: '/admin/marketing', label: 'Marketing' }}
            >
                {connected && (
                    <Button asChild>
                        <Link href={`${root}/posts/create`}>New post</Link>
                    </Button>
                )}
            </PageHeader>
            {accounts
                .filter(({ problem }) => problem)
                .map((account) => (
                    <Notice key={account.id} tone="danger">
                        {networkName(account.network)}, {account.name}: {account.problem}{' '}
                        {owner && <Link href={`${root}/accounts/${account.id}`}>See the account</Link>}
                    </Notice>
                ))}
            {connected ? (
                <Calendar month={month} entries={entries} />
            ) : (
                <Empty
                    icon={Share2}
                    title="No accounts yet"
                    action={
                        owner && (
                            <Button asChild>
                                <Link href={`${root}/accounts/create`}>Connect an account</Link>
                            </Button>
                        )
                    }
                >
                    {owner
                        ? 'Connect Facebook, Instagram, Threads or Bluesky, and Slate posts there at the times you choose.'
                        : 'Someone who can manage modules has to connect an account first.'}
                </Empty>
            )}
            {connected && (
                <div className="grid items-start gap-6 lg:grid-cols-2">
                    <Card>
                        <CardHeader>
                            <CardTitle>Drafts without a date</CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-2">
                            {unplanned.length === 0 && (
                                <p className="text-sm text-muted-foreground">
                                    Ideas that you save without a time show up here.
                                </p>
                            )}
                            {unplanned.map((post) => (
                                <Link
                                    key={post.id}
                                    href={`${root}/posts/${post.id}`}
                                    className="grid rounded-md border p-3 text-sm outline-none hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring"
                                >
                                    <span className="truncate font-medium">{titleOf(post)}</span>
                                    <span className="text-muted-foreground">{networksOf(post)}</span>
                                </Link>
                            ))}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader className="flex flex-wrap items-center justify-between gap-2">
                            <CardTitle>Accounts</CardTitle>
                            {owner && (
                                <Button asChild variant="outline" size="sm">
                                    <Link href={`${root}/accounts/create`}>Connect an account</Link>
                                </Button>
                            )}
                        </CardHeader>
                        <CardContent className="grid gap-2">
                            {accounts.map((account) => (
                                <div
                                    key={account.id}
                                    className="flex items-center justify-between gap-3 rounded-md border p-3 text-sm"
                                >
                                    <span className="min-w-0">
                                        <span className="block truncate font-medium">{account.name}</span>
                                        <span className="text-muted-foreground">{networkName(account.network)}</span>
                                    </span>
                                    {owner && (
                                        <Button asChild variant="ghost" size="sm">
                                            <Link
                                                href={`${root}/accounts/${account.id}`}
                                                aria-label={`Settings of ${account.name}`}
                                            >
                                                Settings
                                            </Link>
                                        </Button>
                                    )}
                                </div>
                            ))}
                        </CardContent>
                    </Card>
                </div>
            )}
        </>
    );
}

function Calendar({ month, entries }: { month: string; entries: Entry[] }) {
    const weeks = weeksOf(month);
    const today = dayOf(new Date());
    const name = new Date(`${month}-15T12:00`).toLocaleDateString(undefined, { month: 'long', year: 'numeric' });
    const days = weeks.flat();
    const on = (day: Date) => entries.filter(({ at }) => dayOf(at) === dayOf(day));
    const ofMonth = days.filter((day) => dayOf(day).startsWith(month) && on(day).length > 0);

    return (
        <section aria-label={name} className="grid gap-3">
            <div className="flex items-center gap-2">
                <h2 className="mr-auto text-lg font-semibold">{name}</h2>
                <Button asChild variant="outline" size="icon">
                    <Link href={`${root}?month=${monthFrom(month, -1)}`} aria-label="Month before" preserveScroll>
                        <ChevronLeft aria-hidden />
                    </Link>
                </Button>
                <Button asChild variant="outline" size="icon">
                    <Link href={`${root}?month=${monthFrom(month, 1)}`} aria-label="Month after" preserveScroll>
                        <ChevronRight aria-hidden />
                    </Link>
                </Button>
            </div>
            <table className="hidden w-full table-fixed border-collapse overflow-hidden rounded-lg border bg-card md:table">
                <thead>
                    <tr>
                        {weekdays.map((weekday) => (
                            <th
                                key={weekday}
                                scope="col"
                                abbr={weekday}
                                className="border-b p-2 text-left text-xs font-medium text-muted-foreground"
                            >
                                {weekday.slice(0, 3)}
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {weeks.map((week) => (
                        <tr key={dayOf(week[0] ?? new Date())}>
                            {week.map((day) => (
                                <Day
                                    key={dayOf(day)}
                                    day={day}
                                    today={today}
                                    outside={!dayOf(day).startsWith(month)}
                                    entries={on(day)}
                                />
                            ))}
                        </tr>
                    ))}
                </tbody>
            </table>
            <div className="grid gap-4 md:hidden">
                {ofMonth.length === 0 && <Empty>Nothing is planned this month.</Empty>}
                {ofMonth.map((day) => (
                    <div key={dayOf(day)} className="grid gap-2">
                        <h3 className="text-sm font-medium">
                            {day.toLocaleDateString(undefined, { weekday: 'long', month: 'long', day: 'numeric' })}
                        </h3>
                        {on(day).map((entry) => (
                            <EntryLink key={entry.key} entry={entry} />
                        ))}
                    </div>
                ))}
            </div>
        </section>
    );
}

function Day({ day, today, outside, entries }: { day: Date; today: string; outside: boolean; entries: Entry[] }) {
    const date = dayOf(day);
    const label = day.toLocaleDateString(undefined, { month: 'long', day: 'numeric' });
    const at = new Date(day.getFullYear(), day.getMonth(), day.getDate(), 10);

    return (
        <td className={cn('group h-28 border p-1.5 align-top', outside && 'bg-muted/40')}>
            <div className="mb-1 flex h-6 items-center justify-between">
                <time
                    dateTime={date}
                    className={cn(
                        'grid size-6 place-items-center rounded-full text-xs',
                        outside && 'text-muted-foreground',
                        date === today && 'bg-primary font-semibold text-primary-foreground',
                    )}
                >
                    {day.getDate()}
                </time>
                {date >= today && (
                    <Link
                        href={`${root}/posts/create?at=${encodeURIComponent(at.toISOString())}`}
                        aria-label={`New post on ${label}`}
                        className="rounded p-0.5 text-muted-foreground opacity-0 outline-none group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <Plus className="size-4" aria-hidden />
                    </Link>
                )}
            </div>
            <div className="grid gap-1">
                {entries.map((entry) => (
                    <EntryLink key={entry.key} entry={entry} small />
                ))}
            </div>
        </td>
    );
}

const edges: Record<string, string> = {
    scheduled: 'border-l-warning',
    sending: 'border-l-warning',
    posted: 'border-l-success',
    sent: 'border-l-success',
    failed: 'border-l-destructive',
};

function EntryLink({ entry, small = false }: { entry: Entry; small?: boolean }) {
    const time = entry.at.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' });
    const Icon = entry.campaign ? Mail : ImageIcon;

    return (
        <Link
            href={entry.href}
            className={cn(
                'flex min-w-0 items-center gap-2 rounded-md border border-l-4 bg-background outline-none hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring',
                edges[entry.status] ?? 'border-l-border',
                small ? 'p-1 text-xs' : 'p-3 text-sm',
            )}
        >
            {entry.image ? (
                <img
                    src={entry.image}
                    alt=""
                    className={cn('shrink-0 rounded object-cover', small ? 'size-7' : 'size-10')}
                />
            ) : (
                entry.campaign && <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
            )}
            <span className="min-w-0 flex-1">
                <span className="block truncate font-medium">{entry.title}</span>
                <span className="block truncate text-muted-foreground">
                    {time}, {small && entry.status === 'draft' ? 'draft' : entry.note}
                </span>
            </span>
            {small ? (
                <>
                    <ToneIcon tone={toneOf(entry.status)} className="size-3.5 shrink-0" />
                    <span className="sr-only">{entry.status}</span>
                </>
            ) : (
                <Status value={entry.status} />
            )}
        </Link>
    );
}
