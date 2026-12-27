import { Link, router, useForm, useHttp } from '@inertiajs/react';
import { SearchX, X } from 'lucide-react';
import { type FormEvent, useEffect, useRef, useState } from 'react';

import { Empty, Notice, PageHeader } from '@/components/admin';
import { CopyPhotos } from '@/components/copy-photos';
import { Select, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { parseMoney, toDecimal, useMoney } from '@/lib/money';
import {
    type CardDetails,
    type CatalogCard,
    type Condition,
    type Game,
    type Lot,
    offerText,
    printing,
} from '@/lib/singles';
import { cn } from '@/lib/utils';
import type { Location, Photo } from '@/types';

interface Props {
    /** The games that a catalog has cards of. Empty without a catalog. */
    games: Game[];
    filters: { game: string; search: string; set: string; number: string; language: string };
    results: CatalogCard[];
    problem: string;
    locations: Location[];
    conditions: Condition[];
    languages: { code: string; name: string }[];
    graders: string[];
    /** The open lot that the cards came in with. */
    lot: Lot | null;
}

export default function Create(props: Props) {
    const { games, filters, results, problem, languages } = props;
    const [chosen, setChosen] = useState<CardDetails | null>(null);
    const [byHand, setByHand] = useState(games.length === 0);
    const [location, setLocation] = useState(props.locations[0]?.id ?? 0);
    const [failed, setFailed] = useState('');
    const http = useHttp<Record<string, never>, CardDetails>({});
    const name = useRef<HTMLInputElement>(null);
    const searched = !!(filters.search || (filters.set && filters.number));

    const search = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        setChosen(null);
        const data = Object.fromEntries([...new FormData(event.currentTarget)].filter(([, value]) => value !== ''));
        router.get(
            '/admin/singles/create',
            { ...(data as Record<string, string>), ...(props.lot && { lot: props.lot.id }) },
            { preserveState: true },
        );
    };

    const choose = ({ source, source_id, language }: CatalogCard) => {
        setFailed('');
        void http
            .get(`/admin/singles/card?${new URLSearchParams({ source, source_id, language })}`, {
                onSuccess: (details) => (details.card.name ? setChosen(details) : setFailed(details.problem)),
            })
            .catch(() => setFailed("The card couldn't be opened. Try again."));
    };

    // The next card is usually another one, so the cursor is ready for its name...
    const done = () => {
        setChosen(null);
        name.current?.focus();
        name.current?.select();
    };

    const copies = { ...props, location, setLocation };

    return (
        <>
            <PageHeader
                title={props.lot ? `Add cards that came with ${props.lot.name}` : 'Add cards'}
                back={
                    props.lot
                        ? { href: `/admin/singles/lots/${props.lot.id}`, label: props.lot.name }
                        : { href: '/admin/singles', label: 'Singles' }
                }
            >
                {games.length > 0 && (
                    <Button variant="outline" onClick={() => setByHand(!byHand)}>
                        {byHand ? 'Look a card up' : 'Enter a card by hand'}
                    </Button>
                )}
            </PageHeader>
            {problem && <Notice>{problem}</Notice>}
            {games.length === 0 && !problem && (
                <Notice tone="info">
                    Switch on a card catalog under <Link href="/admin/modules?industry=games">Modules</Link> to look
                    cards up instead of typing them in. Scryfall has Magic, TCGdex has Pokémon, and both are free.
                </Notice>
            )}
            {byHand ? (
                <ByHand {...copies} />
            ) : (
                <>
                    <form onSubmit={search} className="flex flex-wrap gap-2">
                        <Select
                            name="game"
                            aria-label="Game"
                            defaultValue={filters.game}
                            options={games.map(({ id, name }): [string, string] => [id, name])}
                        />
                        <Input
                            ref={name}
                            name="search"
                            type="search"
                            autoFocus
                            aria-label="Name of the card"
                            placeholder="Name of the card"
                            defaultValue={filters.search}
                            className="w-full bg-background sm:w-64"
                        />
                        <Input
                            name="set"
                            aria-label="Set, name or code"
                            placeholder="Set, name or code"
                            defaultValue={filters.set}
                            className="w-40 bg-background"
                        />
                        <Input
                            name="number"
                            aria-label="Number"
                            placeholder="Number"
                            defaultValue={filters.number}
                            className="w-24 bg-background"
                        />
                        <Select
                            name="language"
                            aria-label="Language"
                            defaultValue={filters.language}
                            options={languages.map(({ code, name }): [string, string] => [code, name])}
                        />
                        <Button>Find</Button>
                    </form>
                    {failed && <Notice tone="danger">{failed}</Notice>}
                    {chosen ? (
                        <Chosen key={chosen.card.source_id} details={chosen} {...copies} done={done} />
                    ) : results.length > 0 ? (
                        <ul className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-5" aria-label="Cards found">
                            {results.map((card) => (
                                <li key={card.source + card.source_id}>
                                    <button
                                        type="button"
                                        disabled={http.processing}
                                        onClick={() => choose(card)}
                                        className="grid h-full w-full content-start gap-2 rounded-lg border bg-card p-3 text-left text-sm outline-none hover:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-60"
                                    >
                                        <Picture card={card} className="aspect-[5/7] w-full" />
                                        <span className="font-medium">{card.name}</span>
                                        <span className="text-xs text-muted-foreground">
                                            {[printing(card), card.rarity].filter(Boolean).join(', ')}
                                        </span>
                                    </button>
                                </li>
                            ))}
                        </ul>
                    ) : (
                        searched &&
                        !problem && (
                            <Empty icon={SearchX} title="No cards found">
                                Check the spelling, leave out the set or number, or enter the card by hand.
                            </Empty>
                        )
                    )}
                </>
            )}
        </>
    );
}

