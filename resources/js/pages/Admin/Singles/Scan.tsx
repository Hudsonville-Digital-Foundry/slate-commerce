import { Link, router, useForm, usePage } from '@inertiajs/react';
import { ScanLine, Search as SearchIcon, Trash2 } from 'lucide-react';
import { type FormEvent, type RefObject, useCallback, useEffect, useRef, useState } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader } from '@/components/admin';
import { CardCamera } from '@/components/card-camera';
import { CheckField, MoneyField, Select, SelectField, TextField } from '@/components/field';
import { CustomerField, type Person } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { useCan } from '@/lib/access';
import { useMoney } from '@/lib/money';
import { call, type Habits, type Picture, pictureFrom, Refused, type Scan as Scanned } from '@/lib/scans';
import { type CatalogCard, type Condition, type Game, type Lot, offerText, printing } from '@/lib/singles';
import { newKey } from '@/lib/utils';
import type { Location } from '@/types';

interface Props {
    /** The newest comes first. */
    scans: Scanned[];
    /** The open lot that the cards came in with. */
    lot: Lot | null;
    /** Whether a card scanner is switched on. */
    can_scan: boolean;
    /** The games that the scanner knows. */
    games: Game[];
    /** The games that staff can find cards of by name. */
    search_games: Game[];
    locations: Location[];
    conditions: Condition[];
    languages: { code: string; name: string }[];
    graders: string[];
}

const path = '/admin/singles/scans';
// Asking for a few at once keeps up with somebody who lays down cards quickly...
const atOnce = 3;
const waitBeforeRetry = 5000;

/** Changes that were typed and aren't saved yet, by scan. */
type Saves = RefObject<Map<number, () => Promise<unknown>>>;

const saveAll = (saves: Saves) => Promise.all([...saves.current.values()].map((save) => save()));

interface Waiting extends Picture {
    key: string;
    habits: Habits;
}

/** Sends photos to the scanner, a few at a time, and holds on to them while the connection is gone. */
function useQueue(store: number, lot: number, onScan: (scan: Scanned) => void) {
    const [waiting, setWaiting] = useState<Waiting[]>([]);
    const [refusal, setRefusal] = useState('');
    const [offline, setOffline] = useState(false);
    const busy = useRef(new Set<string>());
    const [round, setRound] = useState(0);

    useEffect(() => {
        if (refusal || offline) {
            return;
        }

        for (const each of waiting.filter(({ key }) => !busy.current.has(key)).slice(0, atOnce - busy.current.size)) {
            busy.current.add(each.key);

            const form = new FormData();
            form.set('photo', each.photo, 'card.jpg');
            form.set('small', each.small);
            form.set('key', each.key);
            form.set('lot', String(lot));
            form.set('game', each.habits.game);
            form.set('condition', each.habits.condition);
            form.set('foil', each.habits.foil ? '1' : '0');
            form.set('language', each.habits.language);

            call<Scanned>(store, 'POST', path, form)
                .then(
                    (scan) => {
                        onScan(scan);
                        setWaiting((now) => now.filter(({ key }) => key !== each.key));
                    },
                    (error: Error) => (error instanceof Refused ? setRefusal(error.message) : setOffline(true)),
                )
                .finally(() => {
                    busy.current.delete(each.key);
                    setRound((count) => count + 1);
                });
        }
    }, [waiting, refusal, offline, round, store, lot, onScan]);

    useEffect(() => {
        if (!offline) {
            return;
        }

        const again = () => setOffline(false);
        const timer = setTimeout(again, waitBeforeRetry);
        window.addEventListener('online', again);

        return () => {
            clearTimeout(timer);
            window.removeEventListener('online', again);
        };
    }, [offline]);

    const some = waiting.length > 0;
    useEffect(() => {
        if (!some) {
            return;
        }

        const warn = (event: BeforeUnloadEvent) => event.preventDefault();
        window.addEventListener('beforeunload', warn);

        return () => window.removeEventListener('beforeunload', warn);
    }, [some]);

    return {
        waiting: waiting.length,
        offline,
        refusal,
        add: (picture: Picture, habits: Habits) => setWaiting((now) => [...now, { ...picture, habits, key: newKey() }]),
        retry: () => setRefusal(''),
        drop: () => {
            setWaiting([]);
            setRefusal('');
        },
    };
}

