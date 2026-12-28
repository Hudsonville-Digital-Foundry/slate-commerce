import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, PageHeader } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

interface Address {
    id: number;
    name: string;
    url: string;
    site_url: string;
}

interface FirstStore extends Address {
    reply_to: string;
    /** Whether .env on the server still has its name and the address of its site. */
    in_env: boolean;
}

interface Store extends Address {
    email: string;
    reply_to: string;
    price_list_id: number | null;
}

interface PriceList {
    id: number;
    name: string;
}

interface Props {
    first: FirstStore;
    others: Store[];
    price_lists: PriceList[];
}

export default function Stores({ first, others, price_lists: priceLists }: Props) {
    return (
        <>
            <PageHeader title="Stores">
                <EditDialog title="Add store" trigger={<Button>Add store</Button>}>
                    {(close) => <StoreForm priceLists={priceLists} close={close} />}
                </EditDialog>
            </PageHeader>
            <p className="max-w-prose text-sm text-muted-foreground">
                Run several storefronts from here. Each has its own address, products, collections, discounts, delivery
                rates, and emails. They share your stock, customers, taxes, payments, and staff.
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
                                <TableCell className="text-right">
                                    <EditDialog
                                        title={first.name}
                                        trigger={
                                            <Button variant="ghost" size="sm">
                                                Edit
                                            </Button>
                                        }
                                    >
                                        {(close) => <FirstStoreForm store={first} close={close} />}
                                    </EditDialog>
                                </TableCell>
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
                                            {(close) => (
                                                <StoreForm store={store} priceLists={priceLists} close={close} />
                                            )}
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

function FirstStoreForm({ store, close }: { store: FirstStore; close: () => void }) {
    const form = useForm({ name: store.name, site_url: store.site_url, reply_to: store.reply_to });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/stores/${store.id}`, { onSuccess: close });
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

function StoreForm({ store, priceLists, close }: { store?: Store; priceLists: PriceList[]; close: () => void }) {
    const form = useForm({
        name: store?.name ?? '',
        url: store?.url ?? '',
        site_url: store?.site_url ?? '',
        email: store?.email ?? '',
        reply_to: store?.reply_to ?? '',
        price_list_id: store?.price_list_id ?? null,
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
                help="People check out here. Point the domain at this server, and add it to SLATE_DOMAIN too."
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
            <SelectField
                label="Prices"
                help="Pick a price list if this store charges something else. You make those under Wholesale, where you also decide whether discount codes work with them."
                value={String(form.data.price_list_id ?? '')}
                error={form.errors.price_list_id}
                options={[
                    ['', 'The usual prices'],
                    ...priceLists.map(({ id, name }): [string, string] => [String(id), name]),
                ]}
                onChange={(id) => form.setData('price_list_id', id === '' ? null : Number(id))}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
