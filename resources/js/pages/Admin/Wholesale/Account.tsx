import { Link, router, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Empty, PageHeader, Pager } from '@/components/admin';
import { TextField } from '@/components/field';
import { OrdersTable } from '@/components/orders-table';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { CompanyForm } from '@/components/wholesale';
import { type Company, describeList, type PriceList } from '@/lib/wholesale';
import type { Customer, Order, Paginated } from '@/types';

interface Props {
    company: Company & { customers: Customer[] };
    orders: Paginated<Order>;
    price_lists: PriceList[];
}

export default function Account({ company, orders, price_lists: lists }: Props) {
    const path = `/admin/wholesale/accounts/${company.id}`;
    const list = lists.find(({ id }) => id === company.price_list_id);

    return (
        <>
            <PageHeader title={company.name} back={{ href: '/admin/wholesale', label: 'Wholesale' }}>
                <Confirm label="Delete" question={`Delete ${company.name}?`} href={path} />
            </PageHeader>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <div className="grid gap-6 lg:col-span-2">
                    <Card>
                        <CardHeader className="flex flex-wrap items-center justify-between gap-2">
                            <CardTitle>
                                <h2>People who order</h2>
                            </CardTitle>
                            <EditDialog
                                title="Add a person"
                                trigger={
                                    <Button variant="outline" size="sm">
                                        Add person
                                    </Button>
                                }
                            >
                                {(close) => <PersonForm path={path} close={close} />}
                            </EditDialog>
                        </CardHeader>
                        <CardContent>
                            {company.customers.length === 0 ? (
                                <Empty>
                                    Add the email address of everyone who orders. They sign in with it to see their
                                    prices.
                                </Empty>
                            ) : (
                                <ul className="grid gap-1 text-sm">
                                    {company.customers.map((person) => (
                                        <li key={person.id} className="flex items-center justify-between gap-3">
                                            <Link
                                                href={`/admin/customers/${person.id}`}
                                                className="min-w-0 underline-offset-4 hover:underline"
                                            >
                                                <span className="font-medium">
                                                    {`${person.first_name} ${person.last_name}`.trim()}
                                                </span>{' '}
                                                <span className="break-all text-muted-foreground">{person.email}</span>
                                            </Link>
                                            <Link
                                                href={`/admin/orders/create?customer=${person.id}`}
                                                className="ml-auto shrink-0 underline underline-offset-4"
                                            >
                                                Enter an order
                                            </Link>
                                            <Confirm
                                                label="Remove"
                                                question="Remove this person? They stay a customer, and pay the usual prices."
                                                href={`${path}/people/${person.id}`}
                                            />
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Orders</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4">
                            {orders.data.length > 0 ? (
                                <OrdersTable orders={orders.data} compact />
                            ) : (
                                <Empty>No orders yet.</Empty>
                            )}
                            <Pager page={orders} />
                        </CardContent>
                    </Card>
                </div>
                <div className="grid gap-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Prices</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid justify-items-start gap-3 text-sm">
                            {list ? (
                                <p>
                                    <Link
                                        href={`/admin/wholesale/price-lists/${list.id}`}
                                        className="font-medium underline"
                                    >
                                        {list.name}
                                    </Link>
                                    <span className="block text-muted-foreground">
                                        {describeList({
                                            ...list,
                                            based_on: lists.find(({ id }) => id === list.based_on_id),
                                        })}
                                    </span>
                                </p>
                            ) : (
                                <p>Pays what everyone pays.</p>
                            )}
                            {!list?.based_on_id && <OwnPrices path={path} list={list} />}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardContent>
                            <CompanyForm key={company.price_list_id} company={company} lists={lists} />
                        </CardContent>
                    </Card>
                </div>
            </div>
        </>
    );
}

function OwnPrices({ path, list }: { path: string; list?: PriceList }) {
    const [busy, setBusy] = useState(false);

    return (
        <>
            <p className="text-muted-foreground">
                {list
                    ? `To change something for this business only, give it its own list. It keeps following ${list.name} for the rest.`
                    : 'Give this business its own list to change its prices.'}
            </p>
            <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() =>
                    router.post(
                        `${path}/price-list`,
                        {},
                        { onStart: () => setBusy(true), onFinish: () => setBusy(false) },
                    )
                }
            >
                Give it its own prices
            </Button>
        </>
    );
}

function PersonForm({ path, close }: { path: string; close: () => void }) {
    const form = useForm({ email: '', first_name: '', last_name: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`${path}/people`, { preserveScroll: true, onSuccess: close });
    };

    const field = (key: 'email' | 'first_name' | 'last_name', label: string, type = 'text') => (
        <TextField
            label={label}
            type={type}
            required={key === 'email'}
            value={form.data[key]}
            error={form.errors[key]}
            onChange={(value) => form.setData(key, value)}
        />
    );

    return (
        <form onSubmit={submit} className="grid gap-4">
            {field('email', 'Email', 'email')}
            {field('first_name', 'First name')}
            {field('last_name', 'Last name')}
            <p className="text-sm text-muted-foreground">
                Slate doesn&apos;t email them. Tell them to sign in to your shop with this address.
            </p>
            <Button disabled={form.processing}>Add person</Button>
        </form>
    );
}
