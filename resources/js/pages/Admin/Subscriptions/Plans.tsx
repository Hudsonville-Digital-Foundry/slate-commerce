import { useForm } from '@inertiajs/react';
import { Repeat } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, PageHeader } from '@/components/admin';
import { CheckField, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { describePlan } from '@/lib/subscriptions';
import type { SubscriptionPlan } from '@/types';

interface Props {
    plans: SubscriptionPlan[];
    /** How many products have each plan. */
    products: Record<number, number>;
}

export default function Plans({ plans, products }: Props) {
    return (
        <>
            <PageHeader
                title="Plans"
                description="How often shoppers can get something, and what they save."
                back={{ href: '/admin/subscriptions', label: 'Subscriptions' }}
            >
                <EditDialog title="Add plan" trigger={<Button>Add plan</Button>}>
                    {(close) => <PlanForm close={close} />}
                </EditDialog>
            </PageHeader>
            {plans.length === 0 ? (
                <Empty icon={Repeat} title="No plans yet">
                    Add one, such as every month with 10% off. Then open a product, and choose the plans that it comes
                    with.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Plan</TableHead>
                                    <TableHead>What it does</TableHead>
                                    <TableHead>Products</TableHead>
                                    <TableHead>
                                        <span className="sr-only">Actions</span>
                                    </TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {plans.map((plan) => (
                                    <TableRow key={plan.id}>
                                        <TableCell className="font-medium">{plan.name}</TableCell>
                                        <TableCell className="whitespace-normal">{describePlan(plan)}</TableCell>
                                        <TableCell>{products[plan.id] ?? 0}</TableCell>
                                        <TableCell className="text-right">
                                            <EditDialog
                                                title={plan.name}
                                                trigger={
                                                    <Button variant="ghost" size="sm">
                                                        Edit
                                                    </Button>
                                                }
                                            >
                                                {(close) => <PlanForm plan={plan} close={close} />}
                                            </EditDialog>
                                            <Confirm
                                                label="Delete"
                                                question={`Delete ${plan.name}? Customers who have it keep getting their orders.`}
                                                href={`/admin/subscription-plans/${plan.id}`}
                                            />
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
        </>
    );
}

function PlanForm({ plan, close }: { plan?: SubscriptionPlan; close: () => void }) {
    const form = useForm({
        name: plan?.name ?? '',
        unit: plan?.unit ?? 'month',
        count: plan?.count ?? 1,
        percent_off: plan?.percent_off ?? 0,
        active: plan?.active ?? true,
    });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        const options = { preserveScroll: true, onSuccess: close };

        if (plan) {
            form.put(`/admin/subscription-plans/${plan.id}`, options);
        } else {
            form.post('/admin/subscription-plans', options);
        }
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                help="Shoppers see this, such as Every month."
                required
                maxLength={100}
                value={data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <div className="grid grid-cols-2 gap-4">
                <TextField
                    label="Every"
                    type="number"
                    min={1}
                    max={365}
                    required
                    value={String(data.count)}
                    error={errors.count}
                    onChange={(count) => form.setData('count', Math.round(Number(count)))}
                />
                <SelectField
                    label="Unit"
                    value={data.unit}
                    error={errors.unit}
                    options={[
                        ['day', 'Days'],
                        ['week', 'Weeks'],
                        ['month', 'Months'],
                        ['year', 'Years'],
                    ]}
                    onChange={(unit) => form.setData('unit', unit)}
                />
            </div>
            <TextField
                label="Percent off"
                help="What subscribers save on every order, or 0."
                type="number"
                min={0}
                max={99}
                step="0.01"
                value={String(data.percent_off / 100)}
                error={errors.percent_off}
                onChange={(percent) => form.setData('percent_off', Math.round(Number(percent) * 100))}
            />
            <CheckField
                label="Open to new subscribers"
                checked={data.active}
                onChange={(active) => form.setData('active', active)}
            />
            {plan && (
                <p className="text-xs text-muted-foreground">
                    Customers who already have this plan keep the price and the rhythm that they agreed to.
                </p>
            )}
            <Button disabled={form.processing || (plan && !form.isDirty)}>Save</Button>
        </form>
    );
}
