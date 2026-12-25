import { useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Confirm, Notice, PageHeader } from '@/components/admin';
import { type Setting, SettingFields } from '@/components/settings';
import { ReturnAddress } from '@/components/social';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { SocialAccount } from '@/lib/social';

interface Props {
    account: SocialAccount;
    /** Whether the owner has signed in, or didn't have to. */
    connected: boolean;
    info: { name: string; settings: Setting[] };
    values: Record<string, string>;
    stored: string[];
    signs_in: boolean;
    return_address: string;
}

export default function Account(props: Props) {
    const { account, connected, info, signs_in: signsIn, return_address: address } = props;
    const { flash } = usePage();
    const path = `/admin/marketing/social/accounts/${account.id}`;
    const problem = flash.problem ?? account.problem;

    return (
        <>
            <PageHeader
                ofStore={account.store_id}
                title={account.name}
                description={connected ? info.name : 'Not connected yet'}
                back={{ href: '/admin/marketing/social', label: 'Social media' }}
            >
                <Confirm label="Disconnect" question={`Disconnect ${account.name}?`} href={path} />
            </PageHeader>
            {problem && <Notice tone="danger">{problem}</Notice>}
            {signsIn && (
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Sign in</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-4">
                        <p className="text-sm">
                            {connected
                                ? 'Sign in again if Slate can no longer post here.'
                                : `Sign in to ${info.name} to let Slate post there. Slate only posts what you write.`}
                        </p>
                        <Button asChild className="w-fit" variant={connected && !problem ? 'outline' : 'default'}>
                            {/* This leaves the admin, so it can't be an Inertia visit. */}
                            <a href={`${path}/sign-in`}>Sign in to {info.name}</a>
                        </Button>
                    </CardContent>
                </Card>
            )}
            <Settings {...props} path={path} />
            {signsIn && !connected && <ReturnAddress address={address} />}
        </>
    );
}

function Settings({ info, values, stored, path }: Props & { path: string }) {
    const form = useForm({ settings: values });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(path, { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Settings</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-xl gap-4">
                    <SettingFields
                        settings={info.settings}
                        values={form.data.settings}
                        stored={stored}
                        errors={Object.fromEntries(info.settings.map((s) => [s.key, errors[`settings.${s.key}`]]))}
                        onChange={(next) => form.setData('settings', next)}
                    />
                    {errors.settings && (
                        <p role="alert" className="text-sm text-destructive">
                            {errors.settings}
                        </p>
                    )}
                    <Button className="w-fit" disabled={form.processing}>
                        Save
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}
