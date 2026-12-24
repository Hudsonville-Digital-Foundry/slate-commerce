import { Link, useForm } from '@inertiajs/react';
import { ClipboardList, SearchX } from 'lucide-react';
import type { FormEvent } from 'react';

import { EditDialog, Empty, Notice, PageHeader, Pager, Search, Status } from '@/components/admin';
import { CheckField, Select, SelectField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate } from '@/lib/money';
import { type Application, listOptions, type PriceList, type WholesaleSettings } from '@/lib/wholesale';
import type { Paginated } from '@/types';

interface Props {
    applications: Paginated<Application>;
    settings: WholesaleSettings;
    price_lists: PriceList[];
    filters: { search: string; status: string };
}

export default function Applications({ applications, settings, price_lists: lists, filters }: Props) {
    const filtered = Object.values(filters).some(Boolean);

    return (
        <>
            <PageHeader
                title="Applications"
                description="Businesses that want to buy from you at wholesale prices."
                back={{ href: '/admin/wholesale', label: 'Wholesale' }}
            >
                <EditDialog title="Application form" trigger={<Button variant="outline">Form settings</Button>}>
                    {(close) => <SettingsForm settings={settings} lists={lists} close={close} />}
                </EditDialog>
            </PageHeader>
            {!settings.takes_applications && (
                <Notice tone="info">Your shop has no application form yet. Turn it on in the form settings.</Notice>
            )}
            <Search path="/admin/wholesale/applications" placeholder="Business or email" filters={filters}>
                <Select
                    name="status"
                    aria-label="Status"
                    defaultValue={filters.status}
                    options={[
                        ['', 'Any status'],
                        ['pending', 'Waiting'],
                        ['approved', 'Approved'],
                        ['declined', 'Declined'],
                    ]}
                />
            </Search>
            {applications.data.length === 0 ? (
                <Empty
                    icon={filtered ? SearchX : ClipboardList}
                    title={filtered ? 'No applications match' : 'No applications yet'}
                >
                    {filtered
                        ? 'Try another search, or clear the filters.'
                        : 'When a business fills in the form in your shop, you decide here.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Business</TableHead>
                                    <TableHead>Person</TableHead>
                                    <TableHead>Place</TableHead>
                                    <TableHead>Applied</TableHead>
                                    <TableHead>Status</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {applications.data.map(({ id, name, address, created_at: applied, status }) => (
                                    <TableRow key={id}>
                                        <TableCell className="font-medium">
                                            <Link
                                                href={`/admin/wholesale/applications/${id}`}
                                                className="underline-offset-4 hover:underline"
                                            >
                                                {name}
                                            </Link>
                                        </TableCell>
                                        <TableCell>{`${address.first_name} ${address.last_name}`}</TableCell>
                                        <TableCell>
                                            {[address.city, address.region].filter(Boolean).join(', ')}
                                        </TableCell>
                                        <TableCell>{formatDate(applied)}</TableCell>
                                        <TableCell>
                                            <Status value={status === 'pending' ? 'waiting' : status} />
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={applications} />
        </>
    );
}

function SettingsForm({
    settings,
    lists,
    close,
}: {
    settings: WholesaleSettings;
    lists: PriceList[];
    close: () => void;
}) {
    const form = useForm({ ...settings });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/wholesale/applications/settings', { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <CheckField
                label="Businesses can apply in your shop"
                help="A shop that is built ahead of time shows the form after you build it again."
                checked={data.takes_applications}
                onChange={(takes) => form.setData('takes_applications', takes)}
            />
            <TextAreaField
                label="Text above the form"
                value={data.introduction}
                error={errors.introduction}
                onChange={(introduction) => form.setData('introduction', introduction)}
            />
            <TextField
                label="Email about new applications"
                help="Replies from businesses go here too. Leave it empty to only see them in Slate."
                type="email"
                value={data.notify_email}
                error={errors.notify_email}
                onChange={(email) => form.setData('notify_email', email)}
            />
            <SelectField
                label="Default price list"
                help="Chosen for you when you approve a business. You can change it each time."
                value={String(data.price_list_id ?? '')}
                error={errors.price_list_id}
                options={listOptions(lists)}
                onChange={(id) => form.setData('price_list_id', id ? Number(id) : null)}
            />
            <Button disabled={form.processing || !form.isDirty}>Save</Button>
        </form>
    );
}