function Picture({ card, className }: { card: CatalogCard; className: string }) {
    return card.image_url ? (
        <img src={card.image_url} alt="" loading="lazy" className={cn('object-contain', className)} />
    ) : (
        <span className={cn('grid place-items-center rounded bg-muted text-xs text-muted-foreground', className)}>
            No image
        </span>
    );
}

type CopiesProps = Props & { location: number; setLocation: (id: number) => void };

function Chosen({ details, done, ...props }: CopiesProps & { details: CardDetails; done: () => void }) {
    const { card } = details;

    return (
        <Card>
            <CardHeader>
                <CardTitle className="flex items-start justify-between gap-2">
                    <h2>{card.name}</h2>
                    <Button variant="ghost" size="icon-sm" aria-label="Choose another card" onClick={done}>
                        <X />
                    </Button>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    {[card.game.name, printing(card), card.rarity].filter(Boolean).join(', ')}
                </p>
            </CardHeader>
            <CardContent className="grid gap-6 lg:grid-cols-[200px_1fr]">
                <Picture card={card} className="aspect-[5/7] w-40 lg:w-full" />
                <div className="grid min-w-0 content-start gap-4">
                    {details.problem && <Notice>{details.problem}</Notice>}
                    <CopiesForm
                        {...props}
                        finishes={card.finishes.length > 0 ? card.finishes : ['Normal']}
                        details={details}
                        card={{ source: card.source, source_id: card.source_id, language: card.language }}
                        done={done}
                    />
                </div>
            </CardContent>
        </Card>
    );
}

const blank = { game: '', set_name: '', number: '', name: '', rarity: '' };

function ByHand(props: CopiesProps) {
    const [card, setCard] = useState(blank);
    const [language, setLanguage] = useState('en');
    const [finish, setFinish] = useState('Normal');
    const [round, setRound] = useState(0);
    const field = (key: keyof typeof blank, label: string, required = false) => (
        <TextField
            label={label}
            required={required}
            value={card[key]}
            onChange={(value) => setCard({ ...card, [key]: value })}
        />
    );

    return (
        <Card>
            <CardContent className="grid gap-6">
                <div className="grid gap-4 sm:grid-cols-3">
                    {field('name', 'Name', true)}
                    {field('game', 'Game', true)}
                    {field('set_name', 'Set')}
                    {field('number', 'Number')}
                    {field('rarity', 'Rarity')}
                    <SelectField
                        label="Language"
                        value={language}
                        options={props.languages.map(({ code, name }): [string, string] => [code, name])}
                        onChange={setLanguage}
                    />
                    <TextField label="Finish" help="Such as Normal or Foil." value={finish} onChange={setFinish} />
                </div>
                <CopiesForm
                    key={round}
                    {...props}
                    finishes={[finish || 'Normal']}
                    card={{ language, card }}
                    done={() => {
                        // The next card is often from the same set...
                        setCard({ ...card, name: '', number: '' });
                        setRound(round + 1);
                    }}
                />
            </CardContent>
        </Card>
    );
}

interface Graded {
    grader: string;
    grade: string;
    cert_number: string;
    price: string;
    finish: string;
    photos: Photo[];
}

interface Copies {
    condition: string;
    finish: string;
    grader: string;
    grade: string;
    cert_number: string;
    quantity: number;
    price: number | null;
    follows_market: boolean;
    photos?: Photo[];
}

interface CopiesFormProps extends CopiesProps {
    finishes: string[];
    details?: CardDetails;
    card: object;
    done: () => void;
}

