import { router, useForm } from '@inertiajs/react';
import { type FormEvent, useEffect, useRef } from 'react';

import { Empty, Notice } from '@/components/admin';
import { Select } from '@/components/field';
import { SyncHeader } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { type Advice, type ConnectionRow, type Direction, fieldLabels, type Rule } from '@/lib/sync';

interface Props {
    rules: Rule[];
    connections: ConnectionRow[];
    advice: Advice[];
}

/** What a connection can do with a field, seen from that connection. */
function choices({ traits }: ConnectionRow, field: string): [Direction, string][] {
    const reads = traits.reads?.includes(field);
    const writes = traits.writes?.includes(field);

    return [
        ...(reads && writes ? ([['both', 'Both ways']] as [Direction, string][]) : []),
        ...(reads ? ([['in', 'Only from it']] as [Direction, string][]) : []),
        ...(writes ? ([['out', 'Only to it']] as [Direction, string][]) : []),
        ['none', "Don't sync"],
    ];
}

const takesPart = (rule: Rule) => Object.values(rule.directions).some((direction) => direction !== 'none');

export default function Rules({ rules, connections, advice }: Props) {
    const form = useForm({ rules });
    const errors = form.errors as Record<string, string | undefined>;
    const asked = useRef(false);

    const draft = JSON.stringify(form.data.rules);
    const dirty = form.isDirty;

    useEffect(() => {
        if (!dirty && !asked.current) {
            return;
        }

        asked.current = true;
        const later = setTimeout(
            () => router.reload({ only: ['advice'], data: dirty ? { draft } : {}, preserveUrl: true }),
            300,
        );

        return () => clearTimeout(later);
    }, [draft, dirty]);

    if (connections.length === 0) {
        return (
            <>
                <SyncHeader title="Rules" />
                <Empty>Add a connection first.</Empty>
            </>
        );
    }

    // What is listed on a marketplace decides what it gets.
    const adjustable = connections.filter((c) => !c.traits.lists);
    const marketplaces = connections.filter((c) => c.traits.lists);

    const change = (at: number, values: Partial<Rule>) =>
        form.setData(
            'rules',
            form.data.rules.map((rule, i) => (i === at ? { ...rule, ...values } : rule)),
        );

    /** The source has to be read, or nothing would come from it. */
    const lead = (at: number, rule: Rule, source: ConnectionRow | undefined) => {
        const now = source && rule.directions[source.id];
        const [first] = source ? choices(source, rule.field) : [];

        change(at, {
            connection_id: source?.id ?? null,
            directions:
                source && first && (now === 'none' || now === 'out')
                    ? { ...rule.directions, [source.id]: first[0] }
                    : rule.directions,
        });
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/sync/rules', { preserveScroll: true, onSuccess: () => form.setDefaults() });
    };

    const stockOf = (all: Rule[]) => JSON.stringify(all.find((r) => r.field === 'stock'));
    const recounts = stockOf(form.data.rules) !== stockOf(rules);

    return (
        <>
            <SyncHeader title="Rules" />
            <p className="max-w-prose text-sm text-muted-foreground">
                Choose for each system which way a detail travels. When it goes only to a system, a change that someone
                makes there is put back. The source of truth is the one that&apos;s right when two systems differ. Sales
                add up in every system that Slate takes stock from: when two of them each sell one, two come off.
            </p>
            <form onSubmit={submit} className="space-y-4">
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>What</TableHead>
                                    <TableHead>Source of truth</TableHead>
                                    {adjustable.map((c) => (
                                        <TableHead key={c.id}>{c.name}</TableHead>
                                    ))}
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {form.data.rules.map((rule, i) => {
                                    const label = fieldLabels[rule.field] ?? rule.field;
                                    const sources = adjustable.filter((c) => c.traits.reads?.includes(rule.field));
                                    const error = errors[`rules.${i}`];
                                    const notes = advice.filter((a) => a.field === rule.field);

                                    return [
                                        <TableRow key={rule.field} className={notes.length ? 'border-b-0' : undefined}>
                                            <TableCell className="font-medium whitespace-normal">
                                                {label}
                                                {error && (
                                                    <p role="alert" className="text-xs font-normal text-destructive">
                                                        {error}
                                                    </p>
                                                )}
                                            </TableCell>
                                            <TableCell>
                                                {takesPart(rule) && (
                                                    <Select
                                                        aria-label={`Source of truth: ${label}`}
                                                        aria-invalid={!!error}
                                                        value={rule.connection_id ?? ''}
                                                        options={[
                                                            ['', 'Choose one'],
                                                            ...sources.map((c): [string, string] => [
                                                                String(c.id),
                                                                c.name,
                                                            ]),
                                                        ]}
                                                        onChange={(e) =>
                                                            lead(
                                                                i,
                                                                rule,
                                                                sources.find((c) => String(c.id) === e.target.value),
                                                            )
                                                        }
                                                    />
                                                )}
                                            </TableCell>
                                            {adjustable.map((c) => {
                                                const options = choices(c, rule.field);

                                                return (
                                                    <TableCell key={c.id}>
                                                        {options.length === 1 ? (
                                                            <span className="text-muted-foreground">
                                                                Doesn&apos;t have it
                                                            </span>
                                                        ) : (
                                                            <Select
                                                                aria-label={`${label} in ${c.name}`}
                                                                value={rule.directions[c.id] ?? 'none'}
                                                                options={options}
                                                                onChange={(e) =>
                                                                    change(i, {
                                                                        directions: {
                                                                            ...rule.directions,
                                                                            [c.id]: e.target.value as Direction,
                                                                        },
                                                                    })
                                                                }
                                                            />
                                                        )}
                                                    </TableCell>
                                                );
                                            })}
                                        </TableRow>,
                                        notes.length > 0 && (
                                            <TableRow key={`${rule.field}-advice`}>
                                                <TableCell
                                                    colSpan={adjustable.length + 2}
                                                    className="pt-0 whitespace-normal"
                                                    aria-live="polite"
                                                >
                                                    <div className="sticky left-2 max-w-[calc(100vw-6rem)] space-y-2">
                                                        {notes.map((note) =>
                                                            note.warning ? (
                                                                <Notice key={note.message}>{note.message}</Notice>
                                                            ) : (
                                                                <p
                                                                    key={note.message}
                                                                    className="text-sm text-muted-foreground"
                                                                >
                                                                    {note.message}
                                                                </p>
                                                            ),
                                                        )}
                                                    </div>
                                                </TableCell>
                                            </TableRow>
                                        ),
                                    ];
                                })}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
                {marketplaces.length > 0 && (
                    <p className="text-sm text-muted-foreground">
                        {marketplaces.map((c) => c.name).join(' and ')} always get the stock of what you list there, and
                        every sale there counts.
                    </p>
                )}
                <div className="flex flex-wrap items-center gap-3">
                    <Button disabled={form.processing || !dirty}>Save rules</Button>
                    {recounts && (
                        <p className="text-sm text-muted-foreground">
                            Changing how stock travels starts over with the counts of its source. Slate stops sending to
                            every connection until you have looked at them and start it again.
                        </p>
                    )}
                </div>
            </form>
        </>
    );
}
