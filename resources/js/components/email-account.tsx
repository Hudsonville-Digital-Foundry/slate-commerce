import { router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Confirm } from '@/components/admin';
import { CheckField, FieldNote, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

export interface Account {
    service: string;
    sender: string;
    host: string;
    port: number;
    username: string;
    unencrypted: boolean;
    has_key: boolean;
    has_password: boolean;
    /** False while the settings on the server count. */
    saved: boolean;
}

const names: Record<string, string> = {
    sendgrid: 'SendGrid',
    resend: 'Resend',
    smtp: 'Another mail server (SMTP)',
    ses: 'Amazon SES',
};

const keyHelp: Record<string, string> = {
    sendgrid: 'In SendGrid, under Settings, API Keys. With restricted access, it only needs Mail Send.',
    resend: 'In Resend, under API Keys. Sending access is enough.',
};

export const savedSecret = 'Saved. Type to replace it.';

export function AccountForm({ account, server }: { account: Account; server: string }) {
    const listed = ['sendgrid', 'resend', 'smtp'].includes(account.service);
    const form = useForm({
        service: listed ? account.service : '',
        sender: account.sender,
        key: '',
        host: account.host,
        port: String(account.port),
        username: account.username,
        password: '',
        unencrypted: account.unencrypted,
    });
    const { data, errors } = form;
    const same = data.service === account.service;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((values) => ({ ...values, port: Number(values.port) || 0 }));
        form.put('/admin/email', {
            preserveScroll: true,
            onSuccess: () => form.setData({ ...data, key: '', password: '' }),
        });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Sending email</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-xl gap-5">
                    <SelectField
                        label="Send with"
                        required
                        value={data.service}
                        error={errors.service}
                        options={[
                            ...(listed ? [] : [['', 'Choose one'] as [string, string]]),
                            ['sendgrid', 'SendGrid'],
                            ['resend', 'Resend'],
                            ['smtp', 'Another mail server (SMTP)'],
                        ]}
                        onChange={(value) => form.setData('service', value)}
                    />
                    {data.service in keyHelp && (
                        <TextField
                            label="API key"
                            help={keyHelp[data.service]}
                            type="password"
                            autoComplete="off"
                            required={!same || !account.has_key}
                            placeholder={same && account.has_key ? savedSecret : ''}
                            value={data.key}
                            error={errors.key}
                            onChange={(value) => form.setData('key', value)}
                        />
                    )}
                    {data.service === 'smtp' && (
                        <>
                            <div className="grid gap-5 sm:grid-cols-[1fr_8rem]">
                                <TextField
                                    label="Server"
                                    placeholder="smtp.example.com"
                                    required
                                    value={data.host}
                                    error={errors.host}
                                    onChange={(value) => form.setData('host', value)}
                                />
                                <TextField
                                    label="Port"
                                    inputMode="numeric"
                                    required
                                    value={data.port}
                                    error={errors.port}
                                    onChange={(value) => form.setData('port', value)}
                                />
                            </div>
                            <TextField
                                label="Username"
                                help="Leave it empty if your server doesn't ask for one."
                                autoComplete="off"
                                value={data.username}
                                error={errors.username}
                                onChange={(value) => form.setData('username', value)}
                            />
                            {data.username !== '' && (
                                <TextField
                                    label="Password"
                                    type="password"
                                    autoComplete="new-password"
                                    placeholder={same && account.has_password ? savedSecret : ''}
                                    value={data.password}
                                    error={errors.password}
                                    onChange={(value) => form.setData('password', value)}
                                />
                            )}
                            <CheckField
                                label="This server can't encrypt"
                                help="Only tick this for a mail server on your own network. Anyone in between could read your emails and your password."
                                checked={data.unencrypted}
                                onChange={(checked) => form.setData('unencrypted', checked)}
                            />
                        </>
                    )}
                    <TextField
                        label="Emails come from"
                        help="Confirm this address or its domain with the service first, or your emails won't arrive. People see your store's name next to it."
                        type="email"
                        placeholder="orders@example.com"
                        required
                        value={data.sender}
                        error={errors.sender}
                        onChange={(value) => form.setData('sender', value)}
                    />
                    <div className="flex flex-wrap items-center gap-2">
                        <Button disabled={form.processing}>Save</Button>
                        {account.saved && (
                            <Confirm
                                label={server === 'log' ? 'Stop sending emails' : "Use the server's settings"}
                                question={
                                    server === 'log'
                                        ? 'Stop sending emails? Slate forgets what you filled in here, and customers get no receipts or sign-in codes.'
                                        : `Forget all this and send with ${names[server] ?? server}, as set in .env on your server?`
                                }
                                href="/admin/email"
                            />
                        )}
                    </div>
                </form>
            </CardContent>
        </Card>
    );
}

export function TestEmail() {
    const { auth, errors } = usePage().props;
    const [sending, setSending] = useState(false);

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Try it</h2>
                </CardTitle>
                <p className="max-w-prose text-sm text-muted-foreground">
                    Slate sends a test to {auth?.email} with what you saved. If something is wrong, you&apos;ll see why
                    here.
                </p>
            </CardHeader>
            <CardContent className="grid justify-items-start gap-3">
                <Button
                    type="button"
                    variant="outline"
                    disabled={sending}
                    onClick={() =>
                        router.post(
                            '/admin/email/tests',
                            {},
                            {
                                preserveScroll: true,
                                onStart: () => setSending(true),
                                onFinish: () => setSending(false),
                            },
                        )
                    }
                >
                    {sending ? 'Sending' : 'Send me a test email'}
                </Button>
                {errors.test && (
                    <div role="alert">
                        <FieldNote id="test-note" error={errors.test} />
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
