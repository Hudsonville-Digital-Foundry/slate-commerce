import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Empty, PageHeader } from '@/components/admin';
import { SelectField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { formatDate } from '@/lib/money';

interface Result {
    id: number;
    kind: string;
    filename: string;
    created: number;
    updated: number;
    skipped: number;
    problems: string[];
    created_at: string;
}

const title = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

export default function Import({ imports, kinds }: { imports: Result[]; kinds: string[] }) {
    const form = useForm<{ kind: string; file: File | null }>({ kind: kinds[0] ?? '', file: null });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/import');
    };

    return (
        <>
            <PageHeader title="Import from Shopify" />
            <Card>
                <CardContent className="grid gap-4">
                    <p className="text-sm text-muted-foreground">
                        Export CSV files from Shopify and import them in this order: products, inventory, customers,
                        orders. Importing a file again updates what is there, except orders, which are only imported
                        once. Past orders are kept for reference and don't change stock. Redirects can be imported at
                        any time.
                    </p>
                    <form onSubmit={submit} className="grid max-w-md gap-4">
                        <SelectField
                            label="What is in the file"
                            value={form.data.kind}
                            error={form.errors.kind}
                            options={kinds.map((kind): [string, string] => [kind, title(kind)])}
                            onChange={(kind) => form.setData('kind', kind)}
                        />
                        <Input
                            type="file"
                            accept=".csv,text/csv"
                            required
                            aria-label="CSV file"
                            onChange={(event) => form.setData('file', event.target.files?.[0] ?? null)}
                        />
                        {form.errors.file && (
                            <p role="alert" className="text-sm text-destructive">
                                {form.errors.file}
                            </p>
                        )}
                        <Button disabled={form.processing} className="w-fit">
                            {form.processing ? 'Importing' : 'Import'}
                        </Button>
                    </form>
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Latest imports</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="text-sm">
                    {imports.length === 0 ? (
                        <Empty>Nothing has been imported yet.</Empty>
                    ) : (
                        <ul className="divide-y">
                            {imports.map((result) => (
                                <li key={result.id} className="py-3">
                                    <p className="font-medium">
                                        {title(result.kind)} from {result.filename}
                                    </p>
                                    <p className="text-muted-foreground">
                                        {formatDate(result.created_at)}: {result.created} created, {result.updated}{' '}
                                        updated, {result.skipped} skipped
                                    </p>
                                    {result.problems.length > 0 && (
                                        <details className="mt-1">
                                            <summary className="cursor-pointer">
                                                {result.problems.length}{' '}
                                                {result.problems.length === 1 ? 'note' : 'notes'}
                                            </summary>
                                            <ul className="mt-1 list-disc space-y-1 pl-5">
                                                {result.problems.map((problem) => (
                                                    <li key={problem}>{problem}</li>
                                                ))}
                                            </ul>
                                        </details>
                                    )}
                                </li>
                            ))}
                        </ul>
                    )}
                </CardContent>
            </Card>
        </>
    );
}
