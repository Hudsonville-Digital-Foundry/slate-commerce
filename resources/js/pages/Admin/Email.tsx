import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Notice, PageHeader, Status } from '@/components/admin';
import { CopyAddress } from '@/components/copy-address';
import { type Account, AccountForm, savedSecret, TestEmail } from '@/components/email-account';
import { SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';

interface Webhook {
    service: 'resend' | 'sendgrid';
    url: string;
    /** Whether Slate has the secret for it. */
    ready: boolean;
}

interface Props {
    account: Account;
    marketing: Account;
    /** What the settings on the server send with. */
    server: string;
    webhooks: Webhook[];
    /** Whether marketing has a mail account of its own. */
    own_account: boolean;
}

export default function Email({ account, marketing, server, webhooks, own_account: ownAccount }: Props) {
    const can = useCan();
    const sends = account.service !== 'log';

    return (
        <>
            <PageHeader
                title="Email"
                description="Choose what sends your receipts, sign-in codes, and staff emails. All your stores share it."
            />
            {!sends && (
                <Notice>
                    Slate can&apos;t send emails yet. Customers get no receipts and can&apos;t sign in until you set
                    this up.
                </Notice>
            )}
            {can('website.manage') && (
                <p className="text-sm text-muted-foreground">
                    To change how your emails look and what they say, go to{' '}
                    <Link href="/admin/website/emails" className="underline underline-offset-4">
                        Website, then Emails
                    </Link>
                    .
                </p>
            )}
            {sends && !account.saved && (
                <Notice tone="info">
                    Email already works with the settings on your server, in the file <code>.env</code>. Once you save
                    this form, Slate uses what you fill in here instead.
                </Notice>
            )}
            <AccountForm key={`${account.service}-${account.saved}`} account={account} server={server} />
            {sends && <TestEmail />}
            <MarketingForm key={`${marketing.service}-${marketing.saved}`} marketing={marketing} />
            {sends && <WebhookForm webhooks={webhooks} ownAccount={ownAccount} />}
        </>
    );
}

function MarketingForm({ marketing }: { marketing: Account }) {
    const form = useForm({ service: marketing.service, key: '' });
    const { data, errors } = form;
    const same = data.service === marketing.service;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/email/marketing', { preserveScroll: true, onSuccess: () => form.setData('key', '') });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>A second account for marketing</h2>
                </CardTitle>
                <p className="max-w-prose text-sm text-muted-foreground">
                    You don&apos;t need this to start. When someone marks an email as spam, SendGrid and Resend stop
                    everything from that account to them. If marketing has an account of its own, they still get their
                    receipts.
                </p>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-xl gap-5">
                    <SelectField
                        label="Send marketing with"
                        value={data.service}
                        error={errors.service}
                        options={[
                            ['', 'The account above'],
                            ['sendgrid', 'A second SendGrid account'],
                            ['resend', 'A second Resend account'],
                        ]}
                        onChange={(value) => form.setData('service', value)}
                    />
                    {data.service !== '' && (
                        <TextField
                            label="API key of the second account"
                            type="password"
                            autoComplete="off"
                            required={!same || !marketing.has_key}
                            placeholder={same && marketing.has_key ? savedSecret : ''}
                            value={data.key}
                            error={errors.key}
                            onChange={(value) => form.setData('key', value)}
                        />
                    )}
                    {marketing.service !== '' && (
                        <p className="text-sm text-muted-foreground">
                            Each store uses this once you fill in <strong>Marketing comes from</strong> in the{' '}
                            <Link href="/admin/marketing/settings" className="underline underline-offset-4">
                                settings of Marketing
                            </Link>
                            .
                        </p>
                    )}
                    <Button className="w-fit" disabled={form.processing}>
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
        form.put('/admin/email/webhook', { preserveScroll: true, onSuccess: () => form.reset() });
    };

    return (
        <Card>
            <CardHeader className="flex flex-wrap items-center gap-2">
                <CardTitle>
                    <h2>Bounces and complaints</h2>
                </CardTitle>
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
