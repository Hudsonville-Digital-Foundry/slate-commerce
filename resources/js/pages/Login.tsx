import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { CheckField, TextField } from '@/components/field';
import { FrontDoor, NewLink } from '@/components/front-door';
import { Button } from '@/components/ui/button';

export default function Login({ unclaimed }: { unclaimed: boolean }) {
    const { store } = usePage().props;
    const form = useForm({ email: '', password: '', remember: false });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/login', { onFinish: () => form.reset('password') });
    };

    if (unclaimed) {
        return (
            <FrontDoor title="Nobody has an account here yet" description={`${store.name} is brand new. Is it yours?`}>
                <NewLink />
            </FrontDoor>
        );
    }

    return (
        <FrontDoor title="Sign in" heading={`Sign in to ${store.name}`} description="Use your staff account.">
            <form onSubmit={submit} className="grid gap-4">
                <TextField
                    label="Email"
                    type="email"
                    autoComplete="username"
                    required
                    value={form.data.email}
                    error={form.errors.email}
                    onChange={(email) => form.setData('email', email)}
                />
                <TextField
                    label="Password"
                    type="password"
                    autoComplete="current-password"
                    required
                    value={form.data.password}
                    error={form.errors.password}
                    onChange={(password) => form.setData('password', password)}
                />
                <CheckField
                    label="Keep me signed in"
                    checked={form.data.remember}
                    onChange={(remember) => form.setData('remember', remember)}
                />
                <Button disabled={form.processing}>{form.processing ? 'Signing in' : 'Sign in'}</Button>
                <Link
                    href="/admin/forgot-password"
                    className="w-fit justify-self-center rounded text-sm text-muted-foreground underline underline-offset-4 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                >
                    Forgot your password?
                </Link>
            </form>
        </FrontDoor>
    );
}
