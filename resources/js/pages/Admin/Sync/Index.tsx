import { Link, router, usePoll } from '@inertiajs/react';

import { Empty, Notice } from '@/components/admin';
import { JobTable, StateBadge, SyncHeader } from '@/components/sync';
import { useStoreName } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { ago, type ConnectionRow, count, type SyncJob } from '@/lib/sync';

interface Props {
    connections: ConnectionRow[];
    jobs: SyncJob[];
    attention: { product_id: number; connection_id: number; title: string; message: string }[];
    rules: number;
    /** How many rules may work against each other. */
    warnings: number;
    /** How many products share a code with several others. */
    unclear: number;
}

export default function Index({ connections, jobs, attention, rules, warnings, unclear }: Props) {
    const owner = useCan()('sync.setup');
    usePoll(3000, { only: ['connections', 'jobs', 'attention', 'rules', 'warnings', 'unclear'] });

    return (
        <>
            <SyncHeader title="Sync">
                {owner && (
                    <Button asChild>
                        <Link href="/admin/sync/connections/create">Add connection</Link>
                    </Button>
                )}
            </SyncHeader>
            <Steps connections={connections} rules={rules} />
            {owner && warnings > 0 && (
                <Notice>
                    {warnings === 1 ? 'One of your rules' : `${warnings} of your rules`} may not do what you expect.{' '}
                    <Link href="/admin/sync/rules" className="underline underline-offset-4">
                        Look at the rules
                    </Link>
                </Notice>
            )}
            {unclear > 0 && (
                <Notice>
                    {count(unclear, 'product')} couldn&apos;t be matched, because several others have the same SKU or
                    barcode.{' '}
                    <Link href="/admin/sync/matches/shared" className="underline underline-offset-4">
                        Choose which is which
                    </Link>
                </Notice>
            )}
            <div className="grid gap-4 lg:grid-cols-2">
                {connections.map((connection) => (
                    <ConnectionCard key={connection.id} connection={connection} owner={owner} />
                ))}
            </div>
            {attention.length > 0 && (
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Needs a person</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <ul className="divide-y text-sm">
                            {attention.map((item) => (
                                <li
                                    key={`${item.product_id}-${item.connection_id}-${item.message}`}
                                    className="py-2 first:pt-0 last:pb-0"
                                >
                                    <Link
                                        href={`/admin/sync/products/${item.product_id}`}
                                        className="font-medium underline-offset-4 hover:underline"
                                    >
                                        {item.title}
                                    </Link>
                                    <span className="text-muted-foreground">
                                        {' '}
                                        in {connections.find((c) => c.id === item.connection_id)?.name}
                                    </span>
                                    <p className="text-muted-foreground">{item.message}</p>
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
            )}
            {jobs.length > 0 && (
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center justify-between">
                            <h2>Latest jobs</h2>
                            <Link
                                href="/admin/sync/jobs"
                                className="text-sm font-normal text-muted-foreground underline-offset-4 hover:underline"
                            >
                                All jobs
                            </Link>
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <JobTable jobs={jobs} connections={connections} />
                    </CardContent>
                </Card>
            )}
        </>
    );
}

/** Says what to do next, until the first connection sends changes. */
function Steps({ connections, rules }: { connections: ConnectionRow[]; rules: number }) {
    const ready = connections.filter((c) => c.first_read_at !== null).length;

    if (connections.some((c) => c.sends && c.connector !== 'slate')) {
        return null;
    }

    if (connections.length === 0) {
        return (
            <Empty>
                Connect Shopify, Lightspeed or WooCommerce, and Slate becomes the one place for their products, stock
                and orders.
            </Empty>
        );
    }

    const steps: [string, boolean][] = [
        ['Connect every system you sell with. Slate copies their products, stock, and orders.', ready > 1],
        ['Under Rules, check which system is right about what. Slate leads unless you change it.', rules > 0],
        ['Open each connection, look at what would change there, and let Slate send it.', false],
    ];

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Your other systems aren&apos;t changed yet</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <ol className="list-decimal space-y-1 pl-5 text-sm">
                    {steps.map(([text, done]) => (
                        <li key={text} className={done ? 'text-muted-foreground line-through' : undefined}>
                            {text}
                            {done && <span className="sr-only"> (done)</span>}
                        </li>
                    ))}
                </ol>
            </CardContent>
        </Card>
    );
}

function ConnectionCard({ connection, owner }: { connection: ConnectionRow; owner: boolean }) {
    const { waiting, state } = connection;
    const storeName = useStoreName();
    const path = `/admin/sync/connections/${connection.id}`;
    const post = (action: string, data = {}) => router.post(`${path}/${action}`, data, { preserveScroll: true });

    const numbers: [string, string][] = [
        ['Products', connection.products.toLocaleString()],
        ['Products to change', waiting.products.toLocaleString()],
        ['Counts to change', waiting.levels.toLocaleString()],
    ];
    if (connection.traits.orders) {
        numbers.push(['Orders copied', connection.orders.toLocaleString()]);
    }
    if (connection.creates) {
        numbers.push(['Products to add', waiting.additions.toLocaleString()]);
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle className="flex flex-wrap items-center justify-between gap-2">
                    <h2>{connection.name}</h2>
                    <StateBadge connection={connection} />
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    {connection.connector !== 'slate' &&
                        storeName(connection.store_id) &&
                        `For ${storeName(connection.store_id)}. `}
                    {connection.name !== connection.system && `${connection.system}. `}
                    {connection.last_read_at ? `Last checked ${ago(connection.last_read_at)}` : 'Not checked yet'}
                </p>
            </CardHeader>
            <CardContent className="mt-auto space-y-4">
                {connection.running && (
                    <p className="text-sm">
                        {count(connection.running.checked, 'product')} checked, {connection.running.received} changes
                        received, {connection.running.sent} sent, {count(connection.running.orders, 'order')} copied.
                    </p>
                )}
                {connection.last_error && (
                    <p role="alert" className="text-sm text-destructive">
                        {connection.last_error}
                    </p>
                )}
                {connection.orders_error && (
                    <p role="alert" className="text-sm text-destructive">
                        Orders aren&apos;t copied: {connection.orders_error}
                    </p>
                )}
                {connection.orders_behind && (
                    <p className="text-sm text-muted-foreground">Still copying older orders.</p>
                )}
                {state === 'held' && (
                    <p role="alert" className="text-sm text-destructive">
                        {count(waiting.products + (connection.creates ? waiting.additions : 0), 'product')} would change
                        at once, which is more than usual. Stock still syncs. Look at them before you approve.
                    </p>
                )}
                {connection.unmapped > 0 && (
                    <p className="text-sm text-muted-foreground">
                        The stock of {count(connection.unmapped, 'location')} isn&apos;t synced.
                    </p>
                )}
                <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 text-sm">
                    {numbers.map(([label, value]) => (
                        <div key={label}>
                            <dt className="text-xs text-muted-foreground">{label}</dt>
                            <dd className="text-lg font-semibold tabular-nums">{value}</dd>
                        </div>
                    ))}
                </dl>
                <div className="flex flex-wrap gap-2">
                    {owner && state === 'held' && (
                        <Button size="sm" onClick={() => post('approvals')}>
                            Approve changes
                        </Button>
                    )}
                    {waiting.products + waiting.levels > 0 && (
                        <Button asChild size="sm" variant="outline">
                            <Link href="/admin/sync/products?show=waiting">See changes</Link>
                        </Button>
                    )}
                    {connection.enabled && (
                        <Button size="sm" variant="outline" onClick={() => post('reads')}>
                            Check now
                        </Button>
                    )}
                    {owner && (
                        <Button asChild size="sm" variant="outline">
                            <Link href={path}>{state === 'setup' ? 'Finish setup' : 'Settings'}</Link>
                        </Button>
                    )}
                </div>
            </CardContent>
        </Card>
    );
}
