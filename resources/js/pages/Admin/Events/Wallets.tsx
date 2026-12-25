import { useForm } from '@inertiajs/react';
import type { FormEvent, ReactNode } from 'react';

import { Confirm, Notice, PageHeader } from '@/components/admin';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatDay } from '@/lib/money';

const root = '/admin/events/wallets';
const guide = 'https://slate.hudsonvilledigital.com/docs/wallet-tickets/';
const month = 30 * 24 * 60 * 60 * 1000;

interface Props {
    linked: {
        apple: boolean;
        google: boolean;
        pass_type: string;
        apple_expires: string | null;
        google_issuer: string;
        google_email: string;
    };
}

export default function Wallets({ linked }: Props) {
    const left = linked.apple_expires ? +new Date(linked.apple_expires) - Date.now() : null;

    return (
        <>
            <PageHeader
                ofStore
                title="Apple and Google Wallet"
                description="Let people keep their tickets in the wallet on their phone."
                back={{ href: '/admin/events', label: 'Events' }}
            />
            <Notice tone="info">
                This is optional. Every ticket has a code that works on a phone or on paper. The wallets need accounts
                of your own at Apple and Google, and{' '}
                <a href={guide} target="_blank" rel="noreferrer" className="underline">
                    the guide
                </a>{' '}
                goes through it step by step.
            </Notice>
            {left !== null && left < month && (
                <Notice tone={left < 0 ? 'danger' : 'warning'}>
                    {left < 0
                        ? "Your Apple certificate has expired, so people can't add tickets to Apple Wallet. Make a new one with the same request."
                        : `Your Apple certificate expires on ${formatDay(linked.apple_expires!)}. Make a new one with the same request before then.`}
                </Notice>
            )}
            <div className="grid items-start gap-6 lg:grid-cols-2">
                <Card>
                    <CardHeader>
                        <CardTitle>Apple Wallet</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-5 text-sm">
                        {linked.apple && (
                            <p>
                                Linked with <span className="font-mono break-all">{linked.pass_type}</span>
                                {linked.apple_expires && `, until ${formatDay(linked.apple_expires)}`}.
                            </p>
                        )}
                        <ol className="grid list-decimal gap-3 pl-5">
                            <li>
                                Download the request.
                                <Button asChild variant="outline" size="sm" className="mt-2 flex w-fit">
                                    <a href={`${root}/apple/request`} download>
                                        Download the request
                                    </a>
                                </Button>
                            </li>
                            <li>
                                In your Apple Developer account, add a Pass Type ID, create a certificate for it, and
                                upload the request there.
                            </li>
                            <li>Download the certificate from Apple, and choose it here.</li>
                        </ol>
                        <AppleForm linked={linked.apple} />
                        {linked.apple && (
                            <Confirm
                                label="Unlink Apple Wallet"
                                question="Unlink Apple Wallet? You need a new certificate from Apple to link it again."
                                href={`${root}/apple`}
                            />
                        )}
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>Google Wallet</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-5 text-sm">
                        {linked.google && (
                            <p>
                                Linked with issuer {linked.google_issuer} and{' '}
                                <span className="font-mono break-all">{linked.google_email}</span>.
                            </p>
                        )}
                        <ol className="grid list-decimal gap-3 pl-5">
                            <li>Open an issuer account in the Google Pay & Wallet Console, and copy its issuer ID.</li>
                            <li>
                                In Google Cloud, switch on the Google Wallet API, add a service account, and download a
                                JSON key for it.
                            </li>
                            <li>
                                Invite the service account's email address as a user in the Google Pay & Wallet Console.
                            </li>
                        </ol>
                        <GoogleForm issuer={linked.google_issuer} linked={linked.google} />
                        {linked.google && (
                            <Confirm
                                label="Unlink Google Wallet"
                                question="Unlink Google Wallet?"
                                href={`${root}/google`}
                            />
                        )}
                    </CardContent>
                </Card>
            </div>
        </>
    );
}

function AppleForm({ linked }: { linked: boolean }) {
    const form = useForm<{ certificate: File | null }>({ certificate: null });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`${root}/apple`, { preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <FileField
                label="Certificate from Apple"
                accept=".cer,.pem,.crt"
                error={form.errors.certificate}
                onChange={(file) => form.setData('certificate', file)}
            />
            <SubmitButton busy={form.processing}>
                {linked ? 'Replace the certificate' : 'Link Apple Wallet'}
            </SubmitButton>
        </form>
    );
}

function GoogleForm({ issuer, linked }: { issuer: string; linked: boolean }) {
    const form = useForm<{ issuer: string; key: File | null }>({ issuer, key: null });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`${root}/google`, { preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Issuer ID"
                inputMode="numeric"
                value={form.data.issuer}
                error={form.errors.issuer}
                onChange={(typed) => form.setData('issuer', typed)}
            />
            <FileField
                label="JSON key of the service account"
                accept=".json,application/json"
                error={form.errors.key}
                onChange={(file) => form.setData('key', file)}
            />
            <SubmitButton busy={form.processing}>{linked ? 'Save' : 'Link Google Wallet'}</SubmitButton>
        </form>
    );
}

function SubmitButton({ busy, children }: { busy: boolean; children: ReactNode }) {
    return (
        <Button disabled={busy} className="w-fit">
            {children}
        </Button>
    );
}

interface FileFieldProps {
    label: string;
    accept: string;
    error?: string;
    onChange: (file: File | null) => void;
}

function FileField({ label, accept, error, onChange }: FileFieldProps) {
    return (
        <div className="grid min-w-0 grid-cols-1 gap-1.5">
            <label className="grid min-w-0 grid-cols-1 gap-1.5 font-medium">
                {label}
                <input
                    type="file"
                    accept={accept}
                    className="max-w-full font-normal"
                    onChange={(event) => onChange(event.target.files?.[0] ?? null)}
                />
            </label>
            {error && (
                <p role="alert" className="text-xs text-destructive">
                    {error}
                </p>
            )}
        </div>
    );
}
