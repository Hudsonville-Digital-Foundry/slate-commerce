import { Link, router, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/field';
import { FrontDoor } from '@/components/front-door';
import { Button } from '@/components/ui/button';

interface Props {
    /** Whether they get codes from an authenticator app. */
    app: boolean;
    /** The last digits of the phone that gets their codes, or empty. */
    phone: string;
    can_text: boolean;
}

export default function SecondStep({ app, phone, can_text }: Props) {
    const { flash, props } = usePage();
    const form = useForm({ code: '' });
    const texts = phone !== '' && can_text;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/login/code', { onError: () => form.reset('code') });
    };

    const where = app
        ? 'Open your authenticator app and enter the code it shows.'
        : `Enter the code we texted to the number that ends in ${phone}.`;

    return (
        <FrontDoor title="Enter your code" description={where}>
            <form onSubmit={submit} className="grid gap-4">
                {flash.success && (
                    <p role="status" className="text-sm">
                        {flash.success}
                    </p>
                )}
                <TextField
                    label="Code"
                    autoComplete="one-time-code"
                    autoFocus
                    required
                    maxLength={40}
                    value={form.data.code}
                    error={form.errors.code ?? props.errors?.code}
                    onChange={(code) => form.setData('code', code)}
                />
                <Button disabled={form.processing}>{form.processing ? 'Signing in' : 'Sign in'}</Button>
                {texts && (
                    <Button type="button" variant="outline" onClick={() => router.post('/admin/login/texts')}>
                        {app ? 'Text me a code instead' : 'Text me a new code'}
                    </Button>
                )}
                <p className="text-sm text-muted-foreground">
                    No phone at hand? Enter one of your backup codes. If you don't have those either, ask an owner to
                    turn off your second step.
                </p>
                <Link
                    href="/admin/login"
                    className="w-fit justify-self-center rounded text-sm text-muted-foreground underline underline-offset-4 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                >
                    Sign in as someone else
                </Link>
            </form>
        </FrontDoor>
    );
}
