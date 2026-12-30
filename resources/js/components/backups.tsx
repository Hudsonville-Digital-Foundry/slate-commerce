import { router, useForm, useHttp, usePage } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useEffect, useState } from 'react';

import { Confirm, EditDialog, Notice, ToneBadge } from '@/components/admin';
import {
    type BucketData,
    BucketFields,
    type Service,
    serviceOf,
    services,
    settingsFor,
} from '@/components/bucket-fields';
import { CopyAddress } from '@/components/copy-address';
import { CheckField, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { here } from '@/lib/reports';
import { formatBytes } from '@/lib/units';

const guide = 'https://slate.hudsonvilledigital.com/docs/backups/';

interface Plan {
    enabled: boolean;
    every_hours: number;
    hour: number;
    /** Empty until someone saves the plan. */
    time_zone: string;
    keep: number;
    next_at: string | null;
}

interface Place extends BucketData {
    id: number;
    folder: string;
    /** How many copies stay there, or null when Slate deletes none. */
    keep: number | null;
    /** Whether copies there only open with the recovery key. */
    encrypted: boolean;
}

interface Copy {
    place_id: number;
    status: 'running' | 'done' | 'failed' | 'deleted';
    sent: number;
    problem: string;
}

interface Backup {
    id: number;
    name: string;
    size: number;
    made_at: string;
    on_server: boolean;
    copies: Copy[];
}

export interface BackupProps {
    /** Whether deploy/slate looks after this installation. */
    installed: boolean;
    /** Whether the server does what owners ask for in the admin. */
    listens: boolean;
    plan: Plan;
    places: Place[];
    backups: Backup[];
    state: {
        backup: {
            state: 'waiting' | 'saving' | 'copying' | 'done' | 'failed';
            message: string;
            stuck: boolean;
        } | null;
        trouble: string;
        safe: boolean;
        /** Whether copies are encrypted, and nobody has said yet that they keep the key. */
        unsaved: boolean;
    };
}

const labelOf = ({ name, folder }: Place) => (folder ? `${name}/${folder}` : name);

const serviceName = (place: Place) => services.find(([id]) => id === serviceOf(place))?.[1] ?? '';

const moment = (at: string) => new Date(at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });

const hourName = (hour: number) =>
    new Date(2026, 0, 1, hour).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' });

/** Everything about backups, on their own page and in the setup. */
export function BackupSettings(props: BackupProps) {
    const { installed, listens, state } = props;

    if (!installed) {
        return (
            <Notice tone="info">
                <span>
                    Slate wasn&rsquo;t installed with its own installer here, so it can&rsquo;t make backups for you.{' '}
                    <a href={guide} target="_blank" rel="noreferrer">
                        See what to back up yourself
                    </a>
                </span>
            </Notice>
        );
    }

    return (
        <>
            {state.trouble && (
                <Notice tone="danger">
                    <span className="min-w-0 break-words">{state.trouble}</span>
                </Notice>
            )}
            {!listens && !props.plan.enabled && (
                <Notice>
                    <span>
                        Your server doesn&rsquo;t take requests from the admin yet. Run{' '}
                        <code>./slate admin-updates on</code> once in Slate&rsquo;s folder on the server, and this page
                        does the rest.
                    </span>
                </Notice>
            )}
            <Latest {...props} />
            <PlanForm key={props.plan.next_at} plan={props.plan} />
            <Places places={props.places} />
            {props.places.some(({ encrypted }) => encrypted) && <RecoveryKey unsaved={state.unsaved} />}
        </>
    );
}

function Latest({ listens, places, backups, state }: BackupProps) {
    const { errors } = usePage().props;
    const [asking, setAsking] = useState(false);
    const running = state.backup;
    const busy = !!running && ['waiting', 'saving', 'copying'].includes(running.state) && !running.stuck;
    const last = backups[0];

    useEffect(() => {
        if (!busy) {
            return;
        }
        const timer = setInterval(() => router.reload({ only: ['state', 'backups', 'steps'] }), 3000);

        return () => clearInterval(timer);
    }, [busy]);

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{busy ? 'A backup is on its way' : last ? 'Your last backup' : 'No backups yet'}</h2>
                </CardTitle>
                {listens && !busy && (
                    <CardAction>
                        <Button
                            variant="outline"
                            size="sm"
                            disabled={asking}
                            onClick={() =>
                                router.post(
                                    '/admin/backups',
                                    {},
                                    {
                                        preserveScroll: true,
                                        onStart: () => setAsking(true),
                                        onFinish: () => setAsking(false),
                                    },
                                )
                            }
                        >
                            Back up now
                        </Button>
                    </CardAction>
                )}
            </CardHeader>
            <CardContent className="grid gap-2 text-sm" aria-live="polite">
                {errors.backup && <Notice tone="danger">{errors.backup}</Notice>}
                {busy && <p>{progress(running.state, last, places)}</p>}
                {!busy && last && (
                    <p>
                        {moment(last.made_at)}, {formatBytes(last.size)}. <Whereabouts backup={last} places={places} />
                    </p>
                )}
                {!busy && !last && (
                    <p className="text-muted-foreground">
                        A backup is one file with your whole store in it: products, orders, customers, images on this
                        server, and settings. Your store stays open while Slate makes it.
                    </p>
                )}
                {busy && <p className="text-muted-foreground">Your store stays open, and you can leave this page.</p>}
            </CardContent>
        </Card>
    );
}

