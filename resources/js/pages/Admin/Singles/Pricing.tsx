import { useForm } from '@inertiajs/react';
import { ArrowDown, ArrowUp, Trash2 } from 'lucide-react';
import type { FormEvent } from 'react';

import { PageHeader } from '@/components/admin';
import { MoneyField, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useMoney } from '@/lib/money';
import type { Condition, Game, OfferRule, Pricing as Rules } from '@/lib/singles';

interface Props {
    rules: Rules;
    games: Game[];
    rarities: string[];
    conditions: Condition[];
}

type Row = OfferRule & { key: number };

let nextKey = 0;
const keyed = (rule: OfferRule): Row => ({ ...rule, key: nextKey++ });

export default function Pricing({ rules, games, rarities, conditions }: Props) {
    const { currency } = useMoney();
    const form = useForm<Omit<Rules, 'offer_rules'> & { offer_rules: Row[] }>({
        ...rules,
        offer_rules: rules.offer_rules.map(keyed),
    });
    const errors = form.errors as Record<string, string | undefined>;
    const rows = form.data.offer_rules;
    const setRows = (changed: Row[]) => form.setData('offer_rules', changed);

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/singles/pricing', { preserveScroll: true });
    };

    const percent = (field: Exclude<keyof Rules, 'rounding' | 'offer_rules'>, label: string, help?: string) => (
        <TextField
            label={label}
            help={help}
            type="number"
            min={0}
            required
            value={String(form.data[field])}
            error={errors[field]}
            onChange={(value) => form.setData(field, Number(value))}
        />
    );

    const add = () =>
        setRows([
            ...rows,
            keyed({
                game: '',
                rarity: '',
                condition: '',
                from: null,
                below: null,
                in_stock: 0,
                cash_percent: form.data.cash_percent,
                credit_percent: form.data.credit_percent,
            }),
        ]);
    const move = (from: number, to: number) => {
        const changed = [...rows];
        changed.splice(to, 0, ...changed.splice(from, 1));
        setRows(changed);
    };

    return (
        <>
            <PageHeader title="Prices and offers" back={{ href: '/admin/singles', label: 'Singles' }} />
            <form onSubmit={submit} className="grid gap-6">
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>What you ask</h2>
                        </CardTitle>
                        <p className="text-sm text-muted-foreground">For cards that follow the market.</p>
                    </CardHeader>
                    <CardContent className="grid gap-4 sm:grid-cols-2">
                        {percent('percent', 'Percent of the market price')}
                        <SelectField
                            label="Round up to"
                            value={form.data.rounding}
                            error={errors.rounding}
                            options={[
                                ['exact', "Don't round"],
                                ['quarters', 'The next quarter, such as 1.25'],
                                ['halves', 'The next half, such as 1.50'],
                                ['whole', 'A whole amount, such as 2.00'],
                                ['nines', 'Ending in .99'],
                            ]}
                            onChange={(rounding) => form.setData('rounding', rounding)}
                        />
                        <MoneyField
                            label="Lowest price"
                            currency={currency}
                            value={form.data.minimum_price}
                            error={errors.minimum_price}
                            onChange={(amount) => form.setData('minimum_price', amount)}
                        />
                        {percent(
                            'hold_percent',
                            'Ask me when a price moves more than this percent',
                            'Slate always follows changes of less than 1.00.',
                        )}
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Worn cards</h2>
                        </CardTitle>
                        <p className="text-sm text-muted-foreground">
                            When a condition has no market price of its own, Slate takes this percentage of Near Mint.
                        </p>
                    </CardHeader>
                    <CardContent className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        {percent('lightly_played_percent', 'Lightly Played')}
                        {percent('moderately_played_percent', 'Moderately Played')}
                        {percent('heavily_played_percent', 'Heavily Played')}
                        {percent('damaged_percent', 'Damaged')}
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>What you pay</h2>
                        </CardTitle>
                        <p className="text-sm text-muted-foreground">
                            Percentages of the market price when someone sells you a card. Slate uses the first rule
                            that a card meets. These are suggestions, and staff can offer another amount.
                        </p>
                    </CardHeader>
                    <CardContent className="grid gap-4">
                        <datalist id="rarities">
                            {rarities.map((rarity) => (
                                <option key={rarity} value={rarity} />
                            ))}
                        </datalist>
                        <ol className="grid gap-4">
                            {rows.map((row, index) => (
                                <li key={row.key}>
                                    <RuleFields
                                        row={row}
                                        name={`Rule ${index + 1}`}
                                        error={errors[`offer_rules.${index}`]}
                                        games={games}
                                        conditions={conditions}
                                        onChange={(changed) => setRows(rows.map((r) => (r === row ? changed : r)))}
                                        onUp={index > 0 ? () => move(index, index - 1) : undefined}
                                        onDown={index < rows.length - 1 ? () => move(index, index + 1) : undefined}
                                        onRemove={() => setRows(rows.filter((r) => r !== row))}
                                    />
                                </li>
                            ))}
                        </ol>
                        <Button type="button" variant="outline" className="w-fit" onClick={add}>
                            Add a rule
                        </Button>
                        <div className="grid gap-4 border-t pt-4 sm:grid-cols-2">
                            {percent(
                                'cash_percent',
                                `${rows.length ? 'All other cards' : 'All cards'}, percent in cash`,
                            )}
                            {percent(
                                'credit_percent',
                                `${rows.length ? 'All other cards' : 'All cards'}, percent in store credit`,
                            )}
                        </div>
                    </CardContent>
                </Card>
                <Button disabled={form.processing} className="w-fit">
                    Save
                </Button>
            </form>
        </>
    );
}

