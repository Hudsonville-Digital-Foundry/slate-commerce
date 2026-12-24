import { Link, router, useForm, usePage, usePoll } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useState } from 'react';

import { Confirm } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { type Setting, SettingFields } from '@/components/settings';
import { StateBadge, SyncHeader } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { ago, type ConnectionRow, count, type Place } from '@/lib/sync';

interface Location {
    id: number;
    name: string;
    place_id: number | null;
}

interface Props {
    connection: ConnectionRow;
    info: { settings: Setting[] | null };
    values: Record<string, string>;
    stored: string[];
    locations: Location[];
    places: Place[];
    signs_in: boolean;
}

export default function Connection(props: Props) {
    const { connection, locations, signs_in } = props;
    const { flash } = usePage();
    const path = `/admin/sync/connections/${connection.id}`;
    usePoll(3000, { only: ['connection', 'locations', 'places'] });

    return (
        <>
            <SyncHeader title={connection.name}>
                <StateBadge connection={connection} />
            </SyncHeader>
            {(flash.problem || connection.last_error) && (
                <p
                    role="alert"
                    className="rounded-md border border-destructive bg-card px-4 py-3 text-sm text-destructive"
                >
                    {flash.problem ?? connection.last_error}
                </p>
            )}
            {signs_in && (connection.state === 'setup' || connection.failures > 0) && (
                <Section title="Sign in">
                    <p className="text-sm">
                        Sign in to {connection.system} to let Slate read your products, stock and sales there, and
                        change products and stock when you allow it.
                    </p>
                    <Button asChild>
                        {/* This leaves the admin, so it can't be an Inertia visit. */}
                        <a href={`${path}/sign-in`}>Sign in to {connection.system}</a>
                    </Button>
                </Section>
            )}
            {connection.traits.lists && connection.state !== 'setup' && (
                <Section title="What is for sale">
                    <p className="text-sm">
                        Nothing goes on {connection.name} by itself. Open a{' '}
                        <Link href="/admin/products" className="font-medium underline underline-offset-4">
                            product
                        </Link>{' '}
                        and choose {connection.name} under Marketplaces to list it. Its price, stock, description and
                        pictures follow the product from then on.
                    </p>
                </Section>
            )}
            {connection.first_read_at && <Sending connection={connection} path={path} />}
            {connection.traits.orders && connection.state !== 'setup' && <Orders connection={connection} path={path} />}
            {locations.length > 0 && (
                <Locations key={locations.map((l) => `${l.id}:${l.place_id}`).join()} {...props} path={path} />
            )}
            <Settings {...props} path={path} />
            {connection.state !== 'setup' && (
                <Section title="Checking for changes">
                    <p className="text-sm">
                        {connection.last_read_at
                            ? `Last checked ${ago(connection.last_read_at)}.`
                            : 'Slate is about to read everything.'}{' '}
                        Everything is read again every six hours, to find what was deleted.
                    </p>
                    <div className="flex flex-wrap gap-2">
                        <Button
                            variant="outline"
                            onClick={() => router.post(`${path}/reads`, { everything: true }, { preserveScroll: true })}
                        >
                            Read everything now
                        </Button>
                        <Button
                            variant="outline"
                            onClick={() =>
                                router.put(
                                    `${path}/switches`,
                                    { enabled: !connection.enabled },
                                    { preserveScroll: true },
                                )
                            }
                        >
                            {connection.enabled ? 'Pause' : 'Go on syncing'}
                        </Button>
                    </div>
                </Section>
            )}
            <Section title="Disconnect">
                <p className="text-sm">
                    {connection.name} keeps everything it has. Rules that use it as the source of truth are switched
                    off.
                </p>
                <Confirm label="Disconnect" question={`Disconnect ${connection.name}?`} href={path} />
            </Section>
        </>
    );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{title}</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="space-y-4 [&>*:last-child]:mb-0">{children}</CardContent>
        </Card>
    );
}

function Sending({ connection, path }: { connection: ConnectionRow; path: string }) {
    const { errors } = usePage().props;
    const { waiting, sends, creates } = connection;
    const flip = (switches: { sends?: boolean; creates?: boolean }) =>
        router.put(`${path}/switches`, switches, { preserveScroll: true });

    return (
        <Section title="Sending changes">
            <p className="text-sm">
                {waiting.pending > 0
                    ? 'Slate is working out what your new rules change. This takes a moment.'
                    : sends
                      ? `Slate sends changes to ${connection.name} as your rules say.`
                      : `Slate only reads from ${connection.name}. With your rules as they are, sending would change ${count(waiting.products, 'product')} and ${count(waiting.levels, 'stock count')} there${creates ? `, and add ${count(waiting.additions, 'product')}` : ''}.`}
            </p>
            {errors.sends && (
                <p role="alert" className="text-sm text-destructive">
                    {errors.sends}
                </p>
            )}
            <div className="flex flex-wrap gap-2">
                {connection.held && (
                    <Button
                        disabled={waiting.pending > 0}
                        onClick={() => router.post(`${path}/approvals`, {}, { preserveScroll: true })}
                    >
                        Approve {count(waiting.products + (creates ? waiting.additions : 0), 'held change')}
                    </Button>
                )}
                <Button
                    variant={sends ? 'outline' : 'default'}
                    disabled={!sends && waiting.pending > 0}
                    onClick={() => flip({ sends: !sends })}
                >
                    {sends ? 'Stop sending' : 'Start sending'}
                </Button>
                {waiting.products + waiting.levels > 0 && (
                    <Button variant="outline" onClick={() => router.visit('/admin/sync/products?show=waiting')}>
                        See what would change
                    </Button>
                )}
            </div>
            {connection.traits.creates && (creates || waiting.additions > 0) && (
                <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-4">
                    <p className="max-w-prose text-sm">
                        {creates
                            ? `Products and variants that ${connection.name} doesn't have are added to it. New products start as drafts where drafts exist.`
                            : `${count(waiting.additions, 'product')} with a SKU could be added to ${connection.name}. Slate doesn't add any until you say so.`}
                    </p>
                    <Button variant="outline" onClick={() => flip({ creates: !creates })}>
                        {creates ? 'Stop adding products' : 'Add missing products'}
                    </Button>
                </div>
            )}
        </Section>
    );
}