function progress(state: string, last: Backup | undefined, places: Place[]) {
    if (state === 'waiting') {
        return 'Waiting for the server, which can take a minute.';
    }
    if (state === 'saving') {
        return 'The server is putting everything in one file.';
    }

    const copy = last?.copies.find(({ status }) => status === 'running');
    const place = places.find(({ id }) => id === copy?.place_id);
    if (!last || !copy || !place) {
        return 'Copying it to its other places.';
    }

    return `Copying it to ${labelOf(place)}: ${formatBytes(copy.sent)} of ${formatBytes(last.size)} so far.`;
}

function Whereabouts({ backup, places }: { backup: Backup; places: Place[] }) {
    const there = places.filter(({ id }) =>
        backup.copies.some((copy) => copy.place_id === id && copy.status === 'done'),
    );
    const where = [...(backup.on_server ? ['on this server'] : []), ...there.map((place) => `in ${labelOf(place)}`)];

    if (where.length === 0) {
        return 'It’s not kept anywhere anymore.';
    }

    return `It’s ${new Intl.ListFormat('en', { type: 'conjunction' }).format(where)}.`;
}

function PlanForm({ plan }: { plan: Plan }) {
    const form = useForm({
        enabled: plan.time_zone === '' || plan.enabled,
        every_hours: plan.every_hours,
        hour: plan.hour,
        time_zone: plan.time_zone || here(),
        keep: String(plan.keep),
    });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((values) => ({ ...values, keep: Number(values.keep) }));
        form.put('/admin/backups/plan', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>When</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    {plan.enabled && plan.next_at
                        ? `The next one is on ${moment(plan.next_at)}.`
                        : 'If you ever restore one, you lose what happened after it. So busy shops make them more often.'}
                </p>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-xl gap-4">
                    <CheckField
                        label="Make backups by itself"
                        checked={data.enabled}
                        onChange={(enabled) => form.setData('enabled', enabled)}
                    />
                    {data.enabled && (
                        <div className="grid gap-4 sm:grid-cols-2">
                            <SelectField
                                label="How often"
                                value={String(data.every_hours)}
                                error={errors.every_hours}
                                options={[
                                    ['24', 'Every day'],
                                    ['12', 'Twice a day'],
                                    ['6', 'Every 6 hours'],
                                    ['3', 'Every 3 hours'],
                                ]}
                                onChange={(hours) => form.setData('every_hours', Number(hours))}
                            />
                            <SelectField
                                label={data.every_hours === 24 ? 'At' : 'Counting from'}
                                help={`In the time zone ${data.time_zone.replaceAll('_', ' ')}`}
                                value={String(data.hour)}
                                error={errors.hour ?? errors.time_zone}
                                options={Array.from({ length: 24 }, (_, hour): [string, string] => [
                                    String(hour),
                                    hourName(hour),
                                ])}
                                onChange={(hour) => form.setData('hour', Number(hour))}
                            />
                        </div>
                    )}
                    <TextField
                        label="How many stay on this server"
                        help="Older ones are deleted. Each takes about as much room as your whole store."
                        type="number"
                        min={1}
                        max={90}
                        required
                        className="max-w-56"
                        value={data.keep}
                        error={errors.keep}
                        onChange={(keep) => form.setData('keep', keep)}
                    />
                    <Button disabled={form.processing} className="w-fit">
                        Save
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

function Places({ places }: { places: Place[] }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Copies somewhere else</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    If you lose the server, you lose the backups on it too. Slate can copy each one to a storage bucket
                    in another building, or to several.{' '}
                    <a
                        href={`${guide}#a-copy-somewhere-else`}
                        target="_blank"
                        rel="noreferrer"
                        className="font-medium text-foreground underline underline-offset-4"
                    >
                        How to set one up
                    </a>
                </p>
            </CardHeader>
            <CardContent className="grid gap-4">
                {places.length > 0 && (
                    <ul className="divide-y">
                        {places.map((place) => (
                            <li key={place.id} className="flex flex-wrap items-center gap-2 py-3 first:pt-0 last:pb-0">
                                <div className="mr-auto min-w-0 text-sm">
                                    <p className="break-words font-medium">{labelOf(place)}</p>
                                    <p className="text-muted-foreground">
                                        {sentence(serviceName(place))}.{' '}
                                        {place.encrypted ? 'Encrypted.' : 'Not encrypted.'}{' '}
                                        {place.keep === null
                                            ? 'Slate never deletes copies there.'
                                            : place.keep === 1
                                              ? 'Only the newest one stays.'
                                              : `The newest ${place.keep} stay.`}
                                    </p>
                                </div>
                                <PlaceDialog
                                    title={`Change ${labelOf(place)}`}
                                    place={place}
                                    trigger={
                                        <Button variant="outline" size="sm">
                                            Edit
                                        </Button>
                                    }
                                />
                                <Confirm
                                    label="Remove"
                                    question={`Stop copying backups to ${labelOf(place)}? The ones that are there stay.`}
                                    href={`/admin/backups/places/${place.id}`}
                                />
                            </li>
                        ))}
                    </ul>
                )}
                <PlaceDialog
                    title="Add a place for copies"
                    trigger={
                        <Button variant={places.length > 0 ? 'outline' : 'default'} className="w-fit">
                            {places.length > 0 ? 'Add another place' : 'Add a place'}
                        </Button>
                    }
                />
            </CardContent>
        </Card>
    );
}

const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

function PlaceDialog({ title, trigger, place }: { title: string; trigger: ReactNode; place?: Place }) {
    return (
        <EditDialog title={title} trigger={trigger}>
            {(close) => <PlaceForm place={place} close={close} />}
        </EditDialog>
    );
}

function PlaceForm({ place, close }: { place?: Place; close: () => void }) {
    const { errors: pageErrors } = usePage().props;
    const [service, setService] = useState<Service>(place ? serviceOf(place) : 'r2');
    const form = useForm({
        name: place?.name ?? '',
        endpoint: place?.endpoint ?? '',
        region: place?.region ?? '',
        path_style: place?.path_style ?? false,
        access_key: place?.access_key ?? '',
        secret_key: '',
        folder: place?.folder ?? '',
        encrypted: place?.encrypted ?? true,
        makes_room: place ? place.keep !== null : false,
        keep: String(place?.keep ?? 30),
    });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ makes_room, keep, ...values }) => ({
            ...settingsFor(service, values),
            keep: makes_room ? Number(keep) : null,
        }));
        const options = { preserveScroll: true, onSuccess: close };

        if (place) {
            form.put(`/admin/backups/places/${place.id}`, options);
        } else {
            form.post('/admin/backups/places', options);
        }
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <p className="text-sm text-muted-foreground">
                A backup has your customers&rsquo; details and your keys in it, so use a private bucket that nobody else
                can open.
            </p>
            {pageErrors.place && <Notice tone="danger">{pageErrors.place}</Notice>}
            <SelectField
                label="Service"
                value={service}
                options={services.map(([id, name]): [string, string] => [id, sentence(name)])}
                onChange={(value) => setService(value as Service)}
            />
            <BucketFields
                service={service}
                data={data}
                errors={errors}
                hasSecretKey={!!place?.access_key}
                keyHelp={
                    data.makes_room
                        ? 'It needs to write and delete files in this bucket.'
                        : 'It only needs to write files in this bucket.'
                }
                onChange={(change) => form.setData({ ...data, ...change })}
            >
                <TextField
                    label="Folder"
                    help="If you'd like them in one. It doesn't have to exist yet."
                    placeholder="backups"
                    value={data.folder}
                    error={errors.folder}
                    onChange={(folder) => form.setData('folder', folder)}
                />
            </BucketFields>
            <CheckField
                label="Encrypt the copies"
                help={
                    data.encrypted
                        ? 'Slate makes a recovery key for you, and nobody can read a copy without it. Keep that key safe, because you need it too.'
                        : 'Whoever gets hold of a copy can read all of it, including your customers’ details.'
                }
                checked={data.encrypted}
                onChange={(encrypted) => form.setData('encrypted', encrypted)}
            />
            <CheckField
                label="Delete old copies there"
                help="Without this, a key that can only add files will do. Someone who breaks into your server can't delete your backups then."
                checked={data.makes_room}
                onChange={(makes_room) => form.setData('makes_room', makes_room)}
            />
            {data.makes_room && (
                <TextField
                    label="How many stay there"
                    type="number"
                    min={1}
                    max={1000}
                    required
                    className="max-w-56"
                    value={data.keep}
                    error={errors.keep}
                    onChange={(keep) => form.setData('keep', keep)}
                />
            )}
            <Button disabled={form.processing} className="w-fit">
                {form.processing ? 'Trying it…' : 'Try it and save'}
            </Button>
        </form>
    );
}

