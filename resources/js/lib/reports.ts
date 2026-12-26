import { useEffect, useRef, useState } from 'react';

import { decimalsOf, formatMoney } from '@/lib/money';

export type Kind = 'text' | 'choice' | 'yes_no' | 'number' | 'money' | 'percent' | 'time' | 'list';
export type Chart = 'number' | 'line' | 'bars' | 'table';

export interface Option {
    value: string;
    name: string;
}

export interface Field {
    id: string;
    name: string;
    kind: Kind;
    options?: Option[];
}

export interface Source {
    id: string;
    name: string;
    help: string;
    /** The heading that it is listed under. */
    group: string;
    /** The field that a period is about, or empty. */
    date: string;
    fields: Field[];
    figures: { id: string; name: string; kind: Kind }[];
    by_store: boolean;
}

export interface Filter {
    field: string;
    operator: string;
    values: string[];
}

export interface Period {
    id: string;
    from: string;
    to: string;
}

/** A figure worked out from two others, which are places in the list of figures. */
export interface Made {
    name: string;
    left: number;
    operator: string;
    right: number;
}

export interface Question {
    source: string;
    figures: { id: string; by: string }[];
    made: Made[];
    groups: { field: string; step: string }[];
    columns: string[];
    filters: Filter[];
    period: Period;
    compare: boolean;
    sort: { column: number; descending: boolean } | null;
    rows: number;
}

export interface Report {
    /** 0 for a copy that isn't saved yet. */
    id: number;
    name: string;
    description: string;
    shared: boolean;
    chart: Chart;
    question: Question;
    time_zone: string;
}

export interface Column {
    name: string;
    kind: Kind;
    options?: Option[];
    step?: string;
    group: boolean;
    adds: boolean;
}

export type Value = string | number | boolean | null;

export interface Answer {
    columns: Column[];
    rows: Value[][];
    before: Value[][] | null;
    /** Every step of time, also those without records. */
    buckets: string[] | null;
    cut: boolean;
    currency: string;
    at: string;
    mark: string;
    source: string;
}

export const steps: [string, string][] = [
    ['hour', 'Hour'],
    ['day', 'Day'],
    ['week', 'Week'],
    ['month', 'Month'],
    ['quarter', 'Quarter'],
    ['year', 'Year'],
    ['weekday', 'Day of the week'],
    ['hour_of_day', 'Hour of the day'],
];

/** Whether time goes on from group to group, instead of coming back every day or week. */
export const goesOn = (step?: string) => !!step && step !== 'weekday' && step !== 'hour_of_day';

/** Says why a chart can't show a question, or nothing when it can. */
export function unsuited(chart: Chart, question: Pick<Question, 'columns' | 'groups'>): string {
    const { columns, groups } = question;

    if (chart === 'table') {
        return '';
    }
    if (columns.length > 0) {
        return 'A list can only be a table.';
    }

    return {
        number: groups.length > 0 ? 'Only works without groups.' : '',
        line: goesOn(groups[0]?.step) ? '' : 'Group by a date first.',
        bars: groups.length === 1 ? '' : 'Group by one thing first.',
    }[chart];
}

/** The question as the server sends it, with an empty list where it has nothing. */
export function complete(question: Partial<Question>): Question {
    return {
        source: question.source ?? '',
        figures: question.figures ?? [],
        made: question.made ?? [],
        groups: question.groups ?? [],
        columns: question.columns ?? [],
        filters: question.filters ?? [],
        period: question.period?.id ? question.period : { id: 'last_30_days', from: '', to: '' },
        compare: question.compare ?? false,
        sort: question.sort ?? null,
        rows: question.rows || 10,
    };
}

export const here = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

const weekdays = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];

function parse(text: string): Date {
    const [year = 0, month = 1, day = 1, hour = 0, minute = 0] = text.split(/\D/).map(Number);

    return new Date(year, month - 1, day, hour, minute);
}

/** Writes a step of time. The short way is for an axis. */
export function formatStep(text: string, step: string, short = false): string {
    if (step === 'weekday') {
        const name = weekdays[Number(text) - 1] ?? text;

        return short ? name.slice(0, 3) : name;
    }
    if (step === 'hour_of_day') {
        return new Date(2026, 0, 1, Number(text)).toLocaleTimeString(undefined, { hour: 'numeric' });
    }

    const time = parse(text);
    const day = () =>
        time.toLocaleDateString(undefined, { month: 'short', day: 'numeric', ...(!short && { year: 'numeric' }) });

    switch (step) {
        case 'hour':
            return short
                ? time.toLocaleTimeString(undefined, { hour: 'numeric' })
                : `${day()}, ${time.toLocaleTimeString(undefined, { hour: 'numeric' })}`;
        case 'week':
            return short ? day() : `Week of ${day()}`;
        case 'month':
            return time.toLocaleDateString(undefined, { month: 'short', year: 'numeric' });
        case 'quarter':
            return `Q${Math.floor(time.getMonth() / 3) + 1} ${time.getFullYear()}`;
        case 'year':
            return String(time.getFullYear());
    }

    return day();
}

