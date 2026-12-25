import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/field';
import { FrontDoor } from '@/components/front-door';
import { Button } from '@/components/ui/button';

export default function ForgotPassword({ only_logged }: { only_logged: boolean }) {
    const { flash } = usePage();
    const form = useForm({ email: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/forgot-password');
    };

    return (
        <FrontDoor
            title="Forgot your password?"
            description={
                only_logged
                    ? "Slate can't send emails yet."
                    : "It happens. Tell us your email address, and we'll send you a link to choose a new one."
            }
        >
            <div className="grid gap-4">
                {only_logged ? (
                    <p className="text-sm">
                        Ask an owner to choose a new password for you under <strong>Staff</strong>. If you're the only
                        owner, run <code>./slate staff:create</code> on the server.
                    </p>
                ) : flash.success ? (
                    <p role="status" className="text-sm">
                        {flash.success} It works for an hour. If nothing comes, check your spam folder, or ask an owner
                        to choose a password for you.
                    </p>
                ) : (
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
                        <Button disabled={form.processing}>Email me a link</Button>
                    </form>
                )}
                <Link
                    href="/login"
                    className="w-fit justify-self-center rounded text-sm text-muted-foreground underline underline-offset-4 outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50"
                >
                    Back to sign in
                </Link>
            </div>
        </FrontDoor>
    );
}