function CopiesForm({
    finishes,
    details,
    card,
    done,
    conditions,
    graders,
    locations,
    location,
    setLocation,
    lot,
}: CopiesFormProps) {
    const { currency, money } = useMoney();
    const [finish, setFinish] = useState(finishes[0] ?? 'Normal');
    // What was typed, by finish and condition...
    const [typed, setTyped] = useState<Record<string, { quantity: string; price: string }>>({});
    const [graded, setGraded] = useState<Graded[]>([]);
    const [problem, setProblem] = useState('');
    // Repeating a request with the same key adds the cards once...
    const [key] = useState(() => `${Date.now()}-${Math.random()}`);
    const form = useForm<{ copies: Copies[] }>({ copies: [] });
    const only = finishes.length === 1 ? finishes[0] : undefined;

    useEffect(() => {
        if (only !== undefined && only !== finish) {
            // Someone typed another finish, and what they counted goes with it...
            setTyped((rows) =>
                Object.fromEntries(Object.entries(rows).map(([id, row]) => [`${only}|${id.split('|')[1]}`, row])),
            );
            setFinish(only);
        }
    }, [only, finish]);

    const at = (condition: string) => typed[`${finish}|${condition}`] ?? { quantity: '', price: '' };
    const type = (condition: string, change: Partial<{ quantity: string; price: string }>) =>
        setTyped({ ...typed, [`${finish}|${condition}`]: { ...at(condition), ...change } });
    const counted = (name: string) =>
        Object.entries(typed)
            .filter(([id]) => id.startsWith(`${name}|`))
            .reduce((sum, [, row]) => sum + Number(row.quantity || 0), 0);

    const submit = (event: FormEvent) => {
        event.preventDefault();

        const copies: Copies[] = [];
        const refuse = (condition: string, message: string) => setProblem(`${condition}: ${message}`);

        for (const [id, row] of Object.entries(typed)) {
            const [rowFinish = 'Normal', condition = ''] = id.split('|');
            const name = conditions.find(({ code }) => code === condition)?.name ?? condition;

            if (row.quantity === '' && row.price === '') {
                continue;
            }

            const price = row.price === '' ? null : parseMoney(row.price, currency);
            const known = details?.have.some((h) => h.condition === condition && h.finish === rowFinish);
            const suggested = details?.suggestions.some((s) => s.condition === condition && s.finish === rowFinish);

            if (row.price !== '' && price === null) {
                return refuse(name, 'enter a price such as 2.50.');
            }
            if (price === null && !known && !suggested) {
                return refuse(name, 'enter a price.');
            }

            copies.push({
                condition,
                finish: rowFinish,
                grader: '',
                grade: '',
                cert_number: '',
                quantity: Number(row.quantity || 0),
                price,
                follows_market: price === null && !!suggested,
            });
        }

        for (const { price: text, ...row } of graded) {
            const price = parseMoney(text, currency);

            if (price === null) {
                return refuse(`${row.grader} ${row.grade}`, 'enter a price such as 250.');
            }

            copies.push({ ...row, condition: '', quantity: 1, price, follows_market: false });
        }

        if (copies.length === 0) {
            return setProblem('Enter how many you have, in at least one condition.');
        }

        setProblem('');
        form.transform(() => ({ ...card, copies, location_id: location, key, lot_id: lot?.id ?? 0 }));
        form.post('/admin/singles', {
            preserveScroll: true,
            preserveState: true,
            onSuccess: done,
            onError: (errors) => setProblem(Object.values(errors).join(' ')),
        });
    };

    return (
        <form onSubmit={submit} className="grid min-w-0 gap-4">
            {finishes.length > 1 && (
                <div role="group" aria-label="Finish" className="flex flex-wrap gap-2">
                    {finishes.map((name) => (
                        <Button
                            key={name}
                            type="button"
                            size="sm"
                            variant={name === finish ? 'default' : 'outline'}
                            aria-pressed={name === finish}
                            onClick={() => setFinish(name)}
                        >
                            {name}
                            {counted(name) > 0 && ` (${counted(name)})`}
                        </Button>
                    ))}
                </div>
            )}
            <Table>
                <TableHeader>
                    <TableRow>
                        <TableHead>Condition</TableHead>
                        <TableHead>Add</TableHead>
                        <TableHead>Price ({currency})</TableHead>
                        {details && <TableHead className="text-right">In stock</TableHead>}
                        {!!details?.suggestions.length && <TableHead className="text-right">Market</TableHead>}
                        {!!details?.suggestions.length && (
                            <TableHead className="text-right">You pay, cash or credit</TableHead>
                        )}
                    </TableRow>
                </TableHeader>
                <TableBody>
                    {conditions.map(({ code, name }) => {
                        const row = at(code);
                        const have = details?.have.find((h) => h.condition === code && h.finish === finish);
                        const suggestion = details?.suggestions.find(
                            (s) => s.condition === code && s.finish === finish,
                        );
                        const price = have?.price ?? suggestion?.price;

                        return (
                            <TableRow key={code}>
                                <TableCell>{name}</TableCell>
                                <TableCell>
                                    <Input
                                        type="number"
                                        min={0}
                                        className="w-20"
                                        aria-label={`How many ${name} ${finish} to add`}
                                        value={row.quantity}
                                        onChange={(event) => type(code, { quantity: event.target.value })}
                                    />
                                </TableCell>
                                <TableCell>
                                    <Input
                                        inputMode="decimal"
                                        className="w-28"
                                        aria-label={`Price of ${name} ${finish}`}
                                        placeholder={price === undefined ? '' : toDecimal(price, currency)}
                                        value={row.price}
                                        onChange={(event) => type(code, { price: event.target.value })}
                                    />
                                </TableCell>
                                {details && (
                                    <TableCell className="text-right tabular-nums">{have?.on_hand ?? 0}</TableCell>
                                )}
                                {!!details?.suggestions.length && (
                                    <TableCell className="text-right tabular-nums">
                                        {suggestion && money(suggestion.market)}
                                    </TableCell>
                                )}
                                {!!details?.suggestions.length && (
                                    <TableCell className="text-right text-muted-foreground tabular-nums">
                                        {suggestion && offerText(suggestion.offer, money)}
                                    </TableCell>
                                )}
                            </TableRow>
                        );
                    })}
                </TableBody>
            </Table>
            {!!details?.suggestions.length && (
                <p className="text-xs text-muted-foreground">
                    Leave a new card's price empty to let it follow the market. A price that you type stays as it is.
                </p>
            )}
            {graded.map((copy, index) => {
                const set = (change: Partial<Graded>) =>
                    setGraded(graded.map((other, i) => (i === index ? { ...other, ...change } : other)));

                return (
                    <fieldset key={index} className="flex flex-wrap items-end gap-2 rounded-lg border p-3">
                        <legend className="sr-only">Graded copy {index + 1}</legend>
                        <SelectField
                            label="Grader"
                            value={copy.grader}
                            options={graders}
                            onChange={(grader) => set({ grader })}
                        />
                        <TextField
                            label="Grade"
                            className="w-20"
                            required
                            value={copy.grade}
                            onChange={(grade) => set({ grade })}
                        />
                        <TextField
                            label="Certification number"
                            className="w-44"
                            required
                            value={copy.cert_number}
                            onChange={(cert_number) => set({ cert_number })}
                        />
                        {finishes.length > 1 && (
                            <SelectField
                                label="Finish"
                                value={copy.finish}
                                options={finishes}
                                onChange={(chosen) => set({ finish: chosen })}
                            />
                        )}
                        <TextField
                            label={`Price (${currency})`}
                            className="w-28"
                            inputMode="decimal"
                            required
                            value={copy.price}
                            onChange={(price) => set({ price })}
                        />
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon-sm"
                            aria-label={`Remove graded copy ${index + 1}`}
                            onClick={() => setGraded(graded.filter((_, i) => i !== index))}
                        >
                            <X />
                        </Button>
                        <CopyPhotos
                            photos={copy.photos}
                            name={`${copy.grader} ${copy.grade}`.trim()}
                            onChange={(change) =>
                                setGraded((now) =>
                                    now.map((other, i) =>
                                        i === index ? { ...other, photos: change(other.photos) } : other,
                                    ),
                                )
                            }
                        />
                    </fieldset>
                );
            })}
            <Button
                type="button"
                variant="outline"
                size="sm"
                className="w-fit"
                onClick={() =>
                    setGraded([
                        ...graded,
                        { grader: graders[0] ?? '', grade: '', cert_number: '', price: '', finish, photos: [] },
                    ])
                }
            >
                Add a graded copy
            </Button>
            {problem && (
                <p role="alert" className="text-sm text-destructive">
                    {problem}
                </p>
            )}
            <div className="flex flex-wrap items-end gap-2">
                {locations.length > 1 && (
                    <SelectField
                        label="Where they are"
                        value={String(location)}
                        options={locations.map(({ id, name }): [string, string] => [String(id), name])}
                        onChange={(id) => setLocation(Number(id))}
                    />
                )}
                <Button disabled={form.processing}>{lot ? 'Add to the lot' : 'Add to stock'}</Button>
            </div>
        </form>
    );
}
