import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Empty } from '@/components/admin';
import { Select } from '@/components/field';
import { SyncHeader } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { type ConnectionRow, fieldLabels, type Mode, type Rule } from '@/lib/sync';

const modes: [Mode, string][] = [
    ['off', "Don't sync"],
    ['one_way', 'One way, from the source'],
    ['two_ways', 'Both ways'],
];

export default function Rules({ rules, connections }: { rules: Rule[]; connections: ConnectionRow[] }) {
    const form = useForm({ rules });
    const errors = form.errors as Record<string, string | undefined>;

    if (connections.length === 0) {
        return (
            <>
                <SyncHeader title="Rules" />
                <Empty>Add a connection first.</Empty>
            </>
        );
    }

    const change = (at: number, values: Partial<Rule>) =>
        form.setData(
            'rules',
            form.data.rules.map((rule, i) => (i === at ? { ...rule, ...values } : rule)),
        );
    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/sync/rules', { preserveScroll: true });
    };

    const stock = form.data.rules.find((r) => r.field === 'stock');
    const before = rules.find((r) => r.field === 'stock');
    const recounts = stock?.mode !== before?.mode || stock?.connection_id !== before?.connection_id;

    return (
        <>
            <SyncHeader title="Rules" />
            <p className="max-w-prose text-sm text-muted-foreground">
                One way, only changes at the source of truth count, and changes anywhere else are put back. Both ways, a
                change anywhere goes everywhere, and the source of truth settles it when two systems change at once.
                Sales always add up: two systems that each sell one take two off the stock.
            </p>
            <form onSubmit={submit} className="space-y-4">
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>What</TableHead>
                                    <TableHead>Sync</TableHead>
                                    <TableHead>Source of truth</TableHead>
                                    <TableHead>Sent to</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {form.data.rules.map((rule, i) => {
                                    const label = fieldLabels[rule.field] ?? rule.field;
                                    const sources = connections.filter((c) => c.traits.reads?.includes(rule.field));
                                    const receivers = connections.filter(
                                        (c) =>
                                            c.traits.writes?.includes(rule.field) &&
                                            (rule.mode === 'two_ways' || c.id !== rule.connection_id),
                                    );
                                    const error = errors[`rules.${i}`];

                                    return (
                                        <TableRow key={rule.field}>
                                            <TableCell className="font-medium">
                                                {label}
                                                {error && (
                                                    <p role="alert" className="text-xs font-normal text-destructive">
                                                        {error}
                                                    </p>
                                                )}
                                            </TableCell>
                                            <TableCell>
                                                <Select
                                                    aria-label={`How to sync: ${label}`}
                                                    aria-invalid={!!error}
                                                    value={rule.mode}
                                                    options={modes}
                                                    onChange={(e) => change(i, { mode: e.target.value as Mode })}
                                                />
                                            </TableCell>
                                            <TableCell>
                                                {rule.mode !== 'off' && (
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
                                                            change(i, {
                                                                connection_id: e.target.value
                                                                    ? Number(e.target.value)
                                                                    : null,
                                                            })
                                                        }
                                                    />
                                                )}
                                            </TableCell>
                                            <TableCell className="whitespace-normal text-muted-foreground">
                                                {rule.mode !== 'off' &&
                                                    (receivers.map((c) => c.name).join(', ') || 'Nothing else has it')}
                                            </TableCell>
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
                <div className="flex flex-wrap items-center gap-3">
                    <Button disabled={form.processing || !form.isDirty}>Save rules</Button>
                    {recounts && (
                        <p className="text-sm text-muted-foreground">
                            Changing the rule for stock starts over with the counts of its source. Slate stops sending
                            to every connection until you have looked at them and start it again.
                        </p>
                    )}
                </div>
            </form>
        </>
    );
}
