import { router, usePage } from '@inertiajs/react';
import { type ReactNode, useEffect, useState } from 'react';

import { EditDialog, Notice, PageHeader } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatDate } from '@/lib/money';

const guide = 'https://slate.hudsonvilledigital.com/docs/updating/';

interface Progress {
    state: 'waiting' | 'downloading' | 'saving' | 'starting' | 'undoing' | 'done' | 'failed';
    from: string;
    to: string;
    message: string;
    /** Whether it takes longer than it can. */
    stuck: boolean;
}

interface Props {
    /** Empty when this isn't a released version. */
    version: string;
    newer: { tag_name: string; html_url: string; published_at: string } | null;
    /** Whether the store has to close to install it. */
    closes: boolean;
    looked_at: string | null;
    server: {
        installed: boolean;
        listens: boolean;
        automatic: boolean;
        /** The version that ./slate rollback goes back to, or empty. */
        previous: string;
        update: Progress | null;
    };
}

const steps: Partial<Record<Progress['state'], string>> = {
    waiting: 'Waiting for the server, which can take a minute',
    downloading: 'Downloading the new version',
    saving: 'Making a backup',
    starting: 'Starting the new version',
    undoing: 'The new version didn’t work, so the old one is being put back',
};

export default function Updates({ version, newer, closes, looked_at, server }: Props) {
    const { errors } = usePage().props;
    const [looking, setLooking] = useState(false);
    const { update } = server;
    const busy = update !== null && update.state in steps && !update.stuck;

    return (
        <>
            <PageHeader
                title="Updates"
                description={
                    version
                        ? `You have Slate ${version}.`
                        : 'This copy of Slate doesn’t come from a release, so it can’t tell which version it is.'
                }
            >
                {version && !busy && (
                    <Button
                        variant="outline"
                        disabled={looking}
                        onClick={() =>
                            router.post(
                                '/admin/updates/looks',
                                {},
                                { onStart: () => setLooking(true), onFinish: () => setLooking(false) },
                            )
                        }
                    >
                        {looking ? 'Looking…' : 'Look for a new version'}
                    </Button>
                )}
            </PageHeader>
            {(errors.update || errors.look) && <Notice tone="danger">{errors.update ?? errors.look}</Notice>}
            {update && busy && <Following key={update.to} started={update} />}
            {update && !busy && <Result update={update} version={version} previous={server.previous} />}
            {version && !busy && (
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>{newer ? `Slate ${newer.tag_name} is out` : 'New versions'}</h2>
                        </CardTitle>
                        {newer && (
                            <p className="text-sm text-muted-foreground">
                                Published {formatDate(newer.published_at)}.{' '}
                                <a
                                    href={newer.html_url}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="font-medium text-foreground underline underline-offset-4"
                                >
                                    See what changed
                                </a>
                            </p>
                        )}
                    </CardHeader>
                    <CardContent className="grid max-w-2xl gap-4 text-sm">
                        {newer ? (
                            <>
                                <Consequences closes={closes} />
                                <Install version={newer.tag_name} closes={closes} server={server} />
                            </>
                        ) : (
                            <p>
                                {looked_at
                                    ? `You had the newest version on ${formatDate(looked_at)}. Slate looks for a new one every day.`
                                    : 'Slate hasn’t looked for new versions yet.'}
                            </p>
                        )}
                    </CardContent>
                </Card>
            )}
            {server.listens && !busy && <Automatic on={server.automatic} testVersion={version.includes('-')} />}
        </>
    );
}

function Consequences({ closes }: { closes: boolean }) {
    const { stores = [] } = usePage().props;
    const store = stores.length > 1 ? 'Your stores' : 'Your store';

    return closes ? (
        <ul className="list-disc space-y-1 pl-5">
            <li>
                {store} and this admin will <strong className="font-semibold">close for a few minutes</strong>. Visitors
                see a page that says you&rsquo;re back in a moment, so pick a quiet time.
            </li>
            <li>
                You <strong className="font-semibold">can&rsquo;t go back</strong> afterwards, except by restoring a
                backup, which loses what came after it.
            </li>
            <li>Slate makes a backup first. If the new version doesn&rsquo;t start, it puts this one back.</li>
        </ul>
    ) : (
        <ul className="list-disc space-y-1 pl-5">
            <li>{store} will stay open.</li>
            <li>Slate makes a backup first. If the new version doesn&rsquo;t start, this one keeps running.</li>
            <li>
                If you don&rsquo;t like it, <Command>./slate rollback</Command> on the server goes back and keeps your
                orders.
            </li>
        </ul>
    );
}

