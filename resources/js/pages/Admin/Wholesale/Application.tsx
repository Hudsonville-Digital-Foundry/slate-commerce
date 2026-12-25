import { Link, useForm } from '@inertiajs/react';
import type { FormEvent, ReactNode } from 'react';

import { Confirm, EditDialog, Notice, PageHeader, Status } from '@/components/admin';
import { CheckField, SelectField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatDate } from '@/lib/money';
import { PaymentDaysField } from '@/components/wholesale';
import { type Application, type Company, listOptions, type PriceList } from '@/lib/wholesale';
import type { Customer } from '@/types';

interface Props {
    application: Application;
    price_lists: PriceList[];
    /** The list for a new account. */
    price_list_id: number | null;
    /** Whoever has this email address already. */
    customer?: Customer & { company?: Company | null };
}

export default function ShowApplication({ application, price_lists: lists, price_list_id: list, customer }: Props) {
    const { address, status } = application;
    const path = `/admin/wholesale/applications/${application.id}`;

    return (
        <>
            <PageHeader
                ofStore={application.store_id}
                title={application.name}
                description={`Applied ${formatDate(application.created_at)}`}
                back={{ href: '/admin/wholesale/applications', label: 'Applications' }}
            >
                <Status value={status === 'pending' ? 'waiting' : status} />
                <Confirm
                    label="Delete"
                    question="Delete this application? If you opened an account from it, you'll keep that."
                    href={path}
                />
            </PageHeader>
            {status !== 'approved' && customer?.company && (
                <Notice>
                    {application.email} buys for{' '}
                    <Link href={`/admin/wholesale/accounts/${customer.company.id}`}>{customer.company.name}</Link>{' '}
                    already. Remove them there before you approve this.
                </Notice>
            )}
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardContent>
                        <dl className="grid gap-4 text-sm sm:grid-cols-2">
                            <Fact label="Person">
                                {`${address.first_name} ${address.last_name}`}
                                {customer && (
                                    <Link href={`/admin/customers/${customer.id}`} className="block underline">
                                        Customer already
                                    </Link>
                                )}
                            </Fact>
                            <Fact label="Email">
                                <a href={`mailto:${application.email}`} className="break-all underline">
                                    {application.email}
                                </a>
                            </Fact>
                            <Fact label="Phone">{address.phone}</Fact>
                            <Fact label="Website">{application.website}</Fact>
                            <Fact label="Address">
                                {[
                                    address.address1,
                                    address.address2,
                                    [address.city, address.region, address.postal_code].filter(Boolean).join(', '),
                                    address.country,
                                ]
                                    .filter(Boolean)
                                    .map((line) => (
                                        <span key={line} className="block">
                                            {line}
                                        </span>
                                    ))}
                            </Fact>
                            <Fact label="Tax certificate">{application.tax_certificate}</Fact>
                            <div className="sm:col-span-2">
                                <Fact label="Message">
                                    {application.message && (
                                        <span className="break-words whitespace-pre-line">{application.message}</span>
                                    )}
                                </Fact>
                            </div>
                        </dl>
                    </CardContent>
                </Card>
                <div className="grid gap-6">
                    {status !== 'pending' && <Decision application={application} />}
                    {status !== 'approved' && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>{status === 'declined' ? 'Approve after all' : 'Decide'}</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="grid gap-3">
                                <ApprovalForm path={path} application={application} lists={lists} list={list} />
                                {status === 'pending' && (
                                    <EditDialog
                                        title={`Decline ${application.name}`}
                                        trigger={<Button variant="outline">Decline</Button>}
                                    >
                                        {(close) => <RejectionForm path={path} close={close} />}
                                    </EditDialog>
                                )}
                            </CardContent>
                        </Card>
                    )}
                </div>
            </div>
        </>
    );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div>
            <dt className="text-muted-foreground">{label}</dt>
            <dd>{children || 'Not given'}</dd>
        </div>
    );
}

function Decision({ application }: { application: Application }) {
    return (
        <Card>
            <CardContent className="grid gap-2 text-sm">
                <p>
                    {application.status === 'approved' ? 'Approved' : 'Declined'}
                    {application.user && ` by ${application.user.name}`}, {formatDate(application.decided_at)}
                </p>
                {application.company && (
                    <Link href={`/admin/wholesale/accounts/${application.company.id}`} className="underline">
                        Open the account
                    </Link>
                )}
                {application.reply && (
                    <div className="border-l-2 pl-3">
                        <p className="text-muted-foreground">Your message</p>
                        <p className="break-words whitespace-pre-line">{application.reply}</p>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

function ApprovalForm({
    path,
    application,
    lists,
    list,
}: {
    path: string;
    application: Application;
    lists: PriceList[];
    list: number | null;
}) {
    const form = useForm({
        name: application.name,
        price_list_id: list,
        tax_exempt: false,
        tax_certificate: application.tax_certificate,
        payment_days: 0,
        reply: '',
    });
    const { data } = form;
    const errors = form.errors as Partial<Record<string, string>>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`${path}/approval`);
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Business name"
                required
                value={data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <SelectField
                label="Price list"
                value={String(data.price_list_id ?? '')}
                error={errors.price_list_id}
                options={listOptions(lists)}
                onChange={(id) => form.setData('price_list_id', id ? Number(id) : null)}
            />
            <CheckField
                label="Doesn't pay sales tax"
                help="Turn this on once you've checked their certificate."
                checked={data.tax_exempt}
                onChange={(exempt) => form.setData('tax_exempt', exempt)}
            />
            {data.tax_exempt && (
                <TextField
                    label="Certificate number"
                    value={data.tax_certificate}
                    error={errors.tax_certificate}
                    onChange={(certificate) => form.setData('tax_certificate', certificate)}
                />
            )}
            <PaymentDaysField
                value={data.payment_days}
                error={errors.payment_days}
                onChange={(days) => form.setData('payment_days', days)}
            />
            <TextAreaField
                label="Message to them (optional)"
                help="We'll put it in the email that tells them their account is ready."
                value={data.reply}
                error={errors.reply}
                onChange={(reply) => form.setData('reply', reply)}
            />
            {(errors.application ?? errors.email) && (
                <p role="alert" className="text-sm text-destructive">
                    {errors.application ?? errors.email}
                </p>
            )}
            <Button disabled={form.processing}>Approve</Button>
        </form>
    );
}

function RejectionForm({ path, close }: { path: string; close: () => void }) {
    const form = useForm({ reply: '', tell: true });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`${path}/rejection`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <CheckField
                label="Email them about it"
                checked={form.data.tell}
                onChange={(tell) => form.setData('tell', tell)}
            />
            <TextAreaField
                label={form.data.tell ? 'Message to them (optional)' : 'Reason, for staff (optional)'}
                value={form.data.reply}
                error={form.errors.reply}
                onChange={(reply) => form.setData('reply', reply)}
            />
            <Button disabled={form.processing}>Decline</Button>
        </form>
    );
}
