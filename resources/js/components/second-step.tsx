import { router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';

export interface SecondStep {
    app: boolean;
    /** The phone that gets their codes, or empty. */
    phone: string;
    /** How many backup codes they haven't used. */
    backup_codes: number;
    can_text: boolean;
    /** Whether the shop asks everyone for one. */
    required: boolean;
    /** What they are turning on right now. */
    setup: { way: 'app' | 'text'; qr: string; secret: string } | null;
}

const address = '/admin/account/second-step';

type Task = 'app' | 'text' | 'backup' | 'off';

export function SecondStepSettings({ step }: { step: SecondStep }) {
    const { flash } = usePage();
    const [task, setTask] = useState<Task | null>(null);
    const on = step.app || step.phone !== '';
    const done = () => setTask(null);

    if (step.setup) {
        return <Confirm setup={step.setup} />;
    }

    return (
        <div className="grid gap-4">
            {flash.backup_codes && <BackupCodes codes={flash.backup_codes} />}
            {on ? (
                <ul className="grid gap-1 text-sm">
                    {step.app && <li>You get codes from an authenticator app.</li>}
                    {step.phone && <li>We can text codes to {step.phone}.</li>}
                    <li>
                        {step.backup_codes === 0
                            ? "You've used all your backup codes. Make new ones."
                            : `You have ${step.backup_codes} backup ${step.backup_codes === 1 ? 'code' : 'codes'} left.`}
                    </li>
                    {step.required && <li>Your shop asks everyone for a second step, so it stays on.</li>}
                </ul>
            ) : (
                <p className="max-w-prose text-sm text-muted-foreground">
                    {step.required
                        ? "With a code on top of your password, a stolen password isn't enough to get in."
                        : "Ask for a code after your password, so that a stolen password isn't enough to get in."}{' '}
                    An authenticator app is the safest choice, and it works without a signal. Texts are better than
                    nothing, but someone who takes over your phone number gets them too.
                </p>
            )}
            {task ? (
                <Start key={task} task={task} done={done} />
            ) : (
                <div className="flex flex-wrap gap-2">
                    <Button variant={on ? 'outline' : 'default'} onClick={() => setTask('app')}>
                        {step.app ? 'Use another app' : 'Use an authenticator app'}
                    </Button>
                    {step.can_text && (
                        <Button variant="outline" onClick={() => setTask('text')}>
                            {step.phone ? 'Change the phone number' : 'Get codes by text'}
                        </Button>
                    )}
                    {on && (
                        <>
                            <Button variant="outline" onClick={() => setTask('backup')}>
                                Make new backup codes
                            </Button>
                            {!step.required && (
                                <Button variant="ghost" onClick={() => setTask('off')}>
                                    Turn it off
                                </Button>
                            )}
                        </>
                    )}
                </div>
            )}
        </div>
    );
}

const actions: Record<Task, string> = {
    app: 'Continue',
    text: 'Text me a code',
    backup: 'Make new backup codes',
    off: 'Turn it off',
};

/** Asks for the password first, because someone may have left the computer signed in. */
function Start({ task, done }: { task: Task; done: () => void }) {
    const form = useForm({ current_password: '', way: task, phone: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        const options = { preserveScroll: true, onSuccess: done };

        if (task === 'off') {
            form.delete(address, options);
        } else {
            form.post(task === 'backup' ? '/admin/account/backup-codes' : `${address}/setup`, options);
        }
    };

    return (
        <form onSubmit={submit} className="grid max-w-sm gap-4">
            {task === 'text' && (
                <TextField
                    label="Mobile number"
                    help="We only use it for codes. Message and data rates may apply."
                    type="tel"
                    autoComplete="tel"
                    required
                    maxLength={30}
                    value={form.data.phone}
                    error={form.errors.phone}
                    onChange={(phone) => form.setData('phone', phone)}
                />
            )}
            <TextField
                label="Your password"
                type="password"
                autoComplete="current-password"
                required
                value={form.data.current_password}
                error={form.errors.current_password}
                onChange={(password) => form.setData('current_password', password)}
            />
            <div className="flex gap-2">
                <Button variant={task === 'off' ? 'destructive' : 'default'} disabled={form.processing}>
                    {actions[task]}
                </Button>
                <Button type="button" variant="ghost" onClick={done}>
                    Cancel
                </Button>
            </div>
        </form>
    );
}

function Confirm({ setup }: { setup: NonNullable<SecondStep['setup']> }) {
    const form = useForm({ code: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(address, { preserveScroll: true, onError: () => form.reset('code') });
    };

    return (
        <form onSubmit={submit} className="grid max-w-sm gap-4">
            {setup.way === 'app' ? (
                <>
                    <p className="text-sm">
                        Scan this with your authenticator app, such as 1Password, Google Authenticator, or Microsoft
                        Authenticator. Then enter the code it shows.
                    </p>
                    <img
                        src={setup.qr}
                        alt="QR code for your authenticator app"
                        className="size-48 rounded-md border bg-white p-2"
                    />
                    <p className="text-sm text-muted-foreground">
                        Can't scan it? Type this into the app instead:{' '}
                        <code className="break-all text-foreground">{setup.secret.match(/.{1,4}/g)?.join(' ')}</code>
                    </p>
                </>
            ) : (
                <p className="text-sm">We've texted you a code. Enter it here, so we know the number is right.</p>
            )}
            <TextField
                label="Code"
                autoComplete="one-time-code"
                inputMode="numeric"
                required
                maxLength={20}
                value={form.data.code}
                error={form.errors.code}
                onChange={(code) => form.setData('code', code)}
            />
            <div className="flex gap-2">
                <Button disabled={form.processing}>Turn it on</Button>
                <Button
                    type="button"
                    variant="ghost"
                    onClick={() => router.delete(`${address}/setup`, { preserveScroll: true })}
                >
                    Cancel
                </Button>
            </div>
        </form>
    );
}

export function BackupCodes({ codes }: { codes: string[] }) {
    return (
        <div className="grid gap-3 rounded-lg border bg-secondary p-4">
            <h3 className="font-medium">Your backup codes</h3>
            <p className="max-w-prose text-sm">
                Each one gets you in once when you don't have your phone. Put them in your password manager, or print
                them and keep them somewhere safe. We can't show them again.
            </p>
            <ul className="grid gap-1 font-mono text-sm sm:grid-cols-2">
                {codes.map((code) => (
                    <li key={code}>{code}</li>
                ))}
            </ul>
            <Button
                type="button"
                variant="outline"
                className="w-fit"
                onClick={() => navigator.clipboard.writeText(codes.join('\n'))}
            >
                Copy them
            </Button>
        </div>
    );
}