function Install({ version, closes, server }: { version: string; closes: boolean; server: Props['server'] }) {
    if (!server.installed) {
        return (
            <p>
                Slate wasn&rsquo;t installed with its own installer here, so{' '}
                <a href={guide} target="_blank" rel="noreferrer" className="font-medium underline underline-offset-4">
                    update it the way you installed it
                </a>
                .
            </p>
        );
    }

    if (!server.listens) {
        return (
            <p>
                To install it, run <Command>{`./slate update ${version}`}</Command> in Slate&rsquo;s folder on the
                server. To do it from this page in the future, run <Command>./slate admin-updates on</Command> there
                once.
            </p>
        );
    }

    return (
        <EditDialog
            title={closes ? `Close the store and install ${version}?` : `Install ${version}?`}
            trigger={<Button className="w-fit">Install {version}</Button>}
        >
            {(close) => (
                <div className="grid gap-4 text-sm">
                    <Consequences closes={closes} />
                    <div className="flex flex-wrap justify-end gap-2">
                        <Button type="button" variant="outline" onClick={close}>
                            Not now
                        </Button>
                        <Button
                            type="button"
                            onClick={() => router.post('/admin/updates', { version }, { onFinish: close })}
                        >
                            {closes ? 'Close and install' : 'Install'}
                        </Button>
                    </div>
                </div>
            )}
        </EditDialog>
    );
}

/** Follows an update. The page itself can't load while the store is closed, so this asks and waits. */
function Following({ started }: { started: Progress }) {
    const [update, setUpdate] = useState(started);
    const [closed, setClosed] = useState(false);

    useEffect(() => {
        let stopped = false;
        let timer = 0;

        const ask = async () => {
            try {
                const response = await fetch('/admin/updates/progress', {
                    headers: { Accept: 'application/json' },
                    cache: 'no-store',
                });
                if (!response.ok) {
                    throw new Error(String(response.status));
                }

                const { update: latest } = (await response.json()) as { update: Progress | null };
                if (stopped) {
                    return;
                }
                if (!latest || latest.stuck || !(latest.state in steps)) {
                    // The new version has pages of its own...
                    window.location.reload();

                    return;
                }
                setClosed(false);
                setUpdate(latest);
            } catch {
                setClosed(true);
            }

            if (!stopped) {
                timer = window.setTimeout(ask, 3000);
            }
        };

        timer = window.setTimeout(ask, 3000);

        return () => {
            stopped = true;
            window.clearTimeout(timer);
        };
    }, []);

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Installing Slate {update.to}</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid max-w-2xl gap-2 text-sm">
                <p role="status" className="flex items-center gap-2 font-medium">
                    <span className="size-2 shrink-0 animate-pulse rounded-full bg-brand-strong" aria-hidden />
                    {closed ? 'The store is closed while the server makes a backup and starts it' : steps[update.state]}
                </p>
                <p className="text-muted-foreground">
                    You can leave this page. If you stay, it shows the new version by itself.
                </p>
            </CardContent>
        </Card>
    );
}

function Result({ update, version, previous }: { update: Progress; version: string; previous: string }) {
    if (update.stuck) {
        return (
            <Notice tone="danger">
                {update.state === 'waiting' ? (
                    <>
                        The server hasn&rsquo;t started the update to {update.to}. Check that cron is running there, or
                        run <Command>{`./slate update ${update.to}`}</Command> yourself.
                    </>
                ) : (
                    <>
                        The update to {update.to} seems to have stopped halfway. Look at{' '}
                        <Command>./slate status</Command> and at <Command>updates.log</Command> on the server.
                    </>
                )}
            </Notice>
        );
    }

    if (update.state === 'failed') {
        return (
            <Notice tone="danger">
                {update.message} <Command>updates.log</Command> on the server says more.
            </Notice>
        );
    }

    // Someone may have changed the version in another way since...
    if (update.to !== version) {
        return null;
    }

    return (
        <Notice tone="info">
            The last update, from {update.from} to {update.to}, worked.{' '}
            {previous && (
                <>
                    To go back, run <Command>./slate rollback</Command> on the server.
                </>
            )}
        </Notice>
    );
}

function Automatic({ on, testVersion }: { on: boolean; testVersion: boolean }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Automatic updates are {on ? 'on' : 'off'}</h2>
                </CardTitle>
                <CardAction>
                    <Button
                        variant="outline"
                        size="sm"
                        onClick={() => router.put('/admin/updates', { automatic: !on }, { preserveScroll: true })}
                    >
                        Turn {on ? 'off' : 'on'}
                    </Button>
                </CardAction>
            </CardHeader>
            <CardContent className="grid max-w-2xl gap-2 text-sm">
                <p>
                    When they&rsquo;re on, the server installs new versions between 3 and 4 at night on its own clock,
                    but only those that keep your store open. It leaves the others to you.
                </p>
                {testVersion && (
                    <p className="text-muted-foreground">
                        You have a test version, and updating one always closes the store. So nothing is installed by
                        itself until you have a version without &ldquo;beta&rdquo; in its name.
                    </p>
                )}
            </CardContent>
        </Card>
    );
}

function Command({ children }: { children: ReactNode }) {
    return <code className="rounded bg-muted px-1 py-0.5 text-xs">{children}</code>;
}
