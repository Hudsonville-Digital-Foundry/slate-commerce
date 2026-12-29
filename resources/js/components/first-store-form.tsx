import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';

export interface FirstStore {
    id: number;
    name: string;
    url: string;
    site_url: string;
    reply_to: string;
    /** Whether .env on the server still has its name and the address of its site. */
    in_env: boolean;
}

export function FirstStoreForm({ store, close }: { store: FirstStore; close?: () => void }) {
    const form = useForm({ name: store.name, site_url: store.site_url, reply_to: store.reply_to });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/stores/${store.id}`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            {store.in_env && (
                <p className="text-sm text-muted-foreground">
                    The name and the site&rsquo;s address come from the file .env on your server right now. Once you
                    save them here, Slate stops reading them there.
                </p>
            )}
            <TextField
                label="Name"
                help="Shoppers see it on your site, at checkout, and in emails."
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Address"
                help="People check out here, and it's where this admin is. To change it, you need to be on the server."
                value={store.url}
                disabled
                onChange={() => {}}
            />
            <TextField
                label="Address of the site"
                help="Only for a storefront that you host somewhere else. Leave it empty when Slate shows your site."
                type="url"
                placeholder="https://www.example.com"
                value={form.data.site_url}
                error={form.errors.site_url}
                onChange={(url) => form.setData('site_url', url)}
            />
            <TextField
                label="Replies go to"
                help="Where it lands when someone answers one of your emails. Leave it empty to use the address they came from."
                type="email"
                value={form.data.reply_to}
                error={form.errors.reply_to}
                onChange={(email) => form.setData('reply_to', email)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
