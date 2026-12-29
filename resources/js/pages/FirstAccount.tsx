import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/field';
import { FrontDoor, NewLink } from '@/components/front-door';
import { Button } from '@/components/ui/button';

interface Props {
    works: boolean;
    /** Someone has an account already. */
    taken: boolean;
}

export default function FirstAccount({ works, taken }: Props) {
    const { props, url } = usePage();
    const form = useForm({ name: '', email: '', password: '' });

    if (!works) {
        return (
            <FrontDoor
                title="This link doesn't work anymore"
                description={
                    taken
                        ? 'Someone already made the first account. If that was you, just sign in.'
                        : 'It may have run out.'
                }
            >
                {taken ? (
                    <Button asChild className="w-full">
                        <Link href="/admin/login">Sign in</Link>
                    </Button>
                ) : (
                    <NewLink />
                )}
            </FrontDoor>
        );
    }

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(url, { onError: () => form.reset('password') });
    };

    return (
        <FrontDoor
            title="Welcome to Slate"
            description={`Let's start with an account for you. You'll be the owner of ${props.store.name}.`}
        >
            <form onSubmit={submit} className="grid gap-4">
                <TextField
                    label="Your name"
                    autoComplete="name"
                    required
                    autoFocus
                    value={form.data.name}
                    error={form.errors.name}
                    onChange={(name) => form.setData('name', name)}
                />
                <TextField
                    label="Email"
                    help="You sign in with it."
                    type="email"
                    autoComplete="username"
                    required
                    value={form.data.email}
                    error={form.errors.email}
                    onChange={(email) => form.setData('email', email)}
                />
                <TextField
                    label="Password"
                    help="At least 12 characters. A few random words work well."
                    type="password"
                    autoComplete="new-password"
                    minLength={12}
                    required
                    value={form.data.password}
                    error={form.errors.password}
                    onChange={(password) => form.setData('password', password)}
                />
                <Button disabled={form.processing}>Make my account</Button>
            </form>
        </FrontDoor>
    );
}
