import { ArrowDown, ArrowUp, ChartColumn, ChartLine, Hash, type LucideIcon, Plus, Table2, X } from 'lucide-react';
import { type ReactNode, useEffect, useId, useState } from 'react';

import { CheckField, MoneyField, Select, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import {
    type Chart,
    complete,
    type Field,
    type Filter,
    goesOn,
    type Kind,
    type Made,
    type Option,
    type Period,
    type Question,
    type Source,
    steps,
    unsuited,
} from '@/lib/reports';
import { cn } from '@/lib/utils';

const charts: [Chart, string, LucideIcon][] = [
    ['number', 'Number', Hash],
    ['line', 'Line', ChartLine],
    ['bars', 'Bars', ChartColumn],
    ['table', 'Table', Table2],
];

const adding: [string, string][] = [
    ['sum', 'Total'],
    ['average', 'Average'],
    ['lowest', 'Lowest'],
    ['highest', 'Highest'],
    ['distinct', 'How many different'],
];

const numeric: Kind[] = ['number', 'money', 'percent'];
const isNumeric = (field?: Field) => !!field && numeric.includes(field.kind);

interface Design {
    chart: Chart;
    question: Question;
}

interface BuilderProps extends Design {
    sources: Source[];
    periods: Option[];
    currency: string;
    onChange: (design: Design) => void;
}

/** What a report starts with when someone picks what it is about. */
export function startWith(source: Source): Design {
    return {
        chart: source.date ? 'line' : 'number',
        question: complete({
            source: source.id,
            figures: source.figures[0] ? [{ id: source.figures[0].id, by: '' }] : [],
            groups: source.date ? [{ field: source.date, step: 'day' }] : [],
            period: { id: source.date ? 'last_30_days' : 'all', from: '', to: '' },
        }),
    };
}

export function ReportBuilder({ sources, periods, currency, chart, question, onChange }: BuilderProps) {
    const source = sources.find(({ id }) => id === question.source) ?? sources[0]!;
    const { figures, made, groups, columns, filters } = question;
    const list = columns.length > 0;
    const field = (id: string) => source.fields.find((each) => each.id === id);

    // A chart that can't show the question makes room for one that can...
    const set = (values: Partial<Question>) => {
        const next = { ...question, ...values };
        const reshaped = values.figures || values.made || values.groups || values.columns;
        if (
            reshaped &&
            next.sort &&
            next.sort.column >= next.groups.length + next.figures.length + next.made.length + next.columns.length
        ) {
            next.sort = null;
        }

        const fitting = (next.columns.length > 0 ? ['table'] : [chart, 'line', 'bars', 'number', 'table']) as Chart[];
        onChange({ chart: fitting.find((each) => !unsuited(each, next)) ?? 'table', question: next });
    };

    const first = groups[0];
    const overTime = goesOn(first?.step);
    const figureNames = figures.map(({ id, by }) => {
        const name = (by ? field(id)?.name : source.figures.find((figure) => figure.id === id)?.name) ?? id;

        return by ? `${adding.find(([value]) => value === by)?.[1]}: ${name}` : name;
    });
    const names = list
        ? columns.map((id) => field(id)?.name ?? id)
        : [
              ...groups.map((group) => field(group.field)?.name ?? group.field),
              ...figureNames,
              ...made.map(({ name }) => name),
          ];
    const firstFigure = groups.length;

    return (
        <div className="grid gap-6">
            <Part title="What it’s about">
                <SelectField
                    label="Look at"
                    help={source.help}
                    value={source.id}
                    options={grouped(sources)}
                    onChange={(id) => onChange(startWith(sources.find((each) => each.id === id)!))}
                />
                <SelectField
                    label="Show"
                    value={list ? 'list' : 'figures'}
                    options={[
                        ['figures', 'Figures, such as totals and averages'],
                        ['list', 'A list, with one row for each'],
                    ]}
                    onChange={(kind) =>
                        kind === 'list'
                            ? set({
                                  columns: usualColumns(source),
                                  figures: [],
                                  made: [],
                                  groups: [],
                                  compare: false,
                                  sort: null,
                                  rows: 25,
                              })
                            : onChange(startWith(source))
                    }
                />
            </Part>

            {list ? (
                <Part title="Columns">
                    <ol className="grid gap-1.5">
                        {columns.map((id, i) => {
                            const name = field(id)?.name ?? id;
                            const move = (to: number) => {
                                const next = columns.filter((each) => each !== id);
                                next.splice(to, 0, id);
                                set({ columns: next, sort: null });
                            };

                            return (
                                <li key={id} className="flex items-center gap-1 rounded-md border pl-3 text-sm">
                                    <span className="min-w-0 flex-1 truncate">{name}</span>
                                    <Tool
                                        label={`Move ${name} up`}
                                        icon={ArrowUp}
                                        disabled={i === 0}
                                        onClick={() => move(i - 1)}
                                    />
                                    <Tool
                                        label={`Move ${name} down`}
                                        icon={ArrowDown}
                                        disabled={i === columns.length - 1}
                                        onClick={() => move(i + 1)}
                                    />
                                    <Tool
                                        label={`Remove ${name}`}
                                        icon={X}
                                        disabled={columns.length === 1}
                                        onClick={() =>
                                            set({ columns: columns.filter((each) => each !== id), sort: null })
                                        }
                                    />
                                </li>
                            );
                        })}
                    </ol>
                    {columns.length < 15 && (
                        <Picker
                            label="Add a column"
                            options={source.fields.filter(({ id }) => !columns.includes(id))}
                            onPick={(id) => set({ columns: [...columns, id] })}
                        />
                    )}
                </Part>
            ) : (
                <>
                    <Part title="Figures">
                        {figures.map((figure, i) => {
                            const about = figure.by ? field(figure.id) : undefined;
                            const change = (next: { id: string; by: string }) =>
                                set({ figures: figures.map((each, j) => (j === i ? next : each)) });

                            return (
                                <div key={i} className="flex flex-wrap items-center gap-1.5">
                                    <Select
                                        aria-label={`Figure ${i + 1}`}
                                        className="min-w-0 flex-1"
                                        value={(figure.by ? 'field:' : 'figure:') + figure.id}
                                        options={[
                                            {
                                                label: 'Ready to use',
                                                options: source.figures.map(({ id, name }) => [`figure:${id}`, name]),
                                            },
                                            {
                                                label: 'Work out from',
                                                options: source.fields
                                                    .filter(({ kind }) => kind !== 'list')
                                                    .map(({ id, name }) => [`field:${id}`, name]),
                                            },
                                        ]}
                                        onChange={({ target }) => {
                                            const [kind, id = ''] = target.value.split(':');
                                            change({
                                                id,
                                                by: kind === 'figure' ? '' : isNumeric(field(id)) ? 'sum' : 'distinct',
                                            });
                                        }}
                                    />
                                    {figures.length > 1 && (
                                        <Tool
                                            label={`Remove figure ${i + 1}`}
                                            icon={X}
                                            onClick={() =>
                                                set({
                                                    figures: figures.filter((_, j) => j !== i),
                                                    made: made
                                                        .filter(({ left, right }) => left !== i && right !== i)
                                                        .map((each) => ({
                                                            ...each,
                                                            left: each.left - Number(each.left > i),
                                                            right: each.right - Number(each.right > i),
                                                        })),
                                                })
                                            }
                                        />
                                    )}
                                    {figure.by && (
                                        <Select
                                            aria-label={`How to work out figure ${i + 1}`}
                                            className="w-full"
                                            value={figure.by}
                                            options={isNumeric(about) ? adding : adding.slice(-1)}
                                            onChange={({ target }) => change({ ...figure, by: target.value })}
                                        />
                                    )}
                                </div>
                            );
                        })}
                        {figures.length < 6 && (
                            <Add
                                onClick={() => {
                                    const unused = source.figures.find(
                                        ({ id }) => !figures.some((figure) => !figure.by && figure.id === id),
                                    );
                                    set({ figures: [...figures, { id: (unused ?? source.figures[0]!).id, by: '' }] });
                                }}
                            >
                                Add a figure
                            </Add>
                        )}
                        {made.map((each, i) => (
                            <MadeRow
                                key={i}
                                made={each}
                                names={figureNames}
                                onChange={(next) => set({ made: made.map((other, j) => (j === i ? next : other)) })}
                                onRemove={() => set({ made: made.filter((_, j) => j !== i) })}
                            />
                        ))}
                        {figures.length > 1 && made.length < 3 && (
                            <Add onClick={() => set({ made: [...made, named(figureNames, 0, 'each', 1)] })}>
                                Work one out from two others
                            </Add>
                        )}
                    </Part>

                    <Part title="Split it up by">
                        {groups.map((group, i) => {
                            const change = (next: Question['groups'][number]) =>
                                set({ groups: groups.map((each, j) => (j === i ? next : each)), sort: null });

                            return (
                                <div key={i} className="flex flex-wrap items-center gap-1.5">
                                    <Select
                                        aria-label={i ? 'Then split by' : 'Split by'}
                                        className="min-w-0 flex-1"
                                        value={group.field}
                                        options={groupable(source).map(({ id, name }) => [id, name])}
                                        onChange={({ target }) =>
                                            change({
                                                field: target.value,
                                                step: field(target.value)?.kind === 'time' ? 'day' : '',
                                            })
                                        }
                                    />
                                    <Tool
                                        label={`Stop splitting by ${field(group.field)?.name ?? group.field}`}
                                        icon={X}
                                        onClick={() => set({ groups: groups.filter((_, j) => j !== i), sort: null })}
                                    />
                                    {group.step && (
                                        <Select
                                            aria-label="For each"
                                            className="w-full"
                                            value={group.step}
                                            options={steps}
                                            onChange={({ target }) => change({ ...group, step: target.value })}
                                        />
                                    )}
                                </div>
                            );
                        })}
                        {groups.length < 2 && (
                            <Picker
                                label={groups.length ? 'And also by' : 'Choose something'}
                                options={groupable(source).filter(({ id }) => id !== first?.field)}
                                onPick={(id) =>
                                    set({
                                        groups: [
                                            ...groups,
                                            { field: id, step: field(id)?.kind === 'time' ? 'day' : '' },
                                        ],
                                        sort: null,
                                    })
                                }
                            />
                        )}
                    </Part>
                </>
            )}

            <Part title="Only include">
                {filters.map((filter, i) => (
                    <FilterRow
                        key={i}
                        source={source}
                        filter={filter}
                        currency={currency}
                        onChange={(next) => set({ filters: filters.map((each, j) => (j === i ? next : each)) })}
                        onRemove={() => set({ filters: filters.filter((_, j) => j !== i) })}
                    />
                ))}
                {filters.length < 10 && (
                    <Picker
                        label={filters.length ? 'And also check' : 'Everything. Add a filter'}
                        options={source.fields}
                        onPick={(id) => set({ filters: [...filters, freshFilter(field(id)!)] })}
                    />
                )}
            </Part>

            {source.date && (
                <Part title="When">
                    <PeriodPicker
                        periods={periods}
                        value={question.period}
                        onChange={(period) => set({ period, compare: question.compare && period.id !== 'all' })}
                    />
                    <p className="text-xs text-muted-foreground">Goes by the date in “{field(source.date)?.name}”.</p>
                    {!list &&
                        chart !== 'table' &&
                        (groups.length === 0 || (overTime && groups.length === 1)) &&
                        question.period.id !== 'all' && (
                            <CheckField
                                label="Compare with the period before"
                                checked={question.compare}
                                onChange={(compare) => set({ compare })}
                            />
                        )}
                </Part>
            )}

            <Part title="How to show it">
                <div role="group" aria-label="Chart" className="grid grid-cols-4 gap-1.5">
                    {charts.map(([id, name, Icon]) => {
                        const reason = unsuited(id, question);

                        return (
                            <button
                                key={id}
                                type="button"
                                disabled={!!reason}
                                title={reason || undefined}
                                aria-pressed={chart === id}
                                onClick={() => onChange({ chart: id, question })}
                                className={cn(
                                    'grid justify-items-center gap-1 rounded-md border px-1 py-2 text-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-40',
                                    chart === id
                                        ? 'border-primary bg-accent font-medium'
                                        : 'enabled:hover:bg-accent/50',
                                )}
                            >
                                <Icon className="size-4" aria-hidden />
                                {name}
                            </button>
                        );
                    })}
                </div>
                {(list || (groups.length > 0 && !overTime)) && (
                    <div className="grid gap-3">
                        <SelectField
                            label="Sort by"
                            value={question.sort ? `${question.sort.column}:${question.sort.descending}` : ''}
                            options={[
                                [
                                    '',
                                    list
                                        ? columns.includes(source.date)
                                            ? 'Newest first'
                                            : (names[0] ?? '')
                                        : first?.step
                                          ? 'Time'
                                          : `Most ${(names[firstFigure] ?? '').toLowerCase()}`,
                                ],
                                ...names.flatMap((name, i): [string, string][] => [
                                    [`${i}:true`, `${name}, high to low`],
                                    [`${i}:false`, `${name}, low to high`],
                                ]),
                            ]}
                            onChange={(value) => {
                                const [column, descending] = value.split(':');
                                set({
                                    sort: value ? { column: Number(column), descending: descending === 'true' } : null,
                                });
                            }}
                        />
                        <SelectField
                            label="Show up to"
                            value={String(question.rows)}
                            options={[...new Set([5, 10, 25, 50, 100, 250, 1000, question.rows])]
                                .sort((a, b) => a - b)
                                .map((rows): [string, string] => [String(rows), `${rows.toLocaleString()} rows`])}
                            onChange={(rows) => set({ rows: Number(rows) })}
                        />
                    </div>
                )}
            </Part>
        </div>
    );
}

/** The date and the first few other details, because that is what people look for. */
const usualColumns = ({ date, fields }: Source) => [
    ...(date ? [date] : []),
    ...fields
        .filter(({ kind }) => kind !== 'time')
        .slice(0, 4)
        .map(({ id }) => id),
];

const groupable = (source: Source) =>
    source.fields.filter(({ kind }) => ['text', 'choice', 'yes_no', 'time'].includes(kind));

function Part({ title, children }: { title: string; children: ReactNode }) {
    return (
        <fieldset className="grid gap-3">
            <legend className="mb-3 text-sm font-semibold">{title}</legend>
            {children}
        </fieldset>
    );
}

function Tool({
    label,
    icon: Icon,
    ...button
}: {
    label: string;
    icon: LucideIcon;
    disabled?: boolean;
    onClick: () => void;
}) {
    return (
        <Button type="button" variant="ghost" size="icon" aria-label={label} title={label} {...button}>
            <Icon className="size-4" aria-hidden />
        </Button>
    );
}

function Add({ onClick, children }: { onClick: () => void; children: ReactNode }) {
    return (
        <Button type="button" variant="outline" size="sm" className="w-fit" onClick={onClick}>
            <Plus className="size-4" aria-hidden />
            {children}
        </Button>
    );
}

/** A menu that adds what someone picks, and goes back to its label. */
export function Picker({
    label,
    options,
    onPick,
}: {
    label: string;
    options: { id: string; name: string }[];
    onPick: (id: string) => void;
}) {
    return options.length === 0 ? null : (
        <Select
            aria-label={label}
            className="w-full text-muted-foreground"
            value=""
            options={[['', label], ...options.map(({ id, name }): [string, string] => [id, name])]}
            onChange={({ target }) => target.value && onPick(target.value)}
        />
    );
}

export function PeriodPicker({
    periods,
    value,
    usual,
    onChange,
}: {
    periods: Option[];
    value: Period;
    /** What it says when every report keeps its own period. */
    usual?: string;
    onChange: (period: Period) => void;
}) {
    return (
        <div className="flex flex-wrap items-center gap-2">
            <Select
                aria-label="Period"
                className={cn(!usual && 'w-full')}
                value={value.id}
                options={[
                    ...(usual ? [['', usual] as [string, string]] : []),
                    ...periods.map(({ value, name }): [string, string] => [value, name]),
                    ['custom', 'Choose dates'],
                ]}
                onChange={({ target }) => {
                    const today = new Date().toLocaleDateString('en-CA');
                    onChange(
                        target.value === 'custom'
                            ? { id: 'custom', from: value.from || `${today.slice(0, 8)}01`, to: value.to || today }
                            : { id: target.value, from: '', to: '' },
                    );
                }}
            />
            {value.id === 'custom' && (
                <span className="flex items-center gap-2 text-sm">
                    <Input
                        type="date"
                        aria-label="First day"
                        value={value.from}
                        max={value.to}
                        onChange={({ target }) => onChange({ ...value, from: target.value })}
                    />
                    to
                    <Input
                        type="date"
                        aria-label="Last day"
                        value={value.to}
                        min={value.from}
                        onChange={({ target }) => onChange({ ...value, to: target.value })}
                    />
                </span>
            )}
        </div>
    );
}

const words: [string, string][] = [
    ['is', 'is'],
    ['is_not', 'isn’t'],
    ['contains', 'contains'],
    ['not_contains', 'doesn’t contain'],
];
const amounts: [string, string][] = [
    ['is', 'is'],
    ['at_least', 'is at least'],
    ['at_most', 'is at most'],
];

const operators: Record<Kind, [string, string][]> = {
    text: words,
    list: words,
    choice: words.slice(0, 2),
    yes_no: [['is', 'is']],
    number: amounts,
    money: amounts,
    percent: amounts,
    time: [
        ['last_days', 'in the last … days'],
        ['before_days', 'longer ago than … days'],
        ['next_days', 'in the next … days'],
    ],
};

function freshFilter(field: Field): Filter {
    const values = {
        choice: [field.options?.[0]?.value ?? ''],
        yes_no: ['yes'],
        time: ['30'],
        number: ['1'],
        money: [],
    };

    return {
        field: field.id,
        operator: isNumeric(field) ? 'at_least' : operators[field.kind][0]![0],
        values: values[field.kind as keyof typeof values] ?? [],
    };
}

/** The sources under their headings. */
function grouped(sources: Source[]): { label: string; options: [string, string][] }[] {
    const labels = [...new Set(sources.map(({ group }) => group))];

    return labels.map((label) => ({
        label,
        options: sources.filter(({ group }) => group === label).map(({ id, name }): [string, string] => [id, name]),
    }));
}

const workings: [string, string][] = [
    ['each', 'divided by'],
    ['share', 'as a percentage of'],
    ['plus', 'plus'],
    ['minus', 'minus'],
    ['times', 'times'],
];

/** A figure from two others, with a name that says what it is. */
function named(names: string[], left: number, operator: string, right: number): Made {
    const words = workings.find(([value]) => value === operator)?.[1];

    return { name: `${names[left]} ${words} ${names[right]?.toLowerCase()}`.slice(0, 60), left, operator, right };
}

interface MadeRowProps {
    made: Made;
    /** What the other figures are called, in their order. */
    names: string[];
    onChange: (made: Made) => void;
    onRemove: () => void;
}

function MadeRow({ made, names, onChange, onRemove }: MadeRowProps) {
    const { name, left, operator, right } = made;
    const options = names.map((each, i): [string, string] => [String(i), each]);

    // A name that someone typed stays, and a suggested one follows along...
    const change = (values: Partial<Made>) => {
        const next = { ...made, ...values };
        const suggested = name === named(names, left, operator, right).name;
        onChange(suggested ? named(names, next.left, next.operator, next.right) : next);
    };

    return (
        <fieldset className="grid gap-1.5 rounded-md border p-2">
            <legend className="sr-only">Your own figure: {name}</legend>
            <div className="flex items-center gap-1.5">
                <Input
                    aria-label="Name of your own figure"
                    className="min-w-0 flex-1"
                    maxLength={60}
                    value={name}
                    onChange={({ target }) => onChange({ ...made, name: target.value })}
                />
                <Tool label={`Remove ${name || 'your own figure'}`} icon={X} onClick={onRemove} />
            </div>
            <Select
                aria-label="First figure"
                value={String(left)}
                options={options}
                onChange={({ target }) => change({ left: Number(target.value) })}
            />
            <Select
                aria-label="What to do with them"
                value={operator}
                options={workings}
                onChange={({ target }) => change({ operator: target.value })}
            />
            <Select
                aria-label="Second figure"
                value={String(right)}
                options={options}
                onChange={({ target }) => change({ right: Number(target.value) })}
            />
        </fieldset>
    );
}

function FilterRow({
    source,
    filter,
    currency,
    onChange,
    onRemove,
}: {
    source: Source;
    filter: Filter;
    currency: string;
    onChange: (filter: Filter) => void;
    onRemove: () => void;
}) {
    const field = source.fields.find(({ id }) => id === filter.field);
    if (!field) {
        return null;
    }

    const { name, kind } = field;
    const value = filter.values[0] ?? '';
    const single = (text: string) => onChange({ ...filter, values: text === '' ? [] : [text] });
    const filled = filter.operator !== 'empty' && filter.operator !== 'not_empty';

    return (
        <div className="grid gap-2 rounded-md border p-2 pl-3">
            <div className="flex items-center justify-between gap-2">
                <span className="text-sm font-medium">{name}</span>
                <Tool label={`Remove the filter for ${name}`} icon={X} onClick={onRemove} />
            </div>
            <Select
                aria-label={`How to compare ${name}`}
                value={filter.operator}
                options={[...operators[kind], ['empty', 'is empty'], ['not_empty', 'is filled in']]}
                onChange={({ target }) => onChange({ ...filter, operator: target.value })}
            />
            {filled && kind === 'choice' && (
                <div className="grid gap-2 py-1">
                    {field.options?.map((option) => (
                        <CheckField
                            key={option.value}
                            label={option.name}
                            checked={filter.values.includes(option.value)}
                            onChange={(checked) =>
                                onChange({
                                    ...filter,
                                    values: checked
                                        ? [...filter.values, option.value]
                                        : filter.values.filter((each) => each !== option.value),
                                })
                            }
                        />
                    ))}
                </div>
            )}
            {filled && kind === 'yes_no' && (
                <Select
                    aria-label={name}
                    value={value}
                    options={[
                        ['yes', 'Yes'],
                        ['no', 'No'],
                    ]}
                    onChange={({ target }) => single(target.value)}
                />
            )}
            {filled && kind === 'money' && (
                <MoneyField
                    label="Amount"
                    currency={currency}
                    optional
                    value={value === '' ? null : Number(value)}
                    onChange={(amount) => single(amount === null ? '' : String(amount))}
                />
            )}
            {filled && (kind === 'number' || kind === 'percent' || kind === 'time') && (
                <TextField
                    label={kind === 'time' ? 'Days' : kind === 'percent' ? 'Percent' : 'Number'}
                    type="number"
                    step={kind === 'time' ? 1 : 'any'}
                    min={kind === 'time' ? 1 : undefined}
                    value={value}
                    onChange={single}
                />
            )}
            {filled && (kind === 'text' || kind === 'list') && (
                <Words
                    source={source.id}
                    field={field}
                    values={filter.values}
                    onChange={(values) => onChange({ ...filter, values })}
                />
            )}
        </div>
    );
}

/** One or more texts, with what is in the store already to pick from. */
function Words({
    source,
    field,
    values,
    onChange,
}: {
    source: string;
    field: Field;
    values: string[];
    onChange: (values: string[]) => void;
}) {
    const id = useId();
    const [text, setText] = useState('');
    const [found, setFound] = useState<string[]>([]);

    useEffect(() => {
        const stop = new AbortController();
        const timer = setTimeout(async () => {
            try {
                const query = new URLSearchParams({ source, field: field.id, search: text });
                const response = await fetch(`/admin/reports/suggestions?${query}`, {
                    headers: { Accept: 'application/json' },
                    signal: stop.signal,
                });
                setFound(response.ok ? ((await response.json()) as string[]) : []);
            } catch {
                // Typing it in full works too...
            }
        }, 250);

        return () => {
            clearTimeout(timer);
            stop.abort();
        };
    }, [source, field.id, text]);

    const add = (value: string) => {
        const name = value.trim();
        if (name && !values.includes(name)) {
            onChange([...values, name]);
        }
        setText('');
    };

    return (
        <div className="grid gap-2">
            {values.length > 0 && (
                <ul className="flex flex-wrap gap-1.5">
                    {values.map((value, i) => (
                        <li key={value} className="flex max-w-full items-center gap-1 rounded-md bg-muted pl-2 text-sm">
                            <span className="truncate">
                                {i > 0 && <span className="text-muted-foreground">or </span>}
                                {value}
                            </span>
                            <button
                                type="button"
                                aria-label={`Remove ${value}`}
                                className="rounded p-1 outline-none hover:text-destructive focus-visible:ring-[3px] focus-visible:ring-ring/50"
                                onClick={() => onChange(values.filter((each) => each !== value))}
                            >
                                <X className="size-3.5" aria-hidden />
                            </button>
                        </li>
                    ))}
                </ul>
            )}
            <div className="flex gap-1.5">
                <Input
                    className="[&::-webkit-calendar-picker-indicator]:hidden!"
                    aria-label={`${field.name} to look for`}
                    list={id}
                    placeholder={values.length ? 'Or something else' : 'Type or pick one'}
                    value={text}
                    onChange={({ target }) =>
                        found.includes(target.value) ? add(target.value) : setText(target.value)
                    }
                    onBlur={() => add(text)}
                    onKeyDown={(event) => {
                        if (event.key === 'Enter') {
                            event.preventDefault();
                            add(text);
                        }
                    }}
                />
                <datalist id={id}>
                    {found.map((name) => (
                        <option key={name} value={name} />
                    ))}
                </datalist>
            </div>
        </div>
    );
}
