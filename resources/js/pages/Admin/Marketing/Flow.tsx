import { router, useForm } from '@inertiajs/react';
import { Mail } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader, Pager, Status } from '@/components/admin';
import { Select, SelectField, TextAreaField, TextField } from '@/components/field';
import { OnlyLogged, ResultCards } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import {
    describeDelay,
    type Flow as FlowData,
    flowDescriptions,
    flowNames,
    type Results,
    share,
    splitDelay,
    total,
} from '@/lib/marketing';
import type { Paginated } from '@/types';

interface Step {
    id: number;
    delay_minutes: number;
    subject: string;
    preview_text: string;
    heading: string;
    body: string;
    button: string;
    discount_code: string;
}

interface Message {
    id: number;
    email: string;
    subject: string;
    status: string;
    reason: string;
    order_id: number | null;
    sent_at: string | null;
    clicked_at: string | null;
    unsubscribed_at: string | null;
    created_at: string;
}

interface Props {
    flow: FlowData;
    steps: Step[];
    results: Results[];
    messages: Paginated<Message>;
    codes: string[];
    only_logged: boolean;
}

export default function Flow({ flow, steps, results, messages, codes, only_logged: onlyLogged }: Props) {
    const [refused, setRefused] = useState('');

    const save = (change: Partial<FlowData>) =>
        router.put(
            `/admin/marketing/flows/${flow.id}`,
            { active: flow.active, audience: flow.audience, ...change },
            {
                preserveScroll: true,
                onSuccess: () => setRefused(''),
                onError: (errors) => setRefused(Object.values(errors).join(' ')),
            },
        );

    return (
        <>
            <PageHeader
                title={flowNames[flow.kind] ?? flow.kind}
                description={flowDescriptions[flow.kind]}
                back={{ href: '/admin/marketing', label: 'Marketing' }}
            >
                <Status value={flow.active ? 'on' : 'off'} />
                <Button
                    variant={flow.active ? 'outline' : 'default'}
                    disabled={!flow.active && steps.length === 0}
                    onClick={() => save({ active: !flow.active })}
                >
                    {flow.active ? 'Switch off' : 'Switch on'}
                </Button>
            </PageHeader>
            {onlyLogged && <OnlyLogged />}
            {refused && <Notice tone="danger">{refused}</Notice>}
            <ResultCards results={total(results)} />
            <Card>
                <CardHeader>
                    <CardTitle>Who gets them</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl">
                    <SelectField
                        label="Shoppers who left their email address at checkout and"
                        value={flow.audience}
                        options={[
                            ['subscribers', 'agreed to marketing emails'],
                            ['everyone', "didn't unsubscribe"],
                        ]}
                        help={
                            flow.audience === 'everyone'
                                ? 'Many countries, such as those in the EU, only allow this for people who agreed. Check the rules where you sell.'
                                : 'Turn on "Ask at checkout" under Marketing, so that new shoppers can agree.'
                        }
                        onChange={(audience) => save({ audience: audience as FlowData['audience'] })}
                    />
                </CardContent>
            </Card>
            <Card>
                <CardHeader className="flex flex-wrap items-center justify-between gap-2">
                    <CardTitle>Emails</CardTitle>
                    <EditDialog
                        title="Add email"
                        trigger={
                            <Button variant="outline" size="sm">
                                Add email
                            </Button>
                        }
                    >
                        {(close) => <StepForm flow={flow} codes={codes} close={close} />}
                    </EditDialog>
                </CardHeader>
                <CardContent>
                    {steps.length === 0 ? (
                        <Empty icon={Mail} title="No emails yet">
                            Add at least one before you switch this on.
                        </Empty>
                    ) : (
                        <ol className="grid gap-3">
                            {steps.map((step) => (
                                <StepRow
                                    key={step.id}
                                    flow={flow}
                                    step={step}
                                    codes={codes}
                                    results={results.find((r) => r.step_id === step.id)}
                                />
                            ))}
                        </ol>
                    )}
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>Latest</CardTitle>
                </CardHeader>
                <CardContent className="grid gap-4">
                    {messages.data.length === 0 ? (
                        <Empty>Emails show up here once someone leaves a cart behind.</Empty>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>To</TableHead>
                                    <TableHead>Email</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>What came of it</TableHead>
                                    <TableHead>When</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {messages.data.map((message) => (
                                    <TableRow key={message.id}>
                                        <TableCell className="font-medium">{message.email}</TableCell>
                                        <TableCell>{message.subject}</TableCell>
                                        <TableCell>
                                            <Status value={message.status} />
                                        </TableCell>
                                        <TableCell className="whitespace-normal">
                                            <Outcome message={message} />
                                        </TableCell>
                                        <TableCell className="text-muted-foreground">
                                            {new Date(message.sent_at ?? message.created_at).toLocaleString()}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                    <Pager page={messages} />
                </CardContent>
            </Card>
        </>
    );
}

function Outcome({ message }: { message: Message }) {
    if (message.order_id) {
        return (
            <a href={`/admin/orders/${message.order_id}`} className="underline underline-offset-4">
                Ordered
            </a>
        );
    }

    if (message.unsubscribed_at) {
        return 'Unsubscribed';
    }

    return message.clicked_at ? 'Clicked' : message.reason;
}

function StepRow({ flow, step, codes, results }: { flow: FlowData; step: Step; codes: string[]; results?: Results }) {
    const [note, setNote] = useState('');

    const test = () =>
        router.post(
            `/admin/marketing/steps/${step.id}/tests`,
            {},
            {
                preserveScroll: true,
                onSuccess: () => setNote(''),
                onError: (errors) => setNote(Object.values(errors).join(' ')),
            },
        );

    return (
        <li className="grid gap-3 rounded-md border p-4 sm:flex sm:items-center">
            <div className="min-w-0 flex-1">
                <p className="text-xs text-muted-foreground">{describeDelay(step.delay_minutes)} after they left</p>
                <p className="font-medium">{step.subject}</p>
                <p className="text-sm text-muted-foreground">
                    {results
                        ? `${results.sent} sent, ${results.clicked} clicked (${share(results.clicked, results.sent)}), ${results.orders} ordered`
                        : 'Not sent in the last 30 days'}
                    {step.discount_code && `, with code ${step.discount_code}`}
                </p>
                {note && (
                    <p role="alert" className="mt-1 text-sm text-destructive">
                        {note}
                    </p>
                )}
            </div>
            <div className="flex flex-wrap gap-1">
                <EditDialog
                    title={step.subject}
                    trigger={
                        <Button variant="ghost" size="sm">
                            Preview
                        </Button>
                    }
                >
                    {() => (
                        <iframe
                            title={`Preview of ${step.subject}`}
                            src={`/admin/marketing/steps/${step.id}/preview`}
                            sandbox=""
                            className="h-[60vh] w-full rounded-md border bg-white"
                        />
                    )}
                </EditDialog>
                <Button variant="ghost" size="sm" onClick={test}>
                    Send me a test
                </Button>
                <EditDialog
                    title="Edit email"
                    trigger={
                        <Button variant="ghost" size="sm">
                            Edit
                        </Button>
                    }
                >
                    {(close) => <StepForm flow={flow} step={step} codes={codes} close={close} />}
                </EditDialog>
                <Confirm
                    label="Delete"
                    question={`Delete "${step.subject}"?`}
                    href={`/admin/marketing/steps/${step.id}`}
                />
            </div>
        </li>
    );
}

function StepForm({ flow, step, codes, close }: { flow: FlowData; step?: Step; codes: string[]; close: () => void }) {
    const [delay, setDelay] = useState(splitDelay(step?.delay_minutes ?? 1440));
    const form = useForm({
        delay_minutes: step?.delay_minutes ?? 1440,
        subject: step?.subject ?? '',
        preview_text: step?.preview_text ?? '',
        heading: step?.heading ?? '',
        body: step?.body ?? '',
        button: step?.button ?? 'Go to checkout',
        discount_code: step?.discount_code ?? '',
    });
    const { data, errors } = form;

    const wait = (amount: number, unit: number) => {
        setDelay({ amount, unit });
        form.setData('delay_minutes', Math.round(amount * unit));
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(
            step ? 'put' : 'post',
            step ? `/admin/marketing/steps/${step.id}` : `/admin/marketing/flows/${flow.id}/steps`,
            { preserveScroll: true, onSuccess: close },
        );
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <div className="grid grid-cols-[1fr_auto] items-end gap-2">
                <TextField
                    label="Send it after"
                    type="number"
                    min={1}
                    required
                    value={String(delay.amount)}
                    onChange={(value) => wait(Number(value), delay.unit)}
                />
                <div className="grid gap-1.5">
                    <Label className="sr-only" htmlFor="delay-unit">
                        Unit of time
                    </Label>
                    <Select
                        id="delay-unit"
                        value={String(delay.unit)}
                        options={[
                            ['1', 'minutes'],
                            ['60', 'hours'],
                            ['1440', 'days'],
                        ]}
                        onChange={(event) => wait(delay.amount, Number(event.target.value))}
                    />
                </div>
                <p
                    className={`col-span-2 text-xs ${errors.delay_minutes ? 'text-destructive' : 'text-muted-foreground'}`}
                >
                    {errors.delay_minutes ?? 'Counted from the last time they changed their cart. At least 15 minutes.'}
                </p>
            </div>
            <TextField
                label="Subject"
                required
                value={data.subject}
                error={errors.subject}
                onChange={(value) => form.setData('subject', value)}
            />
            <TextField
                label="Preview text"
                help="Mail apps show it after the subject."
                value={data.preview_text}
                error={errors.preview_text}
                onChange={(value) => form.setData('preview_text', value)}
            />
            <TextField
                label="Heading"
                required
                value={data.heading}
                error={errors.heading}
                onChange={(value) => form.setData('heading', value)}
            />
            <TextAreaField
                label="Text"
                help="The items in the cart come below it."
                value={data.body}
                error={errors.body}
                onChange={(value) => form.setData('body', value)}
            />
            <TextField
                label="Button"
                required
                value={data.button}
                error={errors.button}
                onChange={(value) => form.setData('button', value)}
            />
            <SelectField
                label="Discount code"
                help="Added to the cart when they come back. Everyone gets the same code, so it can end up on coupon sites."
                value={data.discount_code}
                error={errors.discount_code}
                options={[
                    ['', 'None'],
                    ...[...new Set([...codes, ...(data.discount_code ? [data.discount_code] : [])])].map(
                        (code): [string, string] => [code, code],
                    ),
                ]}
                onChange={(value) => form.setData('discount_code', value)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
