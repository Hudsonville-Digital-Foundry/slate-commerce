import { useForm, usePoll } from '@inertiajs/react';
import { type FormEvent, useEffect } from 'react';

import { Empty, PageHeader } from '@/components/admin';
import { CheckField, SelectField, TextField } from '@/components/field';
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
    status: 'waiting' | 'running' | 'finished' | 'failed';
    step: string;
    error: string;
    created_at: string;
}

const partLabels: Record<string, string> = {
    products: 'Products, categories, images and stock',
    customers: 'Customers',
    orders: 'Orders',
    coupons: 'Coupons',
    reviews: 'Product reviews',
};

const title = (text: string) =>
    text === 'posts' ? 'Blog posts' : text.charAt(0).toUpperCase() + text.slice(1).replaceAll('_', ' ');

const busy = ({ status }: Result) => status === 'waiting' || status === 'running';

interface Props {
    imports: Result[];
    kinds: string[];
    parts: string[];
    /** Connected systems whose collections can be copied. */
    connections: { id: number; name: string }[];
}

export default function Import({ imports, kinds, parts, connections }: Props) {
    const running = imports.some(busy);
    const { start, stop } = usePoll(2000, { only: ['imports'] }, { autoStart: false });

    useEffect(() => {
        if (running) {
            start();
        }

        return stop;
    }, [running]);

    return (
        <>
            <PageHeader ofStore title="Import" />
            <WooCommerce parts={parts} running={running} />
            <Shopify kinds={kinds.filter((kind) => kind !== 'singles')} />
            {connections.length > 0 && <Collections connections={connections} />}
            <TCGplayer />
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
                                        {result.kind === 'woocommerce' ? 'WooCommerce' : title(result.kind)} from{' '}
                                        {result.filename}
                                    </p>
                                    <p className="text-muted-foreground">
                                        {formatDate(result.created_at)}: {result.created} created, {result.updated}{' '}
                                        updated, {result.skipped} skipped
                                    </p>
                                    {busy(result) && (
                                        <p role="status">{result.step || 'Waiting for the server to start'}</p>
                                    )}
                                    {result.error && <p className="text-destructive">{result.error}</p>}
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

function WooCommerce({ parts, running }: { parts: string[]; running: boolean }) {
    const form = useForm({ site: '', key: '', secret: '', parts });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/import/woocommerce', {
            preserveScroll: true,
            onSuccess: () => form.reset('key', 'secret'),
        });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>From WooCommerce</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                <p className="text-sm text-muted-foreground">
                    Slate reads your store and changes nothing in it. Importing again brings everything up to date with
                    WooCommerce, which replaces changes you made to the same products in Slate.
                </p>
                <form onSubmit={submit} className="grid max-w-md gap-4">
                    <TextField
                        label="Store address"
                        placeholder="https://example.com"
                        required
                        value={form.data.site}
                        error={form.errors.site}
                        onChange={(site) => form.setData('site', site)}
                    />
                    <TextField
                        label="Consumer key"
                        help="In WordPress, go to WooCommerce, Settings, Advanced, REST API and add a key with read permission."
                        required
                        autoComplete="off"
                        value={form.data.key}
                        error={form.errors.key}
                        onChange={(key) => form.setData('key', key)}
                    />
                    <TextField
                        label="Consumer secret"
                        help="Slate forgets the key and secret when the import is done."
                        type="password"
                        required
                        autoComplete="off"
                        value={form.data.secret}
                        error={form.errors.secret}
                        onChange={(secret) => form.setData('secret', secret)}
                    />
                    <fieldset className="grid gap-2">
                        <legend className="mb-2 text-sm font-medium">What to import</legend>
                        {parts.map((part) => (
                            <CheckField
                                key={part}
                                label={partLabels[part] ?? title(part)}
                                checked={form.data.parts.includes(part)}
                                onChange={(checked) =>
                                    form.setData(
                                        'parts',
                                        parts.filter((other) =>
                                            other === part ? checked : form.data.parts.includes(other),
                                        ),
                                    )
                                }
                            />
                        ))}
                        {form.errors.parts && (
                            <p role="alert" className="text-sm text-destructive">
                                {form.errors.parts}
                            </p>
                        )}
                    </fieldset>
                    <Button disabled={form.processing || running} className="w-fit">
                        {running ? 'An import is running' : 'Start import'}
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

function Shopify({ kinds }: { kinds: string[] }) {
    const form = useForm<{ kind: string; file: File | null }>({ kind: kinds[0] ?? '', file: null });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/import');
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>From Shopify or a spreadsheet</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                <p className="text-sm text-muted-foreground">
                    Export CSV files from Shopify and import them in this order: products, collections, inventory,
                    customers, and orders. Importing a file again updates what is there, except orders, which are only
                    imported once. Past orders are kept for reference and don't change stock. Redirects can be imported
                    at any time. Store credit and points are for lists that you made yourself, with the columns name,
                    email, phone, and balance or points. Each customer gets their balance once.
                </p>
                <p className="text-sm text-muted-foreground">
                    Shopify has no export for collections, blog posts, and pages. The app Matrixify makes ones that you
                    can import here.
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
    );
}

function Collections({ connections }: { connections: Props['connections'] }) {
    const form = useForm({ connection_id: connections[0]?.id ?? 0 });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/import/collections', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Collections from a connected Shopify store</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                <p className="text-sm text-muted-foreground">
                    Copies each collection with its rules, picture, order, and the products you picked by hand. Slate
                    only reads from Shopify and changes nothing there. Let the products come over first. You can do this
                    again later, but it replaces what you changed about these collections in Slate.
                </p>
                <form onSubmit={submit} className="grid max-w-md gap-4">
                    {connections.length > 1 && (
                        <SelectField
                            label="Store"
                            value={String(form.data.connection_id)}
                            options={connections.map(({ id, name }): [string, string] => [String(id), name])}
                            onChange={(id) => form.setData('connection_id', Number(id))}
                        />
                    )}
                    {form.errors.connection_id && (
                        <p role="alert" className="text-sm text-destructive">
                            {form.errors.connection_id}
                        </p>
                    )}
                    <Button disabled={form.processing} className="w-fit">
                        {form.processing
                            ? 'Copying'
                            : `Copy collections${connections.length === 1 ? ` from ${connections[0]?.name}` : ''}`}
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

function TCGplayer() {
    const form = useForm<{ kind: string; file: File | null }>({ kind: 'singles', file: null });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/import');
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Trading cards from TCGplayer</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                <p className="text-sm text-muted-foreground">
                    In TCGplayer's seller portal, export your inventory from the Pricing tab. A file of your own works
                    too, with the columns Game, Set, Name, Number, Condition, Finish, Quantity and Price. The quantities
                    replace what Slate has at your first location.
                </p>
                <form onSubmit={submit} className="grid max-w-md gap-4">
                    <Input
                        type="file"
                        accept=".csv,text/csv"
                        required
                        aria-label="CSV file of trading cards"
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
    );
}
