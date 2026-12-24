import { Head, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PoweredBy } from '@/components/mark';
import { Button } from '@/components/ui/button';

interface Props {
    email: string;
    /** What they agree to. */
    wording: string;
    done: boolean;
    expired: boolean;
    store: { name: string; url: string };
}

export default function Signup({ email, wording, done, expired, store }: Props) {
    const form = useForm({});

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(window.location.pathname);
    };

    const back = (
        <a href={store.url} className="underline underline-offset-4">
            Go to {store.name}
        </a>
    );

    return (
        <div className="flex min-h-screen flex-col bg-background">
            <Head title="Confirm your email address" />
            <main className="mx-auto grid w-full max-w-md flex-1 content-center gap-4 px-4 py-16">
                <p className="font-semibold">{store.name}</p>
                <h1 className="text-2xl font-semibold tracking-tight">
                    {done ? 'You are on the list' : expired ? 'This link is too old' : 'Get emails from us?'}
                </h1>
                {done && (
                    <p>
                        {email} gets our news and offers from now on. {back}
                    </p>
                )}
                {expired && <p>Please sign up again, and we&apos;ll send you a new one. {back}</p>}
                {!done && !expired && (
                    <form onSubmit={submit} className="grid justify-items-start gap-4">
                        <p>{wording}</p>
                        <p>We&apos;ll write to {email}.</p>
                        <Button disabled={form.processing}>Confirm</Button>
                    </form>
                )}
            </main>
            <footer className="border-t py-5">
                <PoweredBy />
            </footer>
        </div>
    );
}