interface RuleProps {
    row: Row;
    name: string;
    error?: string;
    games: Game[];
    conditions: Condition[];
    onChange: (row: Row) => void;
    onUp?: () => void;
    onDown?: () => void;
    onRemove: () => void;
}

function RuleFields({ row, name, error, games, conditions, onChange, onUp, onDown, onRemove }: RuleProps) {
    const { currency } = useMoney();
    const set = (change: Partial<OfferRule>) => onChange({ ...row, ...change });

    return (
        <fieldset className="grid gap-4 rounded-lg border p-4">
            <legend className="sr-only">{name}</legend>
            <div className="flex items-center justify-between">
                <p className="text-sm font-medium" aria-hidden>
                    {name}
                </p>
                <div className="flex gap-1">
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        disabled={!onUp}
                        aria-label={`Move ${name} up`}
                        onClick={onUp}
                    >
                        <ArrowUp />
                    </Button>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        disabled={!onDown}
                        aria-label={`Move ${name} down`}
                        onClick={onDown}
                    >
                        <ArrowDown />
                    </Button>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        aria-label={`Remove ${name}`}
                        onClick={onRemove}
                    >
                        <Trash2 />
                    </Button>
                </div>
            </div>
            {error && (
                <p role="alert" className="text-sm text-destructive">
                    {error}
                </p>
            )}
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <SelectField
                    label="Game"
                    value={row.game}
                    options={[['', 'Any game'], ...games.map(({ id, name }): [string, string] => [id, name])]}
                    onChange={(game) => set({ game })}
                />
                <TextField
                    label="Rarity"
                    placeholder="Any rarity"
                    list="rarities"
                    value={row.rarity}
                    onChange={(rarity) => set({ rarity })}
                />
                <SelectField
                    label="Condition"
                    value={row.condition}
                    options={[
                        ['', 'Any condition'],
                        ...conditions.map(({ code, name }): [string, string] => [code, name]),
                    ]}
                    onChange={(condition) => set({ condition })}
                />
                <TextField
                    label="You have at least"
                    type="number"
                    min={0}
                    required
                    value={String(row.in_stock)}
                    onChange={(value) => set({ in_stock: Number(value) })}
                />
                <MoneyField
                    label="Market from"
                    currency={currency}
                    optional
                    value={row.from}
                    onChange={(from) => set({ from })}
                />
                <MoneyField
                    label="Market below"
                    currency={currency}
                    optional
                    value={row.below}
                    onChange={(below) => set({ below })}
                />
                <TextField
                    label="Percent in cash"
                    type="number"
                    min={0}
                    max={100}
                    required
                    value={String(row.cash_percent)}
                    onChange={(value) => set({ cash_percent: Number(value) })}
                />
                <TextField
                    label="Percent in credit"
                    type="number"
                    min={0}
                    max={100}
                    required
                    value={String(row.credit_percent)}
                    onChange={(value) => set({ credit_percent: Number(value) })}
                />
            </div>
            {row.cash_percent === 0 && row.credit_percent === 0 && (
                <p className="text-sm text-muted-foreground">You don't buy these cards.</p>
            )}
        </fieldset>
    );
}