function RecoveryKey({ unsaved }: { unsaved: boolean }) {
    const [key, setKey] = useState('');
    const [saving, setSaving] = useState(false);
    const asked = useHttp<Record<string, never>, { key: string }>({});

    const save = () =>
        router.put(
            '/admin/backups/key',
            {},
            {
                preserveScroll: true,
                onStart: () => setSaving(true),
                onSuccess: () => setKey(''),
                onFinish: () => setSaving(false),
            },
        );

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Your recovery key</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    It opens your encrypted copies. Keep it in your password manager, or print it and put it somewhere
                    safe, but not on this server.
                </p>
            </CardHeader>
            <CardContent className="grid gap-4">
                {unsaved && (
                    <Notice>
                        You haven&rsquo;t saved it yet. If this server breaks and you don&rsquo;t have the key, nobody
                        can open your copies, and that includes us.
                    </Notice>
                )}
                {key ? (
                    <>
                        <CopyAddress label="Recovery key" address={key} />
                        <div className="flex flex-wrap gap-2">
                            {unsaved && (
                                <Button disabled={saving} onClick={save}>
                                    I&rsquo;ve saved it
                                </Button>
                            )}
                            <Button variant="outline" onClick={() => setKey('')}>
                                Hide it
                            </Button>
                        </div>
                    </>
                ) : (
                    <Button
                        variant={unsaved ? 'default' : 'outline'}
                        className="w-fit"
                        disabled={asked.processing}
                        onClick={() =>
                            void asked.get('/admin/backups/key', { onSuccess: (answer) => setKey(answer.key) })
                        }
                    >
                        Show the key
                    </Button>
                )}
            </CardContent>
        </Card>
    );
}

