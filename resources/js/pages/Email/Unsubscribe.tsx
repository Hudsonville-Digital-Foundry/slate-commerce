import { Head, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PoweredBy } from '@/components/mark';
import { Button } from '@/components/ui/button';

interface Props {
    email: string;
    done: boolean;
    store: { name: string; url: string };
}

export default function Unsubscribe({ email, done, store }: Props) {
    const form = useForm({});

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(window.location.pathname);
    };

    return (
        <div className="flex min-h-screen flex-col bg-background">
            <Head title="Unsubscribe" />
            <main className="mx-auto grid w-full max-w-md flex-1 content-center gap-4 px-4 py-16">
                <p className="font-semibold">{store.name}</p>
                <h1 className="text-2xl font-semibold tracking-tight">
                    {done ? 'You are unsubscribed' : 'Stop marketing emails?'}
                </h1>
                {done ? (
                    <p>
                        We won't send marketing emails to {email} anymore. You still get emails about orders you place.{' '}
                        <a href={store.url} className="underline underline-offset-4">
                            Go to {store.name}
                        </a>
                    </p>
                ) : (
                    <form onSubmit={submit} className="grid justify-items-start gap-4">
                        <p>
                            {store.name} will stop sending news, offers and reminders to {email}. You still get emails
                            about orders you place.
                        </p>
                        <Button disabled={form.processing}>Unsubscribe</Button>
                    </form>
                )}
            </main>
            <footer className="border-t py-5">
                <PoweredBy />
            </footer>
        </div>
    );
}
