import { useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { PageHeader } from '@/components/admin';
import { type Setting, SettingFields } from '@/components/settings';
import { ReturnAddress } from '@/components/social';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { cn } from '@/lib/utils';

interface Network {
    id: string;
    name: string;
    description: string;
    settings: Setting[];
    signs_in: boolean;
}

export default function Connect({
    networks,
    return_address: address,
}: {
    networks: Network[];
    return_address: string;
}) {
    const [network, setNetwork] = useState<Network | null>(null);

    return (
        <>
            <PageHeader
                ofStore
                title="Connect an account"
                back={{ href: '/admin/marketing/social', label: 'Social media' }}
            />
            <div role="group" aria-label="Network" className="grid gap-3 sm:grid-cols-2">
                {networks.map((option) => (
                    <button
                        key={option.id}
                        type="button"
                        aria-pressed={network?.id === option.id}
                        onClick={() => setNetwork(option)}
                        className={cn(
                            'rounded-xl border bg-card p-4 text-left shadow-sm outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50',
                            network?.id === option.id && 'border-foreground',
                        )}
                    >
                        <span className="font-semibold">{option.name}</span>
                        <span className="mt-1 block text-sm text-muted-foreground">{option.description}</span>
                    </button>
                ))}
            </div>
            {network && <AccountForm key={network.id} network={network} />}
            {network?.signs_in && <ReturnAddress address={address} />}
        </>
    );
}

function AccountForm({ network }: { network: Network }) {
    const form = useForm({
        network: network.id,
        settings: Object.fromEntries(network.settings.map((s) => [s.key, s.default ?? ''])) as Record<string, string>,
    });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/marketing/social/accounts', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Connect {network.name}</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-xl gap-4">
                    <SettingFields
                        settings={network.settings}
                        values={form.data.settings}
                        stored={[]}
                        errors={Object.fromEntries(network.settings.map((s) => [s.key, errors[`settings.${s.key}`]]))}
                        onChange={(values) => form.setData('settings', values)}
                    />
                    {(errors.settings || errors.network) && (
                        <p role="alert" className="text-sm text-destructive">
                            {errors.settings ?? errors.network}
                        </p>
                    )}
                    <Button className="w-fit" disabled={form.processing}>
                        {network.signs_in ? 'Continue' : 'Connect'}
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}