export default function Scan(props: Props) {
    const { lot, can_scan, conditions, languages, games, locations } = props;
    const { store } = usePage().props;
    const [scans, setScans] = useState(props.scans);
    const [habits, setHabits] = useState<Habits>({ game: '', condition: 'nm', foil: false, language: 'en' });
    const [camera, setCamera] = useState(false);
    const [unread, setUnread] = useState('');
    const [outcome, setOutcome] = useState('');
    const saves: Saves = useRef(new Map());
    const lotID = lot?.id ?? 0;

    useEffect(() => setScans(props.scans), [props.scans]);

    const arrived = useCallback(
        (scan: Scanned) =>
            setScans((now) => [scan, ...now.filter(({ id }) => id !== scan.id)].sort((a, b) => b.id - a.id)),
        [],
    );
    const queue = useQueue(store.id, lotID, arrived);
    const latest = scans[0];

    // Someone may scan with a phone and check the pile on a computer...
    const reading = queue.waiting > 0;
    useEffect(() => {
        if (reading) {
            return;
        }

        const refresh = () => {
            if (saves.current.size === 0) {
                router.reload({ only: ['scans'] });
            }
        };
        window.addEventListener('focus', refresh);

        return () => window.removeEventListener('focus', refresh);
    }, [reading]);

    const choose = async (files: FileList | null) => {
        setUnread('');
        const failed: string[] = [];

        for (const file of files ?? []) {
            try {
                queue.add(await pictureFrom(file), habits);
            } catch {
                failed.push(file.name);
            }
        }

        if (failed.length > 0) {
            setUnread(`These files couldn't be read as pictures: ${failed.join(', ')}.`);
        }
    };

    return (
        <>
            <PageHeader
                title={lot ? `Scan cards that came with ${lot.name}` : 'Scan cards'}
                back={
                    lot
                        ? { href: `/admin/singles/lots/${lot.id}`, label: lot.name }
                        : { href: '/admin/singles', label: 'Singles' }
                }
            >
                {scans.length > 0 && (
                    <Confirm
                        label="Throw the pile away"
                        question="Remove everything you scanned without adding it?"
                        href={`${path}?lot=${lotID}`}
                    />
                )}
            </PageHeader>
            {!can_scan ? (
                <Notice tone="info">
                    Switch on a card scanner under <Link href="/admin/modules?industry=games">Modules</Link> to add
                    cards with your camera instead of typing their names.
                </Notice>
            ) : (
                <Card>
                    <CardContent className="grid gap-6 lg:grid-cols-2">
                        <div className="grid content-start gap-4">
                            <p className="text-sm text-muted-foreground">
                                Say what you're about to scan. You can still change it for each card.
                            </p>
                            <div className="flex flex-wrap gap-4">
                                <SelectField
                                    label="Game"
                                    value={habits.game}
                                    options={[
                                        ['', 'Any game'],
                                        ...games.map(({ id, name }): [string, string] => [id, name]),
                                    ]}
                                    onChange={(game) => setHabits({ ...habits, game })}
                                />
                                <SelectField
                                    label="Condition"
                                    value={habits.condition}
                                    options={conditions.map(({ code, name }): [string, string] => [code, name])}
                                    onChange={(condition) => setHabits({ ...habits, condition })}
                                />
                                <SelectField
                                    label="Language"
                                    help="If the scanner can't tell."
                                    value={habits.language}
                                    options={languages.map(({ code, name }): [string, string] => [code, name])}
                                    onChange={(language) => setHabits({ ...habits, language })}
                                />
                            </div>
                            <CheckField
                                label="These are foils"
                                help="A photo doesn't show that well enough, so scan your foils separately."
                                checked={habits.foil}
                                onChange={(foil) => setHabits({ ...habits, foil })}
                            />
                            <div className="flex flex-wrap items-center gap-2">
                                <Button
                                    type="button"
                                    variant={camera ? 'outline' : 'default'}
                                    onClick={() => setCamera(!camera)}
                                >
                                    {camera ? 'Stop the camera' : 'Start the camera'}
                                </Button>
                                <label className="w-fit cursor-pointer rounded-md border px-3 py-1.5 text-sm font-medium shadow-xs focus-within:ring-[3px] focus-within:ring-ring/50 hover:bg-accent">
                                    Choose photos
                                    <input
                                        type="file"
                                        multiple
                                        accept="image/jpeg,image/png,image/webp"
                                        className="sr-only"
                                        onChange={(event) => {
                                            const files = event.target.files;
                                            void choose(files).finally(() => (event.target.value = ''));
                                        }}
                                    />
                                </label>
                            </div>
                            <p className="text-sm text-muted-foreground">
                                Do you have a sheet-fed scanner? Let it save a picture of each card, then choose them
                                all here.
                            </p>
                            {unread && <Notice tone="danger">{unread}</Notice>}
                            {queue.refusal ? (
                                <Notice tone="danger">
                                    {queue.refusal}{' '}
                                    <button type="button" className="underline" onClick={queue.retry}>
                                        Try again
                                    </button>{' '}
                                    or{' '}
                                    <button type="button" className="underline" onClick={queue.drop}>
                                        forget {queue.waiting === 1 ? 'this photo' : `these ${queue.waiting} photos`}
                                    </button>
                                </Notice>
                            ) : (
                                queue.offline && (
                                    <Notice>
                                        The connection is gone, and{' '}
                                        {queue.waiting === 1 ? '1 photo is' : `${queue.waiting} photos are`} waiting. Go
                                        on scanning, and Slate reads them when it's back. Keep this page open until
                                        then.
                                    </Notice>
                                )
                            )}
                            <p role="status" className="min-h-10 text-sm">
                                {queue.waiting > 0 && !queue.refusal && !queue.offline && (
                                    <span className="block text-muted-foreground">
                                        {queue.waiting === 1 ? 'Reading 1 photo' : `Reading ${queue.waiting} photos`}
                                    </span>
                                )}
                                {latest && camera && (
                                    <span className="block font-medium">
                                        {latest.card
                                            ? `${latest.card.name}, ${printing(latest.card)}`
                                            : 'The last card needs a look'}
                                    </span>
                                )}
                            </p>
                        </div>
                        {camera && <CardCamera onPhoto={(picture) => queue.add(picture, habits)} />}
                    </CardContent>
                </Card>
            )}
            {outcome && (
                <Notice tone="info">
                    {outcome} {scans.length > 0 && "What's left on your pile still needs a look."}
                </Notice>
            )}
            {scans.length === 0 ? (
                can_scan && (
                    <Empty icon={ScanLine} title="Your pile is empty">
                        Cards that you scan show up here first. Check them, then add them all at once.
                    </Empty>
                )
            ) : (
                <>
                    <Finish
                        scans={scans}
                        lot={lot}
                        locations={locations}
                        store={store.id}
                        busy={reading && !queue.refusal}
                        saves={saves}
                        onDone={setOutcome}
                    />
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Your pile</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent>
                            <ul className="divide-y">
                                {scans.map((scan) => (
                                    <Row
                                        key={scan.id}
                                        {...props}
                                        scan={scan}
                                        store={store.id}
                                        saves={saves}
                                        onChange={arrived}
                                        onRemove={() => setScans((now) => now.filter(({ id }) => id !== scan.id))}
                                    />
                                ))}
                            </ul>
                        </CardContent>
                    </Card>
                </>
            )}
        </>
    );
}

