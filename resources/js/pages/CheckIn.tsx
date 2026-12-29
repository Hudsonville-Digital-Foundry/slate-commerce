import { Head, usePage } from '@inertiajs/react';
import { Check, ChevronLeft, CloudOff, TriangleAlert, X } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { Scanner } from '@/components/scanner';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import {
    type Guest,
    type Kept,
    keepPage,
    recall,
    remember,
    type Scan,
    send,
    SignedOut,
    tidy,
    withWaiting,
} from '@/lib/check-in';
import { type CalendarDate, when } from '@/lib/events';
import { cn, newKey } from '@/lib/utils';

type Line = 'connected' | 'offline' | 'signed-out';

interface Verdict {
    tone: 'good' | 'careful' | 'bad';
    title: string;
    text: string;
    /** The check-in that this is about, while Slate may still say otherwise. */
    key?: string;
}

const time = (at: string) => new Date(at).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' });
const which = (guest: Guest) => (guest.of > 1 ? `Ticket ${guest.number} of ${guest.of}` : 'One ticket');

interface Props {
    date: CalendarDate;
    guests: Guest[];
    /** When Slate made the list. */
    at: string;
}

export default function CheckIn({ date, guests: loaded, at: loadedAt }: Props) {
    const store = usePage().props.store.id;

    // A page that opened without internet has an older list than this phone kept.
    const [kept, setKept] = useState<Kept>(() => {
        const before = recall(date.id);
        const newer = before && new Date(before.at) > new Date(loadedAt);

        return {
            guests: newer ? before.guests : loaded,
            at: newer ? before.at : loadedAt,
            waiting: before?.waiting ?? [],
            surprises: before?.surprises ?? [],
            saved_at: Date.now(),
        };
    });
    const [line, setLine] = useState<Line>('connected');
    const [verdict, setVerdict] = useState<Verdict | null>(null);
    const [search, setSearch] = useState('');
    const [ready, setReady] = useState(false);
    const latest = useRef(kept);
    const sending = useRef(false);
    const shown = useRef<Verdict | null>(null);

    const show = useCallback((next: Verdict | null) => {
        shown.current = next;
        setVerdict(next);
    }, []);

    const change = useCallback(
        (update: (now: Kept) => Kept) => {
            latest.current = { ...update(latest.current), saved_at: Date.now() };
            remember(date.id, latest.current);
            setKept(latest.current);
        },
        [date.id],
    );

    const sync = useCallback(async () => {
        if (sending.current) {
            return;
        }
        sending.current = true;

        const scans = latest.current.waiting.slice(0, 200);

        try {
            const { results, guests, at } = await send(date.id, store, scans);
            const names = new Map([...latest.current.guests, ...guests].map((guest) => [guest.code, guest.name]));
            const surprises: string[] = [];

            for (const { key, code, result, at: first } of results) {
                const scan = scans.find((each) => each.key === key && !each.out);
                const name = names.get(code) ?? `The ticket ${code}`;

                if (!scan || result === 'in' || result === 'out') {
                    continue;
                }

                const text =
                    result === 'again'
                        ? `${name} came in twice with the same ticket, first at ${first ? time(first) : 'another door'}.`
                        : `${name} isn't good for this event. You scanned it at ${time(scan.at)}.`;

                // Whoever stands at the door sees it right away, and hears about the others later...
                if (shown.current?.key === key) {
                    show({ tone: 'bad', title: 'Not a good ticket', text });
                } else {
                    surprises.push(text);
                }
            }

            // Someone who isn't on the old list may be on the new one...
            for (const { key, code, result } of results) {
                const guest = guests.find((each) => each.code === code);
                if (result === 'in' && guest && shown.current?.key === key) {
                    show({ tone: 'good', title: guest.name, text: which(guest) });
                }
            }

            change((now) => ({
                ...now,
                guests,
                at,
                waiting: now.waiting.filter((scan) => !scans.includes(scan)),
                surprises: [...now.surprises, ...surprises],
            }));
            setLine('connected');
        } catch (error) {
            setLine(error instanceof SignedOut ? 'signed-out' : 'offline');
        } finally {
            sending.current = false;
        }
    }, [change, date.id, show, store]);

    useEffect(() => {
        tidy();
        remember(date.id, latest.current);
        void keepPage().then(setReady);
        void sync();

        const timer = setInterval(() => void sync(), 10_000);
        const awake = () => void sync();
        window.addEventListener('online', awake);

        return () => {
            clearInterval(timer);
            window.removeEventListener('online', awake);
        };
    }, [date.id, sync]);

    useAwake();

    const guests = useMemo(() => withWaiting(kept.guests, kept.waiting), [kept]);
    const came = guests.filter((guest) => guest.checked_in_at).length;
    const words = search.trim().toLowerCase();
    const found = words ? guests.filter(({ name, code }) => `${name} ${code}`.toLowerCase().includes(words)) : guests;

    const add = (scan: Omit<Scan, 'at'>) => {
        change((now) => ({ ...now, waiting: [...now.waiting, { ...scan, at: new Date().toISOString() }] }));
        void sync();
    };

    const checkIn = (typed: string) => {
        const code = typed.trim();
        const guest = withWaiting(latest.current.guests, latest.current.waiting).find((each) => each.code === code);
        const key = newKey();

        if (guest?.checked_in_at) {
            navigator.vibrate?.([80, 60, 80]);
            show({
                tone: 'bad',
                title: 'Used already',
                text: `${guest.name} came in with this ticket at ${time(guest.checked_in_at)}.`,
            });

            return;
        }

        navigator.vibrate?.(60);
        show(
            guest
                ? { tone: 'good', title: guest.name, text: which(guest), key }
                : {
                      tone: 'careful',
                      title: 'Not on the list here',
                      text:
                          line === 'connected'
                              ? 'Checking with Slate...'
                              : 'It may be a new ticket, or one for another day. This phone asks Slate when the internet is back.',
                      key,
                  },
        );
        add({ key, code, out: false });
    };

    const undo = (guest: Guest) => {
        show(null);
        add({ key: guest.check_in_key, code: guest.code, out: true });
    };

    return (
        <div className="min-h-screen bg-background">
            <Head title={`Check in: ${date.title}`} />
            <main className="mx-auto grid max-w-md gap-4 p-4 pb-16">
                <header className="grid gap-1">
                    <a
                        href={`/admin/events/dates/${date.id}`}
                        className="flex w-fit items-center gap-1 text-sm text-muted-foreground"
                    >
                        <ChevronLeft className="size-4" aria-hidden /> Back
                    </a>
                    <h1 className="text-xl font-semibold tracking-tight">{date.title}</h1>
                    <p className="text-sm text-muted-foreground">{when(date.starts_at, date.time_zone)}</p>
                </header>
                {date.canceled && (
                    <p role="alert" className="rounded-lg bg-danger-soft p-3 text-sm text-destructive">
                        This date is canceled.
                    </p>
                )}
                <Connection line={line} waiting={kept.waiting.length} ready={ready} />
                <Scanner onCode={checkIn} />
                <div aria-live="assertive">{verdict && <Answer verdict={verdict} close={() => show(null)} />}</div>
                {kept.surprises.length > 0 && (
                    <section className="grid gap-2 rounded-xl border border-destructive/40 p-4 text-sm">
                        <h2 className="font-semibold">Worth a look</h2>
                        <ul className="grid gap-1">
                            {kept.surprises.map((text, index) => (
                                <li key={index}>{text}</li>
                            ))}
                        </ul>
                        <Button
                            variant="outline"
                            size="sm"
                            className="w-fit"
                            onClick={() => change((now) => ({ ...now, surprises: [] }))}
                        >
                            Got it
                        </Button>
                    </section>
                )}
                <section className="grid gap-3">
                    <div className="flex items-baseline justify-between gap-2">
                        <h2 className="font-semibold">Guests</h2>
                        <p className="text-sm text-muted-foreground tabular-nums">
                            {came} of {guests.length} are in
                        </p>
                    </div>
                    <Input
                        type="search"
                        aria-label="Find a guest"
                        placeholder="Name or ticket code"
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                    />
                    {found.length === 0 && (
                        <p className="text-sm text-muted-foreground">
                            {words ? 'Nobody matches.' : 'Nobody has a ticket yet.'}
                        </p>
                    )}
                    <ul className="divide-y rounded-xl border bg-card">
                        {found.map((guest) => (
                            <li key={guest.code} className="flex items-center justify-between gap-3 p-3">
                                <div className="min-w-0">
                                    <p className="truncate font-medium">{guest.name}</p>
                                    <p className="text-xs text-muted-foreground">
                                        {which(guest)}
                                        {guest.checked_in_at && `, in since ${time(guest.checked_in_at)}`}
                                    </p>
                                </div>
                                {guest.checked_in_at ? (
                                    <Button variant="ghost" size="sm" onClick={() => undo(guest)}>
                                        Undo
                                    </Button>
                                ) : (
                                    <Button variant="outline" size="sm" onClick={() => checkIn(guest.code)}>
                                        Let in
                                    </Button>
                                )}
                            </li>
                        ))}
                    </ul>
                </section>
            </main>
        </div>
    );
}

