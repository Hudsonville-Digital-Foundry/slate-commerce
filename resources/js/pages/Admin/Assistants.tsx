import { useForm, usePage } from '@inertiajs/react';
import { Bot } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, PageHeader } from '@/components/admin';
import { AssistantReach } from '@/components/assistant-reach';
import { CopyAddress } from '@/components/copy-address';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatDate } from '@/lib/money';

interface Props {
    connections: {
        id: number;
        name: string;
        can_change: boolean;
        last_used_at: string | null;
        person: string;
        mine: boolean;
    }[];
    address: string;
}

export default function Assistants({ connections, address }: Props) {
    return (
        <>
            <PageHeader
                title="AI assistants"
                description="Let Claude or another assistant look things up in your store and do the chores you ask it to."
            />
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Connect an assistant</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="grid gap-4 text-sm">
                    <p className="max-w-prose">
                        Add this address to your assistant. In Claude, that&rsquo;s under Customize, then Connectors,
                        then Add custom connector. It sends you back here to say yes, and then you can ask it something
                        like &ldquo;What sold best last week?&rdquo;
                    </p>
                    <CopyAddress label="Your store’s address for assistants" address={address} />
                    <p className="max-w-prose text-muted-foreground">
                        An assistant works in your name. It never gets further than you do, and what you show it goes to
                        the company that runs it.
                    </p>
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Connected assistants</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="grid gap-4 text-sm">
                    {connections.length === 0 ? (
                        <Empty icon={Bot} title="Nothing's connected yet">
                            Assistants show up here once you&rsquo;ve said yes to them.
                        </Empty>
                    ) : (
                        <ul className="divide-y">
                            {connections.map((connection) => (
                                <li key={connection.id} className="flex items-center justify-between gap-4 py-2">
                                    <div className="min-w-0">
                                        <p className="font-medium break-words">
                                            {connection.name}
                                            {!connection.mine && (
                                                <span className="font-normal text-muted-foreground">
                                                    {' '}
                                                    for {connection.person}
                                                </span>
                                            )}
                                        </p>
                                        <p className="text-muted-foreground">
                                            {connection.can_change
                                                ? 'Looks things up and makes changes.'
                                                : 'Only looks things up.'}{' '}
                                            {connection.last_used_at
                                                ? `Last used ${formatDate(connection.last_used_at)}`
                                                : 'Never used'}
                                        </p>
                                    </div>
                                    <Confirm
                                        label="Disconnect"
                                        question={`Disconnect ${connection.name}? It can't reach your store anymore after this.`}
                                        href={`/admin/assistants/${connection.id}`}
                                    />
                                </li>
                            ))}
                        </ul>
                    )}
                    <div className="grid gap-2 border-t pt-4">
                        <p className="max-w-prose text-muted-foreground">
                            Does your assistant ask for a token instead of sending you here to sign in? Make one for it.
                        </p>
                        <EditDialog
                            title="Make a token"
                            trigger={
                                <Button variant="outline" size="sm" className="w-fit">
                                    Make a token
                                </Button>
                            }
                        >
                            {(close) => <TokenForm close={close} />}
                        </EditDialog>
                    </div>
                </CardContent>
            </Card>
        </>
    );
}

function TokenForm({ close }: { close: () => void }) {
    const form = useForm({ name: '', can_change: false });
    const { secret } = usePage().flash;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/assistants');
    };

    if (form.wasSuccessful && secret) {
        return (
            <div className="grid gap-4 text-sm">
                <p>Paste this into your assistant now, because Slate only shows it once.</p>
                <CopyAddress label="Token" address={secret} />
                <Button onClick={close}>Done</Button>
            </div>
        );
    }

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                help="What will use this token, so you know which one to disconnect later."
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <AssistantReach
                canChange={form.data.can_change}
                onChange={(canChange) => form.setData('can_change', canChange)}
            />
            <Button disabled={form.processing}>Make the token</Button>
        </form>
    );
}
