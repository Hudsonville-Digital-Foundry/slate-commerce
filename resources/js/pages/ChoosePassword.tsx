import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/field';
import { FrontDoor } from '@/components/front-door';
import { Button } from '@/components/ui/button';

interface Person {
    name: string;
    email: string;
    invited: boolean;
}

export default function ChoosePassword({ person }: { person: Person | null }) {
    const { store } = usePage().props;
    const { url } = usePage();
    const form = useForm({ password: '' });

    if (!person) {
        return (
            <FrontDoor
                title="This link doesn't work anymore"
                description="It ran out, or someone used it already. If that was you, just sign in."
            >
                <div className="grid gap-2">
                    <Button asChild>
                        <Link href="/admin/login">Sign in</Link>
                    </Button>
                    <Button asChild variant="outline">
                        <Link href="/admin/forgot-password">Get a new link</Link>
                    </Button>
                </div>
            </FrontDoor>
        );
    }

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(url, { onError: () => form.reset('password') });
    };

    return (
        <FrontDoor
            title={person.invited ? `Welcome to ${store.name}` : 'Choose a new password'}
            description={
                person.invited
                    ? `Hi ${person.name}. Choose a password, and you're in.`
                    : `Hi ${person.name}. This signs you out everywhere else.`
            }
        >
            <form onSubmit={submit} className="grid gap-4">
                <TextField
                    label="Email"
                    type="email"
                    autoComplete="username"
                    readOnly
                    value={person.email}
                    onChange={() => {}}
                />
                <TextField
                    label="Password"
                    help="At least 12 characters. A few random words work well."
                    type="password"
                    autoComplete="new-password"
                    minLength={12}
                    required
                    autoFocus
                    value={form.data.password}
                    error={form.errors.password}
                    onChange={(password) => form.setData('password', password)}
                />
                <Button disabled={form.processing}>{person.invited ? 'Start working' : 'Save and sign in'}</Button>
            </form>
        </FrontDoor>
    );
}
