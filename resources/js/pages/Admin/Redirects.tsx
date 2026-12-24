import { useForm } from '@inertiajs/react';
import { SearchX, Signpost } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, PageHeader, Pager, Search } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import type { Paginated } from '@/types';

interface Redirect {
    id: number;
    path: string;
    target: string;
}

type Platform = 'shopify' | 'woocommerce';
type Usual = Record<Platform, { from: string; to: string }[]>;

interface Props {
    redirects: Paginated<Redirect>;
    filters: { search: string };
    usual: Usual;
}

export default function Redirects({ redirects, filters, usual }: Props) {
    const buttons = (
        <>
            <EditDialog
                title="Add usual redirects"
                trigger={<Button variant="outline">Coming from another platform?</Button>}
            >
                {(close) => <UsualForm usual={usual} close={close} />}
            </EditDialog>
            <EditDialog title="Add redirect" trigger={<Button>Add redirect</Button>}>
                {(close) => <RedirectForm close={close} />}
            </EditDialog>
        </>
    );
    const unused = redirects.data.length === 0 && !filters.search;

    return (
        <>
            <PageHeader ofStore title="Redirects" description="Keep links to your old store's pages working.">
                {!unused && buttons}
            </PageHeader>
            {!unused && <Search path="/admin/redirects" placeholder="Part of an address" filters={filters} />}
            {redirects.data.length === 0 ? (
                <Empty
                    icon={unused ? Signpost : SearchX}
                    title={unused ? 'No redirects yet' : 'No redirects match'}
                    action={unused && buttons}
                >
                    {unused
                        ? 'When you move to Slate, links and search results still lead to your old addresses. A redirect sends visitors on to the right page.'
                        : 'Try another part of the address.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Old address</TableHead>
                                    <TableHead>New address</TableHead>
                                    <TableHead>
                                        <span className="sr-only">Actions</span>
                                    </TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {redirects.data.map((redirect) => (
                                    <TableRow key={redirect.id}>
                                        <TableCell className="font-medium break-all whitespace-normal">
                                            {redirect.path}
                                        </TableCell>
                                        <TableCell className="break-all whitespace-normal">{redirect.target}</TableCell>
                                        <TableCell className="text-right">
                                            <EditDialog
                                                title="Edit redirect"
                                                trigger={
                                                    <Button variant="ghost" size="sm">
                                                        Edit
                                                    </Button>
                                                }
                                            >
                                                {(close) => <RedirectForm redirect={redirect} close={close} />}
                                            </EditDialog>
                                            <Confirm
                                                label="Delete"
                                                question={`Delete the redirect from ${redirect.path}?`}
                                                href={`/admin/redirects/${redirect.id}`}
                                            />
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={redirects} />
        </>
    );
}

function RedirectForm({ redirect, close }: { redirect?: Redirect; close: () => void }) {
    const form = useForm({ from: redirect?.path ?? '', to: redirect?.target ?? '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(redirect ? 'put' : 'post', `/admin/redirects${redirect ? `/${redirect.id}` : ''}`, {
            preserveScroll: true,
            onSuccess: close,
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Old address"
                placeholder="/product/stoneware-mug"
                help="Use * for a part that can be anything, such as /product/*."
                required
                value={form.data.from}
                error={form.errors.from}
                onChange={(from) => form.setData('from', from)}
            />
            <TextField
                label="New address"
                placeholder="/products/stoneware-mug"
                help="A * here becomes what it stood for in the old address. Start with https:// for another site."
                required
                value={form.data.to}
                error={form.errors.to}
                onChange={(to) => form.setData('to', to)}
            />
            <p className="text-xs text-muted-foreground">
                A redirect only works when your site has no page at the old address.
            </p>
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}

function UsualForm({ usual, close }: { usual: Usual; close: () => void }) {
    const form = useForm<{ platform: Platform }>({ platform: 'shopify' });
    // Rules that clash with the merchant's own are reported about the new address...
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/redirects/usual', { onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <SelectField
                label="Your old platform"
                value={form.data.platform}
                error={errors.platform ?? errors.to}
                options={[
                    ['shopify', 'Shopify'],
                    ['woocommerce', 'WooCommerce'],
                ]}
                onChange={(platform) => form.setData('platform', platform as Platform)}
            />
            <ul className="grid gap-1 text-sm">
                {usual[form.data.platform].map(({ from, to }) => (
                    <li key={from}>
                        <code>{from}</code> to <code>{to}</code>
                    </li>
                ))}
            </ul>
            <p className="text-xs text-muted-foreground">
                These fit a site with the addresses of Slate&apos;s Astro starter. Skip them if you sell with the
                WordPress plugin, which keeps WooCommerce&apos;s addresses.
            </p>
            <Button disabled={form.processing}>Add these</Button>
        </form>
    );
}