function Orders({ connection, path }: { connection: ConnectionRow; path: string }) {
    const { copies_orders: copies, orders, orders_behind, orders_error, name } = connection;

    return (
        <Section title="Orders">
            <p className="text-sm">
                {copies
                    ? `Orders from ${name} are copied into Slate, where each one says where it came from. ${count(orders, 'order')} so far${orders_behind ? ', and older ones are on their way' : ''}.`
                    : `Orders from ${name} aren't copied. ${orders > 0 ? `The ${count(orders, 'order')} that Slate has stay.` : ''}`}
            </p>
            {orders_error && (
                <p role="alert" className="text-sm text-destructive">
                    {orders_error}
                </p>
            )}
            <div className="flex flex-wrap gap-2">
                {orders > 0 && (
                    <Button variant="outline" asChild>
                        <Link href={`/admin/orders?source=${connection.connector}`}>See its orders</Link>
                    </Button>
                )}
                <Button
                    variant="outline"
                    onClick={() => router.put(`${path}/switches`, { orders: !copies }, { preserveScroll: true })}
                >
                    {copies ? 'Stop copying orders' : 'Copy orders'}
                </Button>
            </div>
        </Section>
    );
}

const newPlace = 'new';

function Locations({ connection, locations, places, path }: Props & { path: string }) {
    const [chosen, setChosen] = useState(() => locations.map((l) => (l.place_id === null ? '' : String(l.place_id))));
    const { errors } = usePage().props;
    const changed = locations.some((l, i) => chosen[i] !== (l.place_id === null ? '' : String(l.place_id)));

    const save = () =>
        router.put(
            `${path}/places`,
            {
                places: locations.map((l, i) => ({
                    location_id: l.id,
                    place_id: chosen[i] === '' || chosen[i] === newPlace ? null : Number(chosen[i]),
                    new_name: chosen[i] === newPlace ? l.name : '',
                })),
            },
            { preserveScroll: true },
        );

    return (
        <Section title="Locations">
            <p className="text-sm">
                Stock is shared between locations that stand for the same place. Two shops that count separately need
                two places.
            </p>
            {locations.map((location, i) => (
                <SelectField
                    key={location.id}
                    label={location.name === connection.system ? 'Its stock counts' : location.name}
                    error={errors[`places.${i}`]}
                    value={chosen[i] ?? ''}
                    options={[
                        ['', "Don't sync its stock"],
                        ...places.map((p): [string, string] => [String(p.id), p.name]),
                        [newPlace, `A new place called ${location.name}`],
                    ]}
                    onChange={(value) => setChosen(chosen.map((old, at) => (at === i ? value : old)))}
                />
            ))}
            {errors.places && (
                <p role="alert" className="text-sm text-destructive">
                    {errors.places}
                </p>
            )}
            {changed && (
                <div className="flex flex-wrap items-center gap-3">
                    <Button onClick={save}>Save locations</Button>
                    {connection.sends && (
                        <p className="text-sm text-muted-foreground">
                            Slate stops sending to {connection.name} until you have looked at the new counts.
                        </p>
                    )}
                </div>
            )}
        </Section>
    );
}

function Settings({ connection, info, values, stored, path }: Props & { path: string }) {
    const settings = info.settings ?? [];
    const form = useForm({ name: connection.name, settings: values });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(path, { preserveScroll: true });
    };

    return (
        <Section title="Settings">
            <form onSubmit={submit} className="grid gap-4">
                <TextField label="Name" value={form.data.name} onChange={(name) => form.setData('name', name)} />
                <SettingFields
                    settings={settings}
                    values={form.data.settings}
                    stored={stored}
                    errors={Object.fromEntries(settings.map((s) => [s.key, errors[`settings.${s.key}`]]))}
                    onChange={(next) => form.setData('settings', next)}
                />
                {errors.settings && (
                    <p role="alert" className="text-sm text-destructive">
                        {errors.settings}
                    </p>
                )}
                <div>
                    <Button disabled={form.processing}>Save</Button>
                </div>
            </form>
        </Section>
    );
}
