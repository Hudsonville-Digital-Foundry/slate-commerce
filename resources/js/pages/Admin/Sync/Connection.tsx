import { Link, router, useForm, useHttp, usePage, usePoll } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useEffect, useState } from 'react';

import { Confirm, Notice, PageHeader } from '@/components/admin';
import { CollectionRules } from '@/components/collection-rules';
import { CheckField, SelectField, TextField } from '@/components/field';
import { type Setting, SettingFields } from '@/components/settings';
import { StateBadge } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { Rule } from '@/lib/collections';
import { type Adding, ago, type ConnectionRow, count, type Kinds, type Place } from '@/lib/sync';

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
    adding: Adding;
    kinds?: Kinds;
}

export default function Connection(props: Props) {
    const { connection, locations, signs_in } = props;
    const { flash } = usePage();
    const path = `/admin/sync/connections/${connection.id}`;
    usePoll(3000, { only: ['connection', 'locations', 'places'] });

    return (
        <>
            <PageHeader title={connection.name}>
                <StateBadge connection={connection} />
            </PageHeader>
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
            {connection.traits.creates && connection.state !== 'setup' && (
                <NewProducts key={JSON.stringify(props.adding)} {...props} path={path} />
            )}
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
    const { name, waiting, sends, sends_chosen: tries } = connection;
    const send = (switches: { sends: boolean; chosen?: boolean }) =>
        router.put(`${path}/switches`, switches, { preserveScroll: true });

    const explain = () => {
        if (waiting.pending > 0) {
            return 'Slate is working out what your last change means for your products. This takes a moment.';
        }

        if (sends) {
            return `Slate sends changes to ${name} as your rules say.`;
        }

        if (tries) {
            return `You're trying this out. Slate only sends the ${count(waiting.chosen, 'product')} you chose for ${name}, and leaves everything else there alone.`;
        }

        return `Slate only reads from ${name}. With your rules as they are, sending would change ${count(waiting.products, 'product')} and ${count(waiting.levels, 'stock count')} there${waiting.additions > 0 ? `, and add ${count(waiting.additions, 'product')}` : ''}.`;
    };

    return (
        <Section title="Sending changes">
            <p className="max-w-prose text-sm">{explain()}</p>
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
                        Approve {count(waiting.products + waiting.additions, 'held change')}
                    </Button>
                )}
                {!sends && (
                    <Button disabled={waiting.pending > 0} onClick={() => send({ sends: true })}>
                        {tries ? 'Send everything' : 'Start sending'}
                    </Button>
                )}
                {!sends && !tries && waiting.chosen > 0 && (
                    <Button
                        variant="outline"
                        disabled={waiting.pending > 0}
                        onClick={() => send({ sends: true, chosen: true })}
                    >
                        Only send the {count(waiting.chosen, 'product')} you chose
                    </Button>
                )}
                {(sends || tries) && (
                    <Button variant="outline" onClick={() => send({ sends: false })}>
                        Stop sending
                    </Button>
                )}
                {waiting.products + waiting.levels > 0 && (
                    <Button variant="outline" onClick={() => router.visit('/admin/sync/products?show=waiting')}>
                        See what would change
                    </Button>
                )}
            </div>
            {!sends &&
                !tries &&
                waiting.chosen === 0 &&
                connection.traits.creates &&
                connection.connector !== 'slate' && (
                    <p className="max-w-prose text-sm text-muted-foreground">
                        Want to try it with a few products first? Choose them under{' '}
                        <Link
                            href={`/admin/sync/selling?connection=${connection.id}`}
                            className="font-medium underline underline-offset-4"
                        >
                            Where it&apos;s sold
                        </Link>
                        , and you can send just those.
                    </p>
                )}
        </Section>
    );
}

/** A rule that keeps out what nobody can buy yet. */
const usualRules: Rule[] = [
    { field: 'stock', operator: 'more_than', values: ['0'] },
    { field: 'price', operator: 'more_than', values: ['0'] },
];

