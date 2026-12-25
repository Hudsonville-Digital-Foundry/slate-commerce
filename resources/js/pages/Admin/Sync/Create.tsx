import { useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { TextField } from '@/components/field';
import { type Setting, SettingFields } from '@/components/settings';
import { SyncHeader } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { cn } from '@/lib/utils';

interface System {
    id: string;
    name: string;
    description: string;
    settings: Setting[] | null;
}

export default function Create({ systems, first }: { systems: System[]; first: boolean }) {
    const { store, stores = [] } = usePage().props;
    const [system, setSystem] = useState<System | null>(null);

    return (
        <>
            <SyncHeader title="Add connection" />
            {stores.length > 1 && (
                <p className="max-w-prose text-sm text-muted-foreground">
                    This account will be for <strong className="font-medium text-foreground">{store.name}</strong>. Its
                    new products and orders go to that store, and it only gets the products that the store sells. To
                    connect an account for another store, choose that store in the menu first.
                </p>
            )}
            {first && (
                <p className="max-w-prose text-sm text-muted-foreground">
                    Start with the system whose products and stock are right. Slate copies them into its own catalog,
                    which then leads the others. Nothing changes in your other systems until you allow it.
                </p>
            )}
            <div role="group" aria-label="What to connect" className="grid gap-3 sm:grid-cols-2">
                {systems.map((option) => (
                    <button
                        key={option.id}
                        type="button"
                        aria-pressed={system?.id === option.id}
                        onClick={() => setSystem(option)}
                        className={cn(
                            'rounded-xl border bg-card p-4 text-left shadow-sm outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50',
                            system?.id === option.id && 'border-foreground',
                        )}
                    >
                        <span className="font-semibold">{option.name}</span>
                        <span className="mt-1 block text-sm text-muted-foreground">{option.description}</span>
                    </button>
                ))}
            </div>
            {system && <ConnectionForm key={system.id} system={system} />}
        </>
    );
}

function ConnectionForm({ system }: { system: System }) {
    const settings = system.settings ?? [];
    const form = useForm({
        connector: system.id,
        name: '',
        settings: Object.fromEntries(settings.map((s) => [s.key, s.default ?? ''])) as Record<string, string>,
    });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/sync/connections', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Connect {system.name}</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid gap-4">
                    <TextField
                        label="Name"
                        help={`Optional. Tells it apart when you connect more than one ${system.name}.`}
                        placeholder={system.name}
                        value={form.data.name}
                        onChange={(name) => form.setData('name', name)}
                    />
                    <SettingFields
                        settings={settings}
                        values={form.data.settings}
                        stored={[]}
                        errors={Object.fromEntries(settings.map((s) => [s.key, errors[`settings.${s.key}`]]))}
                        onChange={(values) => form.setData('settings', values)}
                    />
                    {(errors.settings || errors.connector) && (
                        <p role="alert" className="text-sm text-destructive">
                            {errors.settings ?? errors.connector}
                        </p>
                    )}
                    <div>
                        <Button disabled={form.processing}>{form.processing ? 'Connecting' : 'Connect'}</Button>
                    </div>
                </form>
            </CardContent>
        </Card>
    );
}