export function format(value: Value | undefined, column: Column, currency: string, compact = false): string {
    if (value === null || value === undefined || value === '') {
        return column.group ? 'Not filled in' : '–';
    }
    if (typeof value === 'boolean') {
        return value ? 'Yes' : 'No';
    }
    if (typeof value === 'number') {
        return formatNumber(value, column.kind, currency, compact);
    }
    if (column.step) {
        return formatStep(value, column.step, compact);
    }
    if (column.kind === 'time') {
        return parse(value).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
    }

    return column.options?.find((option) => option.value === value)?.name ?? value;
}

function formatNumber(value: number, kind: Kind, currency: string, compact: boolean): string {
    if (kind === 'money') {
        return compact
            ? new Intl.NumberFormat(undefined, {
                  style: 'currency',
                  currency,
                  notation: 'compact',
                  maximumFractionDigits: 1,
                  minimumFractionDigits: 0,
              }).format(value / 10 ** decimalsOf(currency))
            : formatMoney(value, currency);
    }

    const text = value.toLocaleString(undefined, {
        maximumFractionDigits: compact ? 1 : 2,
        ...(compact && Math.abs(value) >= 10000 && { notation: 'compact' }),
    });

    return kind === 'percent' ? `${text}%` : text;
}

/** A line in a chart, or a group of bars. */
export interface Series {
    name: string;
    column: Column;
    values: (number | null)[];
}

const most = 5;

/** Turns the rows of an answer about time into lines next to each other. */
export function seriesOf({ columns, rows, buckets }: Answer): { names: string[]; series: Series[] } {
    const groups = columns.filter(({ group }) => group).length;
    const names = buckets?.length ? buckets : [...new Set(rows.map(([name]) => String(name)))];
    const number = (value: Value | undefined) => (typeof value === 'number' ? value : null);

    if (groups < 2) {
        const first = columns[groups]!;
        const alike = columns.flatMap((column, i) => (i >= groups && column.kind === first.kind ? [i] : []));

        return {
            names,
            series: alike.slice(0, most).map((i) => ({
                name: columns[i]!.name,
                column: columns[i]!,
                values: rows.map((row) => number(row[i])),
            })),
        };
    }

    const figure = columns[2]!;
    const at = new Map(names.map((name, i) => [name, i]));
    const lines = new Map<string, Series & { total: number }>();

    for (const [name, key, value] of rows) {
        const label = format(key, columns[1]!, '');
        const line = lines.get(label) ?? {
            name: label,
            column: figure,
            values: names.map(() => (figure.adds ? 0 : null)),
            total: 0,
        };
        lines.set(label, line);
        line.values[at.get(String(name)) ?? 0] = number(value);
        line.total += number(value) ?? 0;
    }

    const sorted = [...lines.values()].sort((a, b) => b.total - a.total);
    if (sorted.length <= most) {
        return { names, series: sorted };
    }

    const shown: Series[] = sorted.slice(0, most - 1);
    if (figure.adds) {
        const others = sorted.slice(most - 1);
        shown.push({
            name: `Everything else (${others.length})`,
            column: figure,
            values: names.map((_, i) => others.reduce((sum, { values }) => sum + (values[i] ?? 0), 0)),
        });
    }

    return { names, series: shown };
}

/** Round numbers for an axis that fits all values and always shows zero. */
export function ticksFor(values: number[], unit = 1): number[] {
    const low = Math.min(0, ...values);
    const high = Math.max(0, ...values);
    const span = high - low || 4 * unit;
    const rough = span / 4 / unit;
    const power = 10 ** Math.floor(Math.log10(rough));
    const step = ([1, 2, 5, 10].find((n) => n * power >= rough) ?? 10) * power * unit;
    const ticks = [];

    for (let at = Math.floor(low / step); at * step < high + step * 0.999; at++) {
        ticks.push(at * step);
    }

    return ticks.length > 1 ? ticks : [0, step];
}

type Reply = Answer | { refused: string; field: string };

export interface Asked {
    answer: Answer | null;
    /** Why there is no answer. */
    refused: string;
    loading: boolean;
}

