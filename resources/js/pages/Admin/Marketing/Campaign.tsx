import { router, useForm, useHttp } from '@inertiajs/react';
import { type FormEvent, useEffect, useRef, useState } from 'react';

import { Confirm, EditDialog, Notice, PageHeader, Status } from '@/components/admin';
import { Blocks } from '@/components/campaign-blocks';
import { SelectField, TextField } from '@/components/field';
import { OnlyLogged } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { Campaign as CampaignData, ProductChoice, Segment } from '@/lib/campaigns';

interface Props {
    campaign: CampaignData;
    segments: Segment[];
    products: ProductChoice[];
    only_logged: boolean;
}

/** Writes a campaign, until it is sent. */
export default function Campaign({ campaign, segments, products, only_logged: onlyLogged }: Props) {
    const draft = campaign.status === 'draft';
    const path = `/admin/marketing/campaigns/${campaign.id}`;
    const [refused, setRefused] = useState('');
    const [names, setNames] = useState<Record<number, string>>(
        Object.fromEntries(products.map(({ id, title }) => [id, title])),
    );
    const form = useForm({
        name: campaign.name,
        subject: campaign.subject,
        preview_text: campaign.preview_text,
        blocks: campaign.blocks,
        marketing_segment_id: campaign.marketing_segment_id,
    });
    const { data, errors } = form;

    const save = (event: FormEvent) => {
        event.preventDefault();
        form.put(path, { preserveScroll: true, onSuccess: () => form.setDefaults() });
    };

    const act = {
        preserveScroll: true,
        onSuccess: () => setRefused(''),
        onError: (problems: Record<string, string>) => setRefused(Object.values(problems).join(' ')),
    };

    return (
        <>
            <PageHeader
                ofStore={campaign.store_id}
                title={campaign.name}
                back={{ href: '/admin/marketing/campaigns', label: 'Campaigns' }}
                description={
                    campaign.scheduled_at
                        ? `Goes out on ${new Date(campaign.scheduled_at).toLocaleString()}`
                        : undefined
                }
            >
                <Status value={campaign.status} />
                {draft ? (
                    <>
                        <Confirm label="Delete" question={`Delete "${campaign.name}"?`} href={path} />
                        <Button
                            variant="outline"
                            disabled={form.isDirty}
                            onClick={() => router.post(`${path}/tests`, {}, act)}
                        >
                            Send me a test
                        </Button>
                        <Schedule path={path} blocked={form.isDirty} />
                    </>
                ) : (
                    <Button variant="outline" onClick={() => router.delete(`${path}/schedule`, act)}>
                        Change it
                    </Button>
                )}
            </PageHeader>
            {onlyLogged && <OnlyLogged />}
            {campaign.problem && <Notice tone="danger">{campaign.problem}</Notice>}
            {refused && <Notice tone="danger">{refused}</Notice>}
            <div className="grid items-start gap-6 xl:grid-cols-2">
                {draft && (
                    <form onSubmit={save} className="grid gap-6">
                        <Card>
                            <CardContent className="grid gap-4">
                                <TextField
                                    label="Name"
                                    help="Only your staff sees it."
                                    required
                                    value={data.name}
                                    error={errors.name}
                                    onChange={(name) => form.setData('name', name)}
                                />
                                <SelectField
                                    label="Who gets it"
                                    value={String(data.marketing_segment_id ?? '')}
                                    error={errors.marketing_segment_id}
                                    help="Only people who agreed to marketing emails, at the time it goes out."
                                    options={[
                                        ['', 'All subscribers'],
                                        ...segments.map(({ id, name }): [string, string] => [String(id), name]),
                                    ]}
                                    onChange={(id) =>
                                        form.setData('marketing_segment_id', id === '' ? null : Number(id))
                                    }
                                />
                                <TextField
                                    label="Subject"
                                    value={data.subject}
                                    error={errors.subject}
                                    onChange={(subject) => form.setData('subject', subject)}
                                />
                                <TextField
                                    label="Preview text"
                                    help="Mail apps show it after the subject."
                                    value={data.preview_text}
                                    error={errors.preview_text}
                                    onChange={(text) => form.setData('preview_text', text)}
                                />
                            </CardContent>
                        </Card>
                        <Card>
                            <CardHeader>
                                <CardTitle>Email</CardTitle>
                            </CardHeader>
                            <CardContent className="grid gap-4">
                                <p className="text-sm text-muted-foreground">
                                    Write {'{first_name|there}'} where someone&apos;s first name should be. Those
                                    without a name get the word after the line.
                                </p>
                                <Blocks
                                    blocks={data.blocks}
                                    names={names}
                                    onName={({ id, title }) => setNames((now) => ({ ...now, [id]: title }))}
                                    onChange={(change) =>
                                        form.setData((now) => ({ ...now, blocks: change(now.blocks) }))
                                    }
                                />
                                {errors.blocks && (
                                    <p role="alert" className="text-sm text-destructive">
                                        {errors.blocks}
                                    </p>
                                )}
                            </CardContent>
                        </Card>
                        <Button className="w-fit" disabled={form.processing || !form.isDirty}>
                            Save
                        </Button>
                    </form>
                )}
                <LivePreview email={data} />
            </div>
        </>
    );
}