const tones = { running: 'waiting', done: 'good', failed: 'bad', deleted: 'quiet' } as const;
const words = { running: 'Copying', done: 'Copied', failed: 'Failed', deleted: 'Deleted' };

export function BackupHistory({ backups, places, state }: Pick<BackupProps, 'backups' | 'places' | 'state'>) {
    if (backups.length === 0) {
        return null;
    }

    // A copy that was cut off never gets to say so...
    const over = state.backup?.state !== 'copying' || state.backup.stuck;
    const statusOf = ({ status }: Copy) => (status === 'running' && over ? 'failed' : status);

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Recent backups</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    To restore one, run <code>./slate restore</code> on the server.{' '}
                    <a
                        href="https://slate.hudsonvilledigital.com/docs/updating/#restoring"
                        target="_blank"
                        rel="noreferrer"
                        className="font-medium text-foreground underline underline-offset-4"
                    >
                        How that works
                    </a>
                </p>
            </CardHeader>
            <CardContent>
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Backup</TableHead>
                            <TableHead>Size</TableHead>
                            <TableHead>On this server</TableHead>
                            {places.map((place) => (
                                <TableHead key={place.id}>{labelOf(place)}</TableHead>
                            ))}
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {backups.map((backup) => (
                            <TableRow key={backup.id}>
                                <TableCell className="whitespace-normal">
                                    <span className="font-medium">{moment(backup.made_at)}</span>
                                    <span className="block break-all text-muted-foreground">{backup.name}</span>
                                </TableCell>
                                <TableCell className="tabular-nums">{formatBytes(backup.size)}</TableCell>
                                <TableCell>{backup.on_server ? 'Yes' : 'Deleted'}</TableCell>
                                {places.map((place) => {
                                    const copy = backup.copies.find(({ place_id }) => place_id === place.id);

                                    return (
                                        <TableCell key={place.id} className="whitespace-normal">
                                            {copy ? (
                                                <>
                                                    <ToneBadge tone={tones[statusOf(copy)]}>
                                                        {words[statusOf(copy)]}
                                                    </ToneBadge>
                                                    {copy.problem && (
                                                        <span className="mt-1 block max-w-xs break-words text-xs text-muted-foreground">
                                                            {copy.problem}
                                                        </span>
                                                    )}
                                                </>
                                            ) : (
                                                'No'
                                            )}
                                        </TableCell>
                                    );
                                })}
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </CardContent>
        </Card>
    );
}