/** How often to look for changes, and to ask again without any, in milliseconds. */
const often = 5000;
const again = 5 * 60 * 1000;

/** Says every few seconds which sources changed, while someone is looking. */
export function useMarks(): Record<string, string> {
    const [marks, setMarks] = useState<Record<string, string>>({});

    useEffect(() => {
        const look = async () => {
            if (document.hidden) {
                return;
            }

            try {
                const reply = await fetch('/admin/reports/marks', { headers: { Accept: 'application/json' } });
                if (reply.ok) {
                    setMarks((await reply.json()) as Record<string, string>);
                }
            } catch {
                // It tries again soon...
            }
        };

        const timer = setInterval(() => void look(), often);
        const back = () => void look();
        document.addEventListener('visibilitychange', back);

        return () => {
            clearInterval(timer);
            document.removeEventListener('visibilitychange', back);
        };
    }, []);

    return marks;
}

/** Keeps the answer of a saved report up to date. */
export function useAnswer(path: string, marks: Record<string, string>): Asked {
    const [asked, setAsked] = useState<Asked>({ answer: null, refused: '', loading: true });
    const busy = useRef(false);
    const asks = useRef(0);
    const askedAt = useRef(0);

    const ask = async () => {
        const mine = ++asks.current;
        busy.current = true;
        askedAt.current = Date.now();

        let reply: Reply | null = null;
        try {
            const response = await fetch(path, { headers: { Accept: 'application/json' } });
            reply = response.ok ? ((await response.json()) as Reply) : null;
        } catch {
            // The last answer stays, and it tries again soon...
        }

        if (mine !== asks.current) {
            return;
        }

        busy.current = false;
        setAsked((before) => {
            if (!reply) {
                return {
                    ...before,
                    loading: false,
                    refused: before.answer ? '' : 'This report didn’t load. Slate keeps trying.',
                };
            }

            return 'refused' in reply
                ? { answer: null, refused: reply.refused, loading: false }
                : { answer: reply, refused: '', loading: false };
        });
    };

    useEffect(() => {
        setAsked((before) => ({ ...before, loading: true }));
        void ask();

        return () => {
            asks.current++;
        };
    }, [path]);

    useEffect(() => {
        const { answer } = asked;
        const changed = answer ? !!marks[answer.source] && marks[answer.source] !== answer.mark : false;

        if (!busy.current && (changed || Date.now() - askedAt.current > (answer ? again : 6 * often))) {
            void ask();
        }
    }, [marks]);

    return asked;
}

/** Asks a question that isn't saved, a moment after its last change. */
export function usePreview(draft: { chart: Chart; question: Question; time_zone: string }): Asked {
    const [asked, setAsked] = useState<Asked>({ answer: null, refused: '', loading: true });
    const body = JSON.stringify(draft);

    useEffect(() => {
        const stop = new AbortController();
        setAsked((before) => ({ ...before, loading: true }));

        const timer = setTimeout(async () => {
            const token = /(?:^|; )XSRF-TOKEN=([^;]*)/.exec(document.cookie)?.[1] ?? '';

            try {
                const response = await fetch('/admin/reports/previews', {
                    method: 'POST',
                    headers: {
                        Accept: 'application/json',
                        'Content-Type': 'application/json',
                        'X-XSRF-TOKEN': decodeURIComponent(token),
                    },
                    body,
                    signal: stop.signal,
                });
                if (!response.ok) {
                    throw new Error(`Slate answered with ${response.status}`);
                }

                const reply = (await response.json()) as Reply;
                setAsked(
                    'refused' in reply
                        ? { answer: null, refused: reply.refused, loading: false }
                        : { answer: reply, refused: '', loading: false },
                );
            } catch {
                if (!stop.signal.aborted) {
                    setAsked({
                        answer: null,
                        refused: 'The preview didn’t load. Check your connection, then change something to try again.',
                        loading: false,
                    });
                }
            }
        }, 400);

        return () => {
            clearTimeout(timer);
            stop.abort();
        };
    }, [body]);

    return asked;
}

/** The address of an answer or a file, for what someone chose above it. */
export function answerPath(
    id: number,
    file: 'answer' | 'rows.csv',
    chosen: { period?: Period | null; store?: string },
) {
    const query = new URLSearchParams();

    if (chosen.period?.id) {
        query.set('period', chosen.period.id);
        if (chosen.period.id === 'custom') {
            query.set('from', chosen.period.from);
            query.set('to', chosen.period.to);
        }
    }
    if (chosen.store) {
        query.set('store_id', chosen.store);
    }

    const text = query.toString();

    return `/admin/reports/${id}/${file}${text && `?${text}`}`;
}
