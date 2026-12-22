import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, PageHeader } from '@/components/admin';
import { CheckField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatDate } from '@/lib/money';

interface Props {
    keys: { id: number; name: string; prefix: string; scopes: string[]; last_used_at: string | null }[];
    endpoints: { id: number; url: string; topics: string[] }[];
    failures: {
        id: number;
        topic: string;
        subscriber: string;
        status: string;
        attempts: number;
        last_error: string;
        next_attempt_at: string;
    }[];
    scopes: string[];
    topics: string[];
}

export default function Integrations({ keys, endpoints, failures, scopes, topics }: Props) {
    return (
        <>
            <PageHeader title="API and webhooks" />
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>API keys</h2>
                    </CardTitle>
                    <p className="text-sm text-muted-foreground">
                        Other software uses these with the{' '}
                        <a href="/api/openapi/admin.yaml" className="underline">
                            admin API
                        </a>
                        .
                    </p>
                </CardHeader>
                <CardContent className="grid gap-4 text-sm">
                    <ul className="divide-y">
                        {keys.map((key) => (
                            <li key={key.id} className="flex items-center justify-between gap-4 py-2">
                                <div>
                                    <p className="font-medium">
                                        {key.name} <code className="text-muted-foreground">{key.prefix}…</code>
                                    </p>
                                    <p className="text-muted-foreground">
                                        {key.scopes.join(', ')}.{' '}
                                        {key.last_used_at ? `Last used ${formatDate(key.last_used_at)}` : 'Never used'}
                                    </p>
                                </div>
                                <Confirm
                                    label="Delete"
                                    question={`Delete ${key.name}? Software that uses it stops working.`}
                                    href={`/admin/integrations/keys/${key.id}`}
                                />
                            </li>
                        ))}
                    </ul>
                    <EditDialog
                        title="Add API key"
                        trigger={
                            <Button variant="outline" size="sm" className="w-fit">
                                Add API key
                            </Button>
                        }
                    >
                        {(close) => <KeyForm scopes={scopes} close={close} />}
                    </EditDialog>
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Webhooks</h2>
                    </CardTitle>
                    <p className="text-sm text-muted-foreground">
                        Slate sends events to these addresses as they happen.
                    </p>
                </CardHeader>
                <CardContent className="grid gap-4 text-sm">
                    <ul className="divide-y">
                        {endpoints.map((endpoint) => (
                            <li key={endpoint.id} className="flex items-center justify-between gap-4 py-2">
                                <div className="min-w-0">
                                    <p className="font-medium break-all">{endpoint.url}</p>
                                    <p className="text-muted-foreground">{endpoint.topics.join(', ')}</p>
                                </div>
                                <Confirm
                                    label="Delete"
                                    question="Delete this webhook?"
                                    href={`/admin/integrations/endpoints/${endpoint.id}`}
                                />
                            </li>
                        ))}
                    </ul>
                    <EditDialog
                        title="Add webhook"
                        trigger={
                            <Button variant="outline" size="sm" className="w-fit">
                                Add webhook
                            </Button>
                        }
                    >
                        {(close) => <EndpointForm topics={topics} close={close} />}
                    </EditDialog>
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Events that haven't arrived</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="text-sm">
                    {failures.length === 0 ? (
                        <Empty>Everything has been delivered.</Empty>
                    ) : (
                        <ul className="divide-y">
                            {failures.map((failure) => (
                                <li key={failure.id} className="flex items-center justify-between gap-4 py-2">
                                    <div className="min-w-0">
                                        <p className="font-medium">
                                            {failure.topic} to {failure.subscriber}
                                        </p>
                                        <p className="break-words text-muted-foreground">
                                            {failure.last_error}.{' '}
                                            {failure.status === 'failed'
                                                ? `Gave up after ${failure.attempts} attempts.`
                                                : `Next attempt ${formatDate(failure.next_attempt_at)}.`}
                                        </p>
                                    </div>
                                    <Button
                                        variant="outline"
                                        size="sm"
                                        onClick={() =>
                                            router.post(`/admin/integrations/deliveries/${failure.id}/retry`)
                                        }
                                    >
                                        Try now
                                    </Button>
                                </li>
                            ))}
                        </ul>
                    )}
                </CardContent>
            </Card>
        </>
    );
}

interface ChoicesProps {
    legend: string;
    choices: string[];
    chosen: string[];
    error?: string;
    onChange: (chosen: string[]) => void;
}

function Choices({ legend, choices, chosen, error, onChange }: ChoicesProps) {
    return (
        <fieldset className="grid gap-3 rounded-md border p-4 sm:grid-cols-2">
            <legend className="px-1 text-sm font-medium">{legend}</legend>
            {choices.map((choice) => (
                <CheckField
                    key={choice}
                    label={choice}
                    checked={chosen.includes(choice)}
                    onChange={(checked) => onChange(checked ? [...chosen, choice] : chosen.filter((c) => c !== choice))}
                />
            ))}
            {error && <p className="text-sm text-destructive sm:col-span-2">{error}</p>}
        </fieldset>
    );
}

function KeyForm({ scopes, close }: { scopes: string[]; close: () => void }) {
    const form = useForm({ name: '', scopes: [] as string[] });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/integrations/keys', { onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                help="What will use this key."
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <Choices
                legend="What it may do"
                choices={scopes}
                chosen={form.data.scopes}
                error={form.errors.scopes}
                onChange={(chosen) => form.setData('scopes', chosen)}
            />
            <Button disabled={form.processing}>Create key</Button>
        </form>
    );
}

function EndpointForm({ topics, close }: { topics: string[]; close: () => void }) {
    const form = useForm({ url: '', topics: [] as string[] });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/integrations/endpoints', { onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Address"
                type="url"
                placeholder="https://"
                required
                value={form.data.url}
                error={form.errors.url}
                onChange={(url) => form.setData('url', url)}
            />
            <Choices
                legend="Events"
                choices={topics}
                chosen={form.data.topics}
                error={form.errors.topics}
                onChange={(chosen) => form.setData('topics', chosen)}
            />
            <Button disabled={form.processing}>Create webhook</Button>
        </form>
    );
}