const suggestionOf = (scan: Scanned) =>
    scan.suggestions.find((s) => !scan.grader && s.condition === scan.condition && s.finish === scan.finish);

interface FinishProps {
    scans: Scanned[];
    lot: Lot | null;
    locations: Location[];
    store: number;
    busy: boolean;
    saves: Saves;
    onDone: (outcome: string) => void;
}

/** What the pile comes to, and where it goes. */
function Finish({ scans, lot, locations, store, busy, saves, onDone }: FinishProps) {
    const { money } = useMoney();
    const { desks } = usePage().props;
    const can = useCan();
    const [location, setLocation] = useState(locations[0]?.id ?? 0);
    const [progress, setProgress] = useState<number | null>(null);
    const [problem, setProblem] = useState('');
    const cards = scans.reduce((sum, { quantity }) => sum + quantity, 0);
    const unknown = scans.filter(({ card }) => !card).length;
    const total = (amount: (scan: Scanned) => number | undefined) =>
        scans.reduce((sum, scan) => sum + (amount(scan) ?? 0) * scan.quantity, 0);
    const market = total((scan) => suggestionOf(scan)?.market);

    const add = async () => {
        setProblem('');
        onDone('');
        setProgress(0);
        let done = 0;

        try {
            await saveAll(saves);

            for (let again = true, left = 1; left > 0; again = false) {
                const added = await call<{ cards: number; left: number }>(store, 'POST', `${path}/intake`, {
                    lot: lot?.id ?? 0,
                    location_id: location,
                    again,
                });
                done += added.cards;
                left = added.left;
                setProgress(done);
            }
        } catch (error) {
            setProblem(
                error instanceof Refused
                    ? error.message
                    : 'The connection is gone. What was added so far has left your pile. Try again for the rest.',
            );
        }

        onDone(done === 0 ? 'Nothing was added.' : done === 1 ? 'Added 1 card.' : `Added ${done} cards.`);
        setProgress(null);
        router.reload({ only: ['scans'] });
    };

    return (
        <Card>
            <CardContent className="flex flex-wrap items-end justify-between gap-4">
                <dl className="flex flex-wrap gap-x-8 gap-y-2 text-sm tabular-nums">
                    <Figure name="Cards" value={String(cards)} />
                    {unknown > 0 && <Figure name="Not recognized" value={String(unknown)} />}
                    {market > 0 && (
                        <>
                            <Figure name="Market" value={money(market)} />
                            <Figure name="You pay in cash" value={money(total((s) => suggestionOf(s)?.offer.cash))} />
                            <Figure name="Or in credit" value={money(total((s) => suggestionOf(s)?.offer.credit))} />
                        </>
                    )}
                </dl>
                <div className="flex flex-wrap items-end gap-2">
                    {locations.length > 1 && (
                        <SelectField
                            label="Where they are"
                            value={String(location)}
                            options={locations.map(({ id, name }): [string, string] => [String(id), name])}
                            onChange={(id) => setLocation(Number(id))}
                        />
                    )}
                    {!lot && desks?.includes('trade_ins') && can('tradeins.take') && (
                        <EditDialog
                            title="Make a trade-in offer"
                            trigger={
                                <Button
                                    variant="outline"
                                    disabled={busy || progress !== null || unknown === scans.length}
                                >
                                    Make a trade-in offer
                                </Button>
                            }
                        >
                            {() => <OfferForm location={location} saves={saves} />}
                        </EditDialog>
                    )}
                    <Button disabled={busy || progress !== null || unknown === scans.length} onClick={() => void add()}>
                        {progress === null
                            ? lot
                                ? 'Add to the lot'
                                : 'Add to stock'
                            : `Added ${progress} of ${cards}`}
                    </Button>
                </div>
                {problem && (
                    <div className="w-full">
                        <Notice tone="danger">{problem}</Notice>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

function Figure({ name, value }: { name: string; value: string }) {
    return (
        <div>
            <dt className="text-muted-foreground">{name}</dt>
            <dd className="text-lg font-semibold">{value}</dd>
        </div>
    );
}

function OfferForm({ location, saves }: { location: number; saves: Saves }) {
    const [person, setPerson] = useState<Person | null>(null);
    const form = useForm({ customer_id: 0, location_id: location });
    const [unsaved, setUnsaved] = useState('');
    const problem = [unsaved, ...Object.values(form.errors)].filter(Boolean).join(' ');

    return (
        <div className="grid gap-4 text-sm">
            <p>
                Who brought the cards? Slate fills in what you pay by your rules, and you can change that on the offer.
            </p>
            <CustomerField
                person={person}
                onChoose={(chosen) => {
                    setPerson(chosen);
                    form.setData('customer_id', chosen?.id ?? 0);
                }}
            />
            {problem && (
                <p role="alert" className="text-destructive">
                    {problem}
                </p>
            )}
            <Button
                type="button"
                className="w-fit"
                disabled={!person || form.processing}
                onClick={() =>
                    void saveAll(saves).then(
                        () => form.post(`${path}/offer`),
                        () => setUnsaved("A change on your pile couldn't be saved. Close this and look at it again."),
                    )
                }
            >
                Make the offer
            </Button>
        </div>
    );
}

interface RowProps extends Omit<Props, 'scans'> {
    scan: Scanned;
    store: number;
    saves: Saves;
    onChange: (scan: Scanned) => void;
    onRemove: () => void;
}

function Row({
    scan,
    store,
    saves,
    onChange,
    onRemove,
    conditions,
    graders,
    search_games: games,
    languages,
}: RowProps) {
    const { currency, money } = useMoney();
    const [problem, setProblem] = useState('');
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

    const { card } = scan;
    const suggestion = suggestionOf(scan);
    const have = scan.have.find(
        (h) => !scan.grader && !h.grader && h.condition === scan.condition && h.finish === scan.finish,
    );
    const inStock = scan.have.reduce((sum, { on_hand }) => sum + on_hand, 0);
    const price = have?.price ?? suggestion?.price;
    const name = card?.name ?? 'this card';

    const attempt = (work: Promise<unknown>) =>
        void work.then(
            () => setProblem(''),
            (error: Error) =>
                setProblem(error instanceof Refused ? error.message : "That didn't get through. Try it again."),
        );

    // Typing changes the row at once, and saves when it stops...
    const set = (change: Partial<Scanned>) => {
        const next = { ...scan, ...change, note: card ? '' : scan.note, problem: '' };
        onChange(next);
        clearTimeout(timer.current);

        const save = () => {
            clearTimeout(timer.current);
            saves.current.delete(scan.id);

            return call<Scanned>(store, 'PUT', `${path}/${scan.id}`, {
                condition: next.condition,
                finish: next.finish,
                grader: next.grader,
                grade: next.grade,
                cert_number: next.cert_number,
                quantity: next.quantity,
                price: next.price,
            });
        };
        saves.current.set(scan.id, save);
        timer.current = setTimeout(() => attempt(save()), 400);
    };

    const pick = async ({ source, source_id, language }: CatalogCard) => {
        const chosen = await call<Scanned>(store, 'PUT', `${path}/${scan.id}/card`, { source, source_id, language });
        setProblem('');
        onChange(chosen);
    };

    const remove = () => attempt(call(store, 'DELETE', `${path}/${scan.id}`).then(onRemove));

    return (
        <li className="grid gap-3 py-4 first:pt-0 last:pb-0 sm:grid-cols-[auto_1fr]">
            <div className="flex gap-2">
                <Thumbnail src={scan.photo} label="Your photo" />
                {card?.image_url && <Thumbnail src={card.image_url} label="The card" />}
            </div>
            <div className="grid min-w-0 content-start gap-3">
                <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 text-sm">
                        <p className="font-medium">{card ? card.name : 'Which card is this?'}</p>
                        {card && (
                            <p className="text-muted-foreground">
                                {[
                                    printing(card),
                                    card.rarity,
                                    card.language !== 'en' && languages.find((l) => l.code === card.language)?.name,
                                    inStock > 0 && `${inStock} in stock`,
                                ]
                                    .filter(Boolean)
                                    .join(', ')}
                            </p>
                        )}
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                        <EditDialog
                            title="Find the right card"
                            trigger={
                                <Button
                                    type="button"
                                    variant={card ? 'ghost' : 'outline'}
                                    size="sm"
                                    aria-label={`Choose another card than ${name}`}
                                >
                                    <SearchIcon aria-hidden /> {card ? 'Not this one' : 'Find it'}
                                </Button>
                            }
                        >
                            {(close) => (
                                <FindCard
                                    scan={scan}
                                    games={games}
                                    languages={languages}
                                    onChoose={(chosen) => pick(chosen).then(close)}
                                />
                            )}
                        </EditDialog>
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon-sm"
                            aria-label={`Remove ${name}`}
                            onClick={remove}
                        >
                            <Trash2 aria-hidden />
                        </Button>
                    </div>
                </div>
                {scan.note && <p className="text-sm font-medium text-amber-700 dark:text-amber-400">{scan.note}</p>}
                {(scan.problem || problem) && (
                    <p role="alert" className="text-sm text-destructive">
                        {scan.problem || problem}
                    </p>
                )}
                {card && (
                    <div className="flex flex-wrap items-end gap-3">
                        <SelectField
                            label="Condition"
                            value={scan.grader ? 'graded' : scan.condition}
                            options={[
                                ...conditions.map(({ code, name }): [string, string] => [code, name]),
                                ['graded', 'Graded'],
                            ]}
                            onChange={(condition) =>
                                set(
                                    condition === 'graded'
                                        ? { condition: '', grader: graders[0] ?? '', quantity: 1 }
                                        : { condition, grader: '', grade: '', cert_number: '' },
                                )
                            }
                        />
                        <SelectField
                            label="Finish"
                            value={scan.finish}
                            options={[...new Set([...card.finishes, scan.finish])]}
                            onChange={(finish) => set({ finish })}
                        />
                        {scan.grader ? (
                            <>
                                <SelectField
                                    label="Grader"
                                    value={scan.grader}
                                    options={[...new Set([...graders, scan.grader])]}
                                    onChange={(grader) => set({ grader })}
                                />
                                <TextField
                                    label="Grade"
                                    className="w-20"
                                    value={scan.grade}
                                    onChange={(grade) => set({ grade })}
                                />
                                <TextField
                                    label="Certification number"
                                    className="w-40"
                                    value={scan.cert_number}
                                    onChange={(cert_number) => set({ cert_number })}
                                />
                            </>
                        ) : (
                            <TextField
                                label="How many"
                                type="number"
                                min={1}
                                className="w-20"
                                value={String(scan.quantity || '')}
                                onChange={(quantity) => set({ quantity: Math.max(0, Math.trunc(Number(quantity))) })}
                            />
                        )}
                        <MoneyField
                            label="Price"
                            className="w-28"
                            currency={currency}
                            optional
                            value={scan.price}
                            onChange={(value) => set({ price: value })}
                        />
                        <p className="pb-2 text-sm text-muted-foreground tabular-nums">
                            {scan.price === null &&
                                (price === undefined
                                    ? 'Enter a price.'
                                    : have
                                      ? `Stays ${money(price)}. `
                                      : `Follows the market at ${money(price)}. `)}
                            {suggestion && `What you pay, cash or credit: ${offerText(suggestion.offer, money)}.`}
                        </p>
                    </div>
                )}
            </div>
        </li>
    );
}

function Thumbnail({ src, label }: { src: string; label: string }) {
    return (
        <figure className="grid w-20 content-start gap-1 text-center text-xs text-muted-foreground">
            {src ? (
                <img src={src} alt="" loading="lazy" className="aspect-[5/7] w-full rounded object-contain" />
            ) : (
                <span className="grid aspect-[5/7] place-items-center rounded bg-muted">No image</span>
            )}
            <figcaption>{label}</figcaption>
        </figure>
    );
}

interface FindCardProps {
    scan: Scanned;
    games: Game[];
    languages: { code: string; name: string }[];
    onChoose: (card: CatalogCard) => Promise<void>;
}

function FindCard({ scan, games, languages, onChoose }: FindCardProps) {
    const { store } = usePage().props;
    const [found, setFound] = useState<CatalogCard[] | null>(null);
    const [problem, setProblem] = useState('');
    const [busy, setBusy] = useState(false);
    const cards = found ?? scan.others;

    const attempt = (work: Promise<unknown>) => {
        setBusy(true);
        setProblem('');
        void work
            .catch((error: Error) =>
                setProblem(error instanceof Refused ? error.message : "That didn't get through. Try it again."),
            )
            .finally(() => setBusy(false));
    };

    const search = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        // The dialog is inside the page's own forms for React...
        event.stopPropagation();
        const data = [...new FormData(event.currentTarget)].filter((each): each is [string, string] => each[1] !== '');
        attempt(
            call<{ cards: CatalogCard[]; problem: string }>(
                store.id,
                'GET',
                `${path}/cards?${new URLSearchParams(data)}`,
            ).then((answer) => {
                setFound(answer.cards);
                setProblem(answer.problem);
            }),
        );
    };

    return (
        <div className="grid gap-4">
            {scan.photo && <img src={scan.photo} alt="Your photo" className="max-h-48 justify-self-center rounded" />}
            {games.length > 0 ? (
                <form onSubmit={search} className="flex flex-wrap gap-2">
                    <Select
                        name="game"
                        aria-label="Game"
                        defaultValue={games.find(({ id }) => id === scan.card?.game.id)?.id}
                        options={games.map(({ id, name }): [string, string] => [id, name])}
                    />
                    <Select
                        name="language"
                        aria-label="Language"
                        defaultValue={scan.card?.language ?? 'en'}
                        options={languages.map(({ code, name }): [string, string] => [code, name])}
                    />
                    <Input
                        name="search"
                        type="search"
                        aria-label="Name of the card"
                        placeholder="Name of the card"
                        defaultValue={scan.card?.name}
                        className="w-full"
                    />
                    <Input
                        name="set"
                        aria-label="Set, name or code"
                        placeholder="Set, name or code"
                        className="min-w-0 flex-1"
                    />
                    <Input name="number" aria-label="Number" placeholder="Number" className="w-24" />
                    <Button disabled={busy}>Find</Button>
                </form>
            ) : (
                <Notice tone="info">
                    Switch on a card catalog under <Link href="/admin/modules?industry=games">Modules</Link> to find
                    cards by name.
                </Notice>
            )}
            {problem && <Notice tone="danger">{problem}</Notice>}
            {found?.length === 0 && !problem && (
                <p className="text-sm">No cards found. Check the spelling, or leave out the set or number.</p>
            )}
            {cards.length > 0 && (
                <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3" aria-label="Cards found">
                    {cards.map((card) => (
                        <li key={card.source + card.source_id}>
                            <button
                                type="button"
                                disabled={busy}
                                onClick={() => attempt(onChoose(card))}
                                className="grid h-full w-full content-start gap-1 rounded-lg border p-2 text-left text-sm outline-none hover:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-60"
                            >
                                {card.image_url && (
                                    <img
                                        src={card.image_url}
                                        alt=""
                                        loading="lazy"
                                        className="aspect-[5/7] w-full object-contain"
                                    />
                                )}
                                <span className="font-medium">{card.name}</span>
                                <span className="text-xs text-muted-foreground">{printing(card)}</span>
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}
