import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, PageHeader } from '@/components/admin';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

interface Address {
    id: number;
    name: string;
    url: string;
    site_url: string;
}

interface Store extends Address {
    email: string;
    reply_to: string;
}

export default function Stores({ first, others }: { first: Address; others: Store[] }) {
    return (
        <>
            <PageHeader title="Stores">
                <EditDialog title="Add store" trigger={<Button>Add store</Button>}>
                    {(close) => <StoreForm close={close} />}
                </EditDialog>
            </PageHeader>
            <p className="max-w-prose text-sm text-muted-foreground">
                Run several storefronts from here. Each has its own address, products, collections, discounts, delivery
                rates and emails. Stock, customers, taxes, payments and staff are shared.
            </p>
            <Card>
                <CardContent>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Number</TableHead>
                                <TableHead>Name</TableHead>
                                <TableHead>Address</TableHead>
                                <TableHead>
                                    <span className="sr-only">Actions</span>
                                </TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            <TableRow>
                                <TableCell>{first.id}</TableCell>
                                <TableCell className="font-medium">{first.name}</TableCell>
                                <TableCell>{first.url}</TableCell>
                                <TableCell className="text-right text-muted-foreground">Set in .env</TableCell>
                            </TableRow>
                            {others.map((store) => (
                                <TableRow key={store.id}>
                                    <TableCell>{store.id}</TableCell>
                                    <TableCell className="font-medium">{store.name}</TableCell>
                                    <TableCell>{store.url}</TableCell>
                                    <TableCell className="text-right">
                                        <EditDialog
                                            title={store.name}
                                            trigger={
                                                <Button variant="ghost" size="sm">
                                                    Edit
                                                </Button>
                                            }
                                        >
                                            {(close) => <StoreForm store={store} close={close} />}
                                        </EditDialog>
                                        <Confirm
                                            label="Delete"
                                            question={`Delete ${store.name}?`}
                                            href={`/admin/stores/${store.id}`}
                                        />
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
        </>
    );
}

function StoreForm({ store, close }: { store?: Store; close: () => void }) {
    const form = useForm({
        name: store?.name ?? '',
        url: store?.url ?? '',
        site_url: store?.site_url ?? '',
        email: store?.email ?? '',
        reply_to: store?.reply_to ?? '',
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(store ? 'put' : 'post', `/admin/stores${store ? `/${store.id}` : ''}`, { onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Address"
                help="Its checkout is here. The domain has to point at this server and be in SLATE_DOMAIN too."
                type="url"
                placeholder="https://shop.example.com"
                required
                value={form.data.url}
                error={form.errors.url}
                onChange={(url) => form.setData('url', url)}
            />
            <TextField
                label="Address of the site"
                help="Only for a storefront that you host somewhere else."
                type="url"
                placeholder="https://www.example.com"
                value={form.data.site_url}
                error={form.errors.site_url}
                onChange={(url) => form.setData('site_url', url)}
            />
            <TextField
                label="Emails come from"
                help="Your email provider has to allow it. Leave it empty to use the first store's address."
                type="email"
                value={form.data.email}
                error={form.errors.email}
                onChange={(email) => form.setData('email', email)}
            />
            <TextField
                label="Replies go to"
                type="email"
                value={form.data.reply_to}
                error={form.errors.reply_to}
                onChange={(email) => form.setData('reply_to', email)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
