import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PageHeader } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';

interface Settings {
    product_path: string;
    stock_counts: 'never' | 'low' | 'always';
    low_stock: number;
}

export default function WebsiteSettings({ settings }: { settings: Settings }) {
    const { store } = usePage().props;

    return (
        <>
            <PageHeader ofStore title="Website settings" />
            <SettingsForm key={store.id} settings={settings} />
            <Elsewhere />
        </>
    );
}

function SettingsForm({ settings }: { settings: Settings }) {
    const form = useForm(settings);
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/website/settings', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Products on your site</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-xl gap-5">
                    <TextField
                        label="Product page address"
                        help="Where your site shows a product, for previews and links in campaigns. {handle} stands for the product."
                        required
                        value={data.product_path}
                        error={errors.product_path}
                        onChange={(value) => form.setData('product_path', value)}
                    />
                    <SelectField
                        label="Show how many are left"
                        help="Shoppers always see whether they can buy something. You can also tell them how many you have."
                        value={data.stock_counts}
                        error={errors.stock_counts}
                        options={[
                            ['never', 'Never'],
                            ['low', 'When there are only a few'],
                            ['always', 'Always'],
                        ]}
                        onChange={(value) => form.setData('stock_counts', value as Settings['stock_counts'])}
                    />
                    {data.stock_counts === 'low' && (
                        <TextField
                            label="From how many"
                            help="With 5, shoppers see the number once there are 5 or fewer."
                            type="number"
                            min={1}
                            max={1000}
                            required
                            value={String(data.low_stock)}
                            error={errors.low_stock}
                            onChange={(value) => form.setData('low_stock', Number(value))}
                        />
                    )}
                    <Button className="w-fit" disabled={form.processing || !form.isDirty}>
                        Save
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

/** Points to what is about the site too, but belongs with something else. */
function Elsewhere() {
    const can = useCan();
    const links = [
        can('stores.manage') && {
            to: '/admin/stores',
            label: 'Name and address of your site',
            about: "Every store has its own, so you'll find them with your stores.",
        },
        can('marketing.view') && {
            to: '/admin/marketing/settings',
            label: 'Email signup form',
            about: 'You set it up with the rest of your marketing emails.',
        },
    ].filter((link) => link !== false);

    if (links.length === 0) {
        return null;
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Looking for something else?</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <ul className="grid gap-3 text-sm">
                    {links.map(({ to, label, about }) => (
                        <li key={to}>
                            <Link href={to} className="font-medium underline underline-offset-4">
                                {label}
                            </Link>
                            <p className="text-muted-foreground">{about}</p>
                        </li>
                    ))}
                </ul>
            </CardContent>
        </Card>
    );
}
