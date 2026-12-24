import { Link, useForm } from '@inertiajs/react';
import { ChevronRight } from 'lucide-react';
import type { FormEvent } from 'react';

import { PageHeader, Status } from '@/components/admin';
import { CheckField, TextAreaField, TextField } from '@/components/field';
import { OnlyLogged, ResultCards } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { type Flow, flowDescriptions, flowNames, type Results, total } from '@/lib/marketing';

interface Settings {
    postal_address: string;
    reply_to: string;
    ask_at_checkout: boolean;
    consent_text: string;
}

interface Props {
    flows: (Flow & { results: Results[] })[];
    settings: Settings;
    subscribers: number;
    only_logged: boolean;
}

export default function Index({ flows, settings, subscribers, only_logged: onlyLogged }: Props) {
    return (
        <>
            <PageHeader title="Marketing" description="Emails that bring customers back." />
            {onlyLogged && <OnlyLogged />}
            <ResultCards results={total(flows.flatMap((flow) => flow.results))} />
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardHeader>
                        <CardTitle>Automatic emails</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-2">
                        {flows.map((flow) => (
                            <Link
                                key={flow.id}
                                href={`/admin/marketing/flows/${flow.id}`}
                                className="flex items-center gap-4 rounded-md border p-4 outline-none hover:bg-muted/50 focus-visible:ring-[3px] focus-visible:ring-ring/50"
                            >
                                <span className="min-w-0 flex-1">
                                    <span className="block font-medium">{flowNames[flow.kind] ?? flow.kind}</span>
                                    <span className="block text-sm text-muted-foreground">
                                        {flowDescriptions[flow.kind]}
                                    </span>
                                </span>
                                <Status value={flow.active ? 'on' : 'off'} />
                                <ChevronRight className="size-4 text-muted-foreground" aria-hidden />
                            </Link>
                        ))}
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>Subscribers</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-1">
                        <p className="text-2xl font-semibold tabular-nums">{subscribers.toLocaleString()}</p>
                        <p className="text-sm text-muted-foreground">
                            {subscribers === 1 ? 'customer has' : 'customers have'} agreed to marketing emails.
                        </p>
                    </CardContent>
                </Card>
            </div>
            <SettingsForm settings={settings} />
        </>
    );
}

function SettingsForm({ settings }: { settings: Settings }) {
    const form = useForm(settings);
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/marketing/settings', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>Settings</CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-xl gap-5">
                    <TextAreaField
                        label="Postal address"
                        help="Shown at the bottom of every marketing email. The law asks for it in the US and many other countries."
                        rows={3}
                        value={data.postal_address}
                        error={errors.postal_address}
                        onChange={(value) => form.setData('postal_address', value)}
                    />
                    <TextField
                        label="Replies go to"
                        help="Leave it empty to get them at the address that emails are sent from."
                        type="email"
                        value={data.reply_to}
                        error={errors.reply_to}
                        onChange={(value) => form.setData('reply_to', value)}
                    />
                    <CheckField
                        label="Ask at checkout"
                        help="Shows a box that shoppers can tick to get marketing emails. It is never ticked for them."
                        checked={data.ask_at_checkout}
                        onChange={(value) => form.setData('ask_at_checkout', value)}
                    />
                    {data.ask_at_checkout && (
                        <TextField
                            label="What the box says"
                            required
                            value={data.consent_text}
                            error={errors.consent_text}
                            onChange={(value) => form.setData('consent_text', value)}
                        />
                    )}
                    <Button className="w-fit" disabled={form.processing || !form.isDirty}>
                        Save
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}
