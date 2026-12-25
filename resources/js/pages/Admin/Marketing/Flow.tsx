import { Link, router, useForm } from '@inertiajs/react';
import { Mail } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader, Pager, Status } from '@/components/admin';
import { CheckField, Select, SelectField, TextAreaField, TextField } from '@/components/field';
import { OnlyLogged, Outcome, ResultCards } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import {
    describeDelay,
    describeFlow,
    type Flow as FlowData,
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
    shows_products: boolean;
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

interface Wanted {
    product_id: number;
    title: string;
    variant_title: string;
    people: number;
}

interface Props {
    flow: FlowData;
    steps: Step[];
    results: Results[];
    messages: Paginated<Message>;
    codes: string[];
    /** What most people wait for, when this is about products that are back in stock. */
    wanted: Wanted[];
    only_logged: boolean;
}

export default function Flow({ flow, steps, results, messages, codes, wanted, only_logged: onlyLogged }: Props) {
    const kind = describeFlow(flow.kind);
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
                ofStore={flow.store_id}
                title={kind.name}
                description={kind.description}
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
                    <CardTitle>{flow.kind === 'back_in_stock' ? 'Who waits for what' : 'Who gets them'}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl">
                    {flow.kind === 'back_in_stock' && <WaitingFor wanted={wanted} />}
                    {flow.kind === 'welcome' && (
                        <p className="text-sm text-muted-foreground">
                            People who agree to marketing emails from now on: at checkout, in their account or with the
                            form on your storefront. Nobody is welcomed twice.
                        </p>
                    )}
                    {kind.who && (
                        <SelectField
                            label={kind.who}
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
                    )}
                </CardContent>
            </Card>
            <Card>
                <CardHeader className="flex flex-wrap items-center justify-between gap-2">
                    <CardTitle>Emails</CardTitle>
                    {(flow.kind !== 'back_in_stock' || steps.length === 0) && (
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
                    )}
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
                        <Empty>Emails show up here once {kind.empty}.</Empty>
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

function WaitingFor({ wanted }: { wanted: Wanted[] }) {
    if (wanted.length === 0) {
        return (
            <p className="text-sm text-muted-foreground">
                Nobody waits for a product now. Shoppers can ask on the page of a product that is sold out, when this is
                on and your storefront offers it. They get one email, also if they never agreed to marketing emails.
            </p>
        );
    }

    return (
        <ul className="grid gap-2 text-sm">
            {wanted.map((each) => (
                <li key={`${each.product_id} ${each.variant_title}`} className="flex justify-between gap-4">
                    <Link
                        href={`/admin/products/${each.product_id}`}
                        className="font-medium underline-offset-4 hover:underline"
                    >
                        {each.title}
                        {each.variant_title && ` (${each.variant_title})`}
                    </Link>
                    <span className="text-muted-foreground tabular-nums">
                        {each.people === 1 ? '1 person' : `${each.people.toLocaleString()} people`}
                    </span>
                </li>
            ))}
        </ul>
    );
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
                <p className="text-xs text-muted-foreground">
                    {flow.kind === 'back_in_stock'
                        ? "As soon as it's back"
                        : `${describeDelay(step.delay_minutes)} ${describeFlow(flow.kind).after}`}
                </p>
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
    const kind = describeFlow(flow.kind);
    const [delay, setDelay] = useState(splitDelay(step?.delay_minutes ?? 1440));
    const form = useForm({
        delay_minutes: step?.delay_minutes ?? 1440,
        subject: step?.subject ?? '',
        preview_text: step?.preview_text ?? '',
        heading: step?.heading ?? '',
        body: step?.body ?? '',
        button: step?.button ?? kind.button,
        discount_code: step?.discount_code ?? '',
        shows_products: step?.shows_products ?? false,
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
            {flow.kind !== 'back_in_stock' && (
                <div className="grid grid-cols-[1fr_auto] items-end gap-2">
                    <TextField
                        label="Send it after"
                        type="number"
                        min={flow.kind === 'abandoned_cart' ? 1 : 0}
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
                        {errors.delay_minutes ?? kind.counts}
                    </p>
                </div>
            )}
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
                help={`${kind.shows} {first_name|there} becomes their first name, or "there" when Slate doesn't know it.`.trim()}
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
                help={`${flow.kind === 'abandoned_cart' ? 'Added to the cart when they come back.' : 'The email shows it while it works.'} Everyone gets the same code, so it can end up on coupon sites.`}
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
            {flow.kind !== 'abandoned_cart' && flow.kind !== 'back_in_stock' && (
                <CheckField
                    label="Show popular products"
                    help="Up to three that sold best in the last three months and that they haven't bought."
                    checked={data.shows_products}
                    onChange={(value) => form.setData('shows_products', value)}
                />
            )}
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
