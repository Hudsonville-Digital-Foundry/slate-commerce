import { Link, useForm, usePage } from '@inertiajs/react';
import { ChevronRight } from 'lucide-react';
import type { FormEvent } from 'react';

import { Empty, PageHeader, Status } from '@/components/admin';
import { CopyAddress } from '@/components/copy-address';
import { CheckField, TextAreaField, TextField } from '@/components/field';
import { OnlyLogged, ResultCards } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { Campaign } from '@/lib/campaigns';
import { describeFlow, type Flow, type Results } from '@/lib/marketing';
import { NewCampaign } from '@/pages/Admin/Marketing/Campaigns';

interface Settings {
    postal_address: string;
    reply_to: string;
    sender: string;
    ask_at_checkout: boolean;
    consent_text: string;
    signup_form: boolean;
    signup_text: string;
    product_path: string;
}

interface Webhook {
    service: 'resend' | 'sendgrid';
    url: string;
    /** Whether Slate has the secret for it. */
    ready: boolean;
}

interface Props {
    flows: (Flow & { results: Results[] })[];
    campaigns: Campaign[];
    totals: Results;
    settings: Settings;
    subscribers: number;
    segments: number;
    webhooks: Webhook[];
    only_logged: boolean;
    /** Whether marketing has a mail account of its own. */
    own_account: boolean;
}

export default function Index({
    flows,
    campaigns,
    totals,
    settings,
    subscribers,
    segments,
    webhooks,
    only_logged: onlyLogged,
    own_account: ownAccount,
}: Props) {
    return (
        <>
            <PageHeader ofStore title="Marketing" description="Emails and posts that bring customers back.">
                <Button asChild variant="outline">
                    <Link href="/admin/marketing/texts">Text messages</Link>
                </Button>
                <Button asChild variant="outline">
                    <Link href="/admin/marketing/social">Social media</Link>
                </Button>
                <NewCampaign />
            </PageHeader>
            {onlyLogged && <OnlyLogged />}
            <ResultCards results={totals} />
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardHeader className="flex flex-wrap items-center justify-between gap-2">
                        <CardTitle>Campaigns</CardTitle>
                        {campaigns.length > 0 && (
                            <Button asChild variant="outline" size="sm">
                                <Link href="/admin/marketing/campaigns">All campaigns</Link>
                            </Button>
                        )}
                    </CardHeader>
                    <CardContent className="grid gap-2">
                        {campaigns.length === 0 && (
                            <Empty>Write to your subscribers about something new, a sale, or a story.</Empty>
                        )}
                        {campaigns.map((campaign) => (
                            <Row
                                key={campaign.id}
                                href={`/admin/marketing/campaigns/${campaign.id}`}
                                title={campaign.name}
                                note={campaign.subject || 'No subject yet'}
                                status={campaign.status}
                            />
                        ))}
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>Subscribers</CardTitle>
                    </CardHeader>
                    <CardContent className="grid justify-items-start gap-1">
                        <p className="text-2xl font-semibold tabular-nums">{subscribers.toLocaleString()}</p>
                        <p className="text-sm text-muted-foreground">
                            {subscribers === 1 ? 'customer has' : 'customers have'} agreed to marketing emails.
                        </p>
                        <Button asChild variant="outline" size="sm" className="mt-2">
                            <Link href="/admin/marketing/segments">
                                {segments === 0 ? 'Make a segment' : `Segments (${segments})`}
                            </Link>
                        </Button>
                    </CardContent>
                </Card>
                <Card className="lg:col-span-2">
                    <CardHeader>
                        <CardTitle>Automatic emails</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-2">
                        {flows.map((flow) => (
                            <Row
                                key={flow.id}
                                href={`/admin/marketing/flows/${flow.id}`}
                                title={describeFlow(flow.kind).name}
                                note={describeFlow(flow.kind).description}
                                status={flow.active ? 'on' : 'off'}
                            />
                        ))}
                    </CardContent>
                </Card>
            </div>
            <SettingsForm settings={settings} ownAccount={ownAccount} />
            <WebhookForm webhooks={webhooks} ownAccount={ownAccount} />
        </>
    );
}

function Row({ href, title, note, status }: { href: string; title: string; note: string; status: string }) {
    return (
        <Link
            href={href}
            className="flex items-center gap-4 rounded-md border p-4 outline-none hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring"
        >
            <span className="min-w-0 flex-1">
                <span className="block font-medium">{title}</span>
                <span className="block text-sm text-muted-foreground">{note}</span>
            </span>
            <Status value={status} />
            <ChevronRight className="size-4 text-muted-foreground" aria-hidden />
        </Link>
    );
}

