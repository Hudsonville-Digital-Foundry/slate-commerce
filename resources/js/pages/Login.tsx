import { Head, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { CheckField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

export default function Login() {
    const { store } = usePage().props;
    const form = useForm({ email: '', password: '', remember: false });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/login', { onFinish: () => form.reset('password') });
    };

    return (
        <main className="grid min-h-screen place-items-center bg-muted/40 p-4">
            <Head title="Sign in" />
            <Card className="w-full max-w-sm">
                <CardHeader>
                    <CardTitle>
                        <h1>Sign in to {store.name}</h1>
                    </CardTitle>
                </CardHeader>
                <CardContent>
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
                        <Button disabled={form.processing}>Sign in</Button>
                    </form>
                </CardContent>
            </Card>
        </main>
    );
}
