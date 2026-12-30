import { router, useForm, useHttp } from '@inertiajs/react';
import { type FormEvent, useEffect, useState } from 'react';

import { Confirm, EditDialog, Notice, PageHeader, Status } from '@/components/admin';
import { EmailDesigner } from '@/components/email-designer';
import type { Around } from '@/components/email-parts';
import { SelectField, TextField } from '@/components/field';
import { OnlyLogged } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { Campaign as CampaignData, ProductChoice, Segment } from '@/lib/campaigns';
import { named } from '@/lib/email-designer';

interface Props {
    campaign: CampaignData;
    segments: Segment[];
    products: ProductChoice[];
    codes: string[];
    colors: Around['colors'];
    /** The address of the storefront. */
    site: string;
    only_logged: boolean;
}

/** Writes a campaign, until it is sent. */
export default function Campaign(props: Props) {
    return props.campaign.status === 'draft' ? <Draft key={props.campaign.id} {...props} /> : <Scheduled {...props} />;
}

const pathOf = (campaign: CampaignData) => `/admin/marketing/campaigns/${campaign.id}`;
const back = { href: '/admin/marketing/campaigns', label: 'Campaigns' };

function Scheduled({ campaign, only_logged: onlyLogged }: Props) {
    const path = pathOf(campaign);
    const [html, setHtml] = useState('');
    const [refused, setRefused] = useState('');
    const http = useHttp<Record<string, never>, { html: string }>({});

    useEffect(() => {
        void http.get(`${path}/preview`, { onSuccess: (answer) => setHtml(answer.html) });
        // oxlint-disable-next-line react-hooks/exhaustive-deps
    }, [path]);

    return (
        <>
            <PageHeader
                ofStore={campaign.store_id}
                title={campaign.name}
                back={back}
                description={
                    campaign.scheduled_at
                        ? `Goes out on ${new Date(campaign.scheduled_at).toLocaleString()}`
                        : undefined
                }
            >
                <Status value={campaign.status} />
                <Button
                    variant="outline"
                    onClick={() =>
                        router.delete(`${path}/schedule`, {
                            preserveScroll: true,
                            onError: (problems) => setRefused(Object.values(problems).join(' ')),
                        })
                    }
                >
                    Change it
                </Button>
            </PageHeader>
            {onlyLogged && <OnlyLogged />}
            {refused && <Notice tone="danger">{refused}</Notice>}
            <Card>
                <CardHeader>
                    <CardTitle>{campaign.subject}</CardTitle>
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
        </>
    );
}

function Draft({ campaign, segments, products, codes, colors, site, only_logged: onlyLogged }: Props) {
    const path = pathOf(campaign);
    const [refused, setRefused] = useState('');
    const [names, setNames] = useState<Record<number, string>>(
        Object.fromEntries(products.map(({ id, title }) => [id, title])),
    );
    const [parts] = useState(() => named(campaign.blocks));
    const form = useForm({
        name: campaign.name,
        subject: campaign.subject,
        preview_text: campaign.preview_text,
        blocks: parts,
        marketing_segment_id: campaign.marketing_segment_id,
    });
    const { data, errors } = form;

    useLeaving(form.isDirty);

    const save = (then?: () => void) =>
        form.put(path, {
            preserveScroll: true,
            onSuccess: () => {
                form.setDefaults();
                setRefused('');
                then?.();
            },
            onError: (problems) => setRefused(Object.values(problems).join(' ')),
        });

    const test = () => {
        const send = () =>
            router.post(
                `${path}/tests`,
                {},
                {
                    preserveScroll: true,
                    onSuccess: () => setRefused(''),
                    onError: (problems) => setRefused(Object.values(problems).join(' ')),
                },
            );

        if (form.isDirty) {
            save(send);
        } else {
            send();
        }
    };

    return (
        <>
            <PageHeader ofStore={campaign.store_id} saves title={data.name || campaign.name} back={back}>
                <Schedule path={path} blocked={form.isDirty} />
                <Button
                    type="button"
                    variant={form.isDirty ? 'default' : 'outline'}
                    disabled={form.processing || !form.isDirty}
                    onClick={() => save()}
                >
                    {form.isDirty ? 'Save' : 'Saved'}
                </Button>
            </PageHeader>
            {onlyLogged && <OnlyLogged />}
            {campaign.problem && <Notice tone="danger">{campaign.problem}</Notice>}
            {refused && <Notice tone="danger">{refused}</Notice>}
            <form
                onSubmit={(event: FormEvent) => {
                    event.preventDefault();
                    save();
                }}
            >
                <Card>
                    <CardContent className="grid gap-4 sm:grid-cols-2">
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
                        <SelectField
                            label="Who gets it"
                            value={String(data.marketing_segment_id ?? '')}
                            error={errors.marketing_segment_id}
                            help="Only people who agreed to marketing emails, at the time it goes out."
                            options={[
                                ['', 'All subscribers'],
                                ...segments.map(({ id, name }): [string, string] => [String(id), name]),
                            ]}
                            onChange={(id) => form.setData('marketing_segment_id', id === '' ? null : Number(id))}
                        />
                        <TextField
                            label="Name"
                            help="Only your staff sees it."
                            required
                            value={data.name}
                            error={errors.name}
                            onChange={(name) => form.setData('name', name)}
                        />
                        <button type="submit" hidden>
                            Save
                        </button>
                    </CardContent>
                </Card>
            </form>
            <EmailDesigner
                subject={data.subject}
                previewText={data.preview_text}
                parts={data.blocks}
                onChange={(blocks) => form.setData('blocks', blocks)}
                names={names}
                onName={({ id, title }) => setNames((now) => ({ ...now, [id]: title }))}
                codes={codes}
                colors={colors}
                site={site}
                error={(errors as Record<string, string | undefined>).blocks}
            >
                <Button type="button" variant="outline" disabled={form.processing} onClick={test}>
                    Send me a test
                </Button>
            </EmailDesigner>
            <div className="flex justify-end">
                <Confirm label="Delete this email" question={`Delete "${campaign.name}"?`} href={path} />
            </div>
        </>
    );
}

/** Asks before someone leaves an email that isn't saved. */
function useLeaving(unsaved: boolean) {
    useEffect(() => {
        if (!unsaved) {
            return;
        }

        const warn = (event: BeforeUnloadEvent) => event.preventDefault();
        const off = router.on('before', ({ detail: { visit } }) =>
            visit.method === 'get' && visit.url.pathname !== window.location.pathname
                ? window.confirm("You haven't saved this email. Leave it anyway?")
                : undefined,
        );
        window.addEventListener('beforeunload', warn);

        return () => {
            off();
            window.removeEventListener('beforeunload', warn);
        };
    }, [unsaved]);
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