function LivePreview({ email }: { email: Pick<CampaignData, 'subject' | 'preview_text' | 'blocks'> }) {
    const [html, setHtml] = useState('');
    const http = useHttp<Pick<CampaignData, 'subject' | 'preview_text' | 'blocks'>, { html: string }>(email);
    const send = useRef(() => {});
    const body = JSON.stringify([email.subject, email.preview_text, email.blocks]);

    send.current = () => {
        const [subject, preview, blocks] = JSON.parse(body) as [string, string, CampaignData['blocks']];
        http.transform(() => ({ subject, preview_text: preview, blocks }));
        void http.post('/admin/marketing/previews', { onSuccess: (answer) => setHtml(answer.html) });
    };

    useEffect(() => {
        const timer = setTimeout(() => send.current(), 400);

        return () => clearTimeout(timer);
    }, [body]);

    return (
        <Card className="xl:sticky xl:top-6">
            <CardHeader>
                <CardTitle>{email.subject || 'Preview'}</CardTitle>
            </CardHeader>
            <CardContent>
                <iframe
                    title="Preview of the email"
                    srcDoc={html}
                    sandbox=""
                    className="h-[70vh] w-full rounded-md border bg-white"
                />
            </CardContent>
        </Card>
    );
}

function Schedule({ path, blocked }: { path: string; blocked: boolean }) {
    const [later, setLater] = useState(false);
    const [at, setAt] = useState('');
    const [refused, setRefused] = useState('');

    const submit = (event: FormEvent) => {
        event.preventDefault();
        router.post(
            `${path}/schedule`,
            { scheduled_at: later ? new Date(at).toISOString() : null },
            { onError: (errors) => setRefused(Object.values(errors).join(' ')) },
        );
    };

    return (
        <EditDialog title="Send this campaign" trigger={<Button disabled={blocked}>Send or schedule</Button>}>
            {() => (
                <form onSubmit={submit} className="grid gap-4">
                    <SelectField
                        label="When"
                        value={later ? 'later' : 'now'}
                        options={[
                            ['now', 'Now'],
                            ['later', 'At a time that I choose'],
                        ]}
                        onChange={(value) => setLater(value === 'later')}
                    />
                    {later && (
                        <TextField
                            label="Date and time"
                            help="In your own time zone."
                            type="datetime-local"
                            required
                            value={at}
                            onChange={setAt}
                        />
                    )}
                    {!later && (
                        <p className="text-sm text-muted-foreground">
                            It starts within a minute. Emails that are sent can&apos;t be taken back.
                        </p>
                    )}
                    {refused && (
                        <p role="alert" className="text-sm text-destructive">
                            {refused}
                        </p>
                    )}
                    <Button>{later ? 'Schedule' : 'Send now'}</Button>
                </form>
            )}
        </EditDialog>
    );
}
