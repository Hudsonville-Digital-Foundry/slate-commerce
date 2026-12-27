import { useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Notice, PageHeader } from '@/components/admin';
import { CheckField, TextField } from '@/components/field';
import { type SecondStep, SecondStepSettings } from '@/components/second-step';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

interface Kind {
    id: string;
    name: string;
    help: string;
}

interface Props {
    offered: Kind[];
    chosen: string[];
    only_logged: boolean;
    second_step: SecondStep;
}

export default function Account({ offered, chosen, only_logged, second_step }: Props) {
    const { auth } = usePage().props;

    return (
        <>
            <PageHeader title="Your account" description={`${auth?.name}, ${auth?.email}`} />
            {only_logged && (
                <Notice tone="info">
                    Slate can't send emails yet. You can choose your alerts now, and they'll start once email is set up.
                </Notice>
            )}
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Email me about</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent>
                    <AlertsForm offered={offered} chosen={chosen} />
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Password</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent>
                    <PasswordForm />
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Second step when you sign in</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent>
                    <SecondStepSettings step={second_step} />
                </CardContent>
            </Card>
        </>
    );
}

function AlertsForm({ offered, chosen }: { offered: Kind[]; chosen: string[] }) {
    const form = useForm({ alerts: chosen });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/account/alerts', { preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            {offered.map(({ id, name, help }) => (
                <CheckField
                    key={id}
                    label={name}
                    help={help}
                    checked={form.data.alerts.includes(id)}
                    onChange={(on) =>
                        form.setData(
                            'alerts',
                            on ? [...form.data.alerts, id] : form.data.alerts.filter((a) => a !== id),
                        )
                    }
                />
            ))}
            <p className="text-sm text-muted-foreground">
                These are only for you, and your colleagues choose their own. Unsubscribing from the store's marketing
                emails doesn't stop your alerts.
            </p>
            <Button className="w-fit" disabled={form.processing}>
                Save alerts
            </Button>
        </form>
    );
}

function PasswordForm() {
    const form = useForm({ current_password: '', password: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/account/password', { preserveScroll: true, onSuccess: () => form.reset() });
    };

    return (
        <form onSubmit={submit} className="grid max-w-sm gap-4">
            <TextField
                label="Current password"
                type="password"
                autoComplete="current-password"
                required
                value={form.data.current_password}
                error={form.errors.current_password}
                onChange={(password) => form.setData('current_password', password)}
            />
            <TextField
                label="New password"
                help="At least 12 characters."
                type="password"
                autoComplete="new-password"
                minLength={12}
                required
                value={form.data.password}
                error={form.errors.password}
                onChange={(password) => form.setData('password', password)}
            />
            <Button className="w-fit" disabled={form.processing}>
                Change password
            </Button>
        </form>
    );
}