function Connection({ line, waiting, ready }: { line: Line; waiting: number; ready: boolean }) {
    const left = waiting === 1 ? 'One check-in waits' : `${waiting} check-ins wait`;

    if (line === 'signed-out') {
        return (
            <p role="status" className="rounded-lg bg-warning-soft p-3 text-sm">
                You've been signed out. {waiting > 0 && `${left} on this phone. `}
                <a href="/admin/login" target="_blank" rel="noreferrer" className="font-medium underline">
                    Sign in again
                </a>{' '}
                and come back to this page.
            </p>
        );
    }

    if (line === 'offline') {
        return (
            <p role="status" className="flex gap-2 rounded-lg bg-warning-soft p-3 text-sm">
                <CloudOff className="mt-0.5 size-4 shrink-0" aria-hidden />
                <span>
                    No internet. Keep scanning, because this phone has the list.{' '}
                    {waiting > 0 && `${left} here until it's back.`}
                </span>
            </p>
        );
    }

    return (
        <p role="status" className="text-xs text-muted-foreground">
            {ready ? 'Connected, and ready to go on without internet.' : 'Connected.'}
        </p>
    );
}

const looks = {
    good: { box: 'bg-success text-background', Icon: Check },
    careful: { box: 'bg-warning-soft text-foreground', Icon: TriangleAlert },
    bad: { box: 'bg-destructive text-background', Icon: X },
};

function Answer({ verdict, close }: { verdict: Verdict; close: () => void }) {
    const { box, Icon } = looks[verdict.tone];

    return (
        <button
            type="button"
            onClick={close}
            className={cn('flex w-full items-center gap-4 rounded-xl p-4 text-left', box)}
        >
            <Icon className="size-9 shrink-0" aria-hidden />
            <span className="min-w-0">
                <span className="block text-lg leading-tight font-semibold break-words">{verdict.title}</span>
                <span className="block text-sm">{verdict.text}</span>
            </span>
        </button>
    );
}

/** Keeps the screen on, where the browser can. */
function useAwake() {
    useEffect(() => {
        let lock: WakeLockSentinel | undefined;
        const hold = () => {
            if (document.visibilityState === 'visible') {
                navigator.wakeLock
                    ?.request('screen')
                    .then((held) => (lock = held))
                    .catch(() => {});
            }
        };

        hold();
        document.addEventListener('visibilitychange', hold);

        return () => {
            document.removeEventListener('visibilitychange', hold);
            void lock?.release();
        };
    }, []);
}