function NewProducts({ connection, adding, kinds, path }: Props & { path: string }) {
    const { name, traits, connector } = connection;
    const form = useForm<Adding>(adding);
    const { data } = form;
    const slate = connector === 'slate';
    const drafts = traits.writes?.includes('status') ?? false;
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`${path}/additions`, { preserveScroll: true });
    };

    const modes: [string, string][] = [
        ['nothing', slate ? 'Nothing' : 'Nothing, we choose each product'],
        ['new', 'New products that fit our rules'],
        ['all', "Every product it doesn't have"],
    ];

    return (
        <Section title="New products">
            <form onSubmit={submit} className="grid gap-4">
                <SelectField
                    label={`What should ${name} get by itself?`}
                    error={errors.mode}
                    value={data.mode}
                    options={modes.filter(([mode]) => mode !== 'new' || !slate)}
                    onChange={(mode) =>
                        form.setData({
                            ...data,
                            mode: mode as Adding['mode'],
                            rules: mode === 'new' && data.rules.length === 0 ? usualRules : data.rules,
                        })
                    }
                />
                {data.mode === 'new' && (
                    <div className="grid gap-4 rounded-md border p-4">
                        <p className="max-w-prose text-sm">
                            From now on, a product that turns up in another system goes to {name} as soon as it fits.
                            What you have already stays where it is, and so does anything that {name} seems to have
                            under the same title.
                        </p>
                        <CollectionRules
                            rules={data.rules}
                            anyRule={data.any_rule}
                            tags={kinds?.tags ?? []}
                            error={errors.rules}
                            looksAt={['stock', 'price', 'tag', 'product_type', 'vendor', 'title']}
                            empty={`Without rules, every new product goes to ${name}.`}
                            stockHelp="All your locations together."
                            whenLabel="A product fits when"
                            counts={{
                                path: `${path}/additions/counts`,
                                say: ({ fits = 0, absent = 0 }) =>
                                    `${count(fits, 'product')} you have now would fit. ${name} doesn't have ${absent.toLocaleString()} of them.`,
                            }}
                            onChange={(change) => form.setData({ ...data, ...change })}
                        />
                    </div>
                )}
                {!slate && (
                    <p className="max-w-prose text-sm text-muted-foreground">
                        To add products you have already, choose them under{' '}
                        <Link
                            href={`/admin/sync/selling?connection=${connection.id}&show=absent`}
                            className="font-medium underline underline-offset-4"
                        >
                            Where it&apos;s sold
                        </Link>
                        . You can tick many at once.
                    </p>
                )}
                {drafts && !slate && (
                    <SelectField
                        label="How do products start there?"
                        help="This goes for the ones you choose yourself too."
                        value={data.live ? 'live' : 'draft'}
                        options={[
                            ['live', 'For sale right away'],
                            ['draft', 'As a draft, until someone looks at it'],
                        ]}
                        onChange={(value) => form.setData('live', value === 'live')}
                    />
                )}
                {drafts && !slate && data.live && (
                    <Channels
                        name={name}
                        path={path}
                        chosen={data.channels}
                        onChange={(channels) => form.setData('channels', channels)}
                    />
                )}
                <div>
                    <Button disabled={form.processing || !form.isDirty}>Save</Button>
                </div>
            </form>
        </Section>
    );
}

interface Channel {
    id: string;
    name: string;
}

/** The sales channels of a system that has them, such as Shopify. */
function Channels({
    name,
    path,
    chosen,
    onChange,
}: {
    name: string;
    path: string;
    chosen: string[];
    onChange: (channels: string[]) => void;
}) {
    const [channels, setChannels] = useState<Channel[] | null>(null);
    const [problem, setProblem] = useState('');
    const http = useHttp<Record<string, never>, { channels: Channel[] | null }>({});

    const load = () => {
        setProblem('');
        void http.get(`${path}/channels`, {
            onSuccess: (answer) => setChannels(answer.channels),
            onError: (errors) => setProblem(Object.values(errors as Record<string, string>)[0] ?? ''),
            onHttpException: () => setProblem(`Slate couldn't ask ${name} for its sales channels.`),
        });
    };

    // Only the other system knows them, so ask once when this appears...
    // oxlint-disable-next-line react-hooks/exhaustive-deps
    useEffect(load, [path]);

    if (problem) {
        return (
            <div className="grid justify-items-start gap-2">
                <p role="alert" className="text-sm text-destructive">
                    {problem}
                </p>
                <Button type="button" variant="outline" size="sm" onClick={load}>
                    Try again
                </Button>
            </div>
        );
    }

    if (!channels) {
        return null;
    }

    return (
        <fieldset className="grid gap-3">
            <legend className="mb-3 text-sm font-medium">Which sales channels do products go in?</legend>
            {channels.map((channel) => (
                <CheckField
                    key={channel.id}
                    label={channel.name}
                    checked={chosen.includes(channel.id)}
                    onChange={(on) =>
                        onChange(on ? [...chosen, channel.id] : chosen.filter((other) => other !== channel.id))
                    }
                />
            ))}
            {!channels.some((channel) => chosen.includes(channel.id)) && (
                <Notice>
                    Choose at least one, or shoppers won&apos;t see new products until someone adds them to a sales
                    channel in {name}.
                </Notice>
            )}
        </fieldset>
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