function SettingsForm({ settings, ownAccount }: { settings: Settings; ownAccount: boolean }) {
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
                        help="Shown at the bottom of every marketing email. The law asks for it in the US and many other countries. You can leave it empty until you send any."
                        rows={3}
                        value={data.postal_address}
                        error={errors.postal_address}
                        onChange={(value) => form.setData('postal_address', value)}
                    />
                    {ownAccount && (
                        <TextField
                            label="Marketing comes from"
                            help="An address at the domain you confirmed in the account that is only for marketing. Until you fill it in, this store's marketing goes through the account that sends your receipts."
                            type="email"
                            placeholder="hello@news.example.com"
                            value={data.sender}
                            error={errors.sender}
                            onChange={(value) => form.setData('sender', value)}
                        />
                    )}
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
                    <CheckField
                        label="Take signups on your storefront"
                        help="Slate's storefront starter shows a form at the bottom of each page once you build the site again. People confirm their address by email."
                        checked={data.signup_form}
                        onChange={(value) => form.setData('signup_form', value)}
                    />
                    {data.signup_form && (
                        <TextField
                            label="What the form says"
                            required
                            value={data.signup_text}
                            error={errors.signup_text}
                            onChange={(value) => form.setData('signup_text', value)}
                        />
                    )}
                    <TextField
                        label="Product page address"
                        help="Where your storefront shows a product, for previews and links in campaigns. {handle} stands for the product."
                        required
                        value={data.product_path}
                        error={errors.product_path}
                        onChange={(value) => form.setData('product_path', value)}
                    />
                    <Button className="w-fit" disabled={form.processing || !form.isDirty}>
                        Save
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

const services = {
    resend: {
        name: 'Resend',
        where: 'In Resend, add a webhook for the events email.bounced, email.complained, and email.suppressed to this address:',
        secret: 'Resend shows the signing secret with the webhook. It starts with whsec_.',
    },
    sendgrid: {
        name: 'SendGrid',
        where: 'In SendGrid, open Settings, Mail Settings, and Event Webhooks. Add one for the events Dropped, Bounced, and Spam Reports to this address, and turn on Signed Event Webhook:',
        secret: 'SendGrid shows the verification key when you edit the webhook after you save it.',
    },
};

function WebhookForm({ webhooks, ownAccount }: { webhooks: Webhook[]; ownAccount: boolean }) {
    const { stores = [] } = usePage().props;
    const form = useForm({ webhook_secret: '' });
    const ready = webhooks.length > 0 && webhooks.every((webhook) => webhook.ready);
    const some = webhooks.some((webhook) => webhook.ready);

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/marketing/webhook', { preserveScroll: true, onSuccess: () => form.reset() });
    };

    return (
        <Card>
            <CardHeader className="flex flex-wrap items-center gap-2">
                <CardTitle>Bounces and complaints</CardTitle>
                <Status value={ready ? 'on' : 'off'} />
            </CardHeader>
            <CardContent>
                {webhooks.length === 0 ? (
                    <p className="max-w-xl text-sm text-muted-foreground">
                        When you send with SendGrid or Resend, they can tell Slate which addresses don&apos;t exist and
                        who marked an email as spam, so that it stops writing to them. Other mail servers can&apos;t.
                        They usually send a note about it to the address your emails come from, so keep an eye on that
                        inbox and unsubscribe those customers on their page.
                    </p>
                ) : (
                    <form onSubmit={submit} className="grid max-w-xl gap-5">
                        <p className="text-sm text-muted-foreground">
                            Slate stops sending marketing to addresses that don&apos;t exist and to people who mark an
                            email as spam, when {webhooks.map(({ service }) => services[service].name).join(' or ')}{' '}
                            tells it.
                        </p>
                        {webhooks.map(({ service, url }) => (
                            <div key={service} className="grid gap-2">
                                <p className="text-sm text-muted-foreground">{services[service].where}</p>
                                <CopyAddress address={url} />
                            </div>
                        ))}
                        {stores.length > 1 && !ownAccount && (
                            <p className="text-sm text-muted-foreground">
                                You only need this once. It covers the emails of all your stores.
                            </p>
                        )}
                        {ownAccount && (
                            <p className="text-sm text-muted-foreground">
                                Marketing has an account of its own, so add a webhook in both. Then paste both secrets
                                below, with a space between them.
                            </p>
                        )}
                        <TextField
                            label={
                                some ? 'New signing secret or verification key' : 'Signing secret or verification key'
                            }
                            help={
                                some
                                    ? 'Slate has one, and a new one replaces it. Save this empty to stop listening.'
                                    : webhooks.map(({ service }) => services[service].secret).join(' ')
                            }
                            type="password"
                            autoComplete="off"
                            value={form.data.webhook_secret}
                            error={form.errors.webhook_secret}
                            onChange={(secret) => form.setData('webhook_secret', secret)}
                        />
                        <Button className="w-fit" disabled={form.processing || (!some && !form.isDirty)}>
                            Save
                        </Button>
                    </form>
                )}
            </CardContent>
        </Card>
    );
}
