import { Link, router, useForm } from '@inertiajs/react';
import { MessageSquareText } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader, Status } from '@/components/admin';
import { CopyAddress } from '@/components/copy-address';
import { CheckField, SelectField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import type { Segment } from '@/lib/campaigns';
import { countParts, useComposed } from '@/lib/texts';

interface Settings {
    /** Empty for the first store, whose number is in the settings of the module. */
    number: string;
    keyword: string;
    consent_text: string;
    time_zone: string;
    from_hour: number;
    until_hour: number;
    birthday_since: string | null;
    birthday_text: string;
    reward_since: string | null;
    reward_text: string;
    /** A second number for texts that aren't marketing, or empty. */
    updates_number: string;
    order_updates: boolean;
    repair_updates: boolean;
}

interface Campaign {
    id: number;
    name: string;
    body: string;
    marketing_segment_id: number | null;
    status: string;
    problem: string;
    scheduled_at: string | null;
    started_at: string | null;
    recipients: number;
}

interface Message {
    id: number;
    phone: string;
    kind: string;
    body: string;
    status: string;
    reason: string;
    created_at: string;
}

interface Reply {
    id: number;
    phone: string;
    body: string;
    created_at: string;
}

interface Props {
    /** Null while no module for texts is on. */
    service: { name: string; number: string; webhook_url: string } | null;
    /** True for every store but the first. */
    own_number: boolean;
    settings: Settings;
    wording: string;
    subscribers: number;
    campaigns: Campaign[];
    segments: Segment[];
    messages: Message[];
    replies: Reply[];
}

const path = '/admin/marketing/texts';
const moment = (value: string) => new Date(value).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });

export default function Texts({
    service,
    own_number,
    settings,
    wording,
    subscribers,
    campaigns,
    segments,
    messages,
    replies,
}: Props) {
    return (
        <>
            <PageHeader
                title="Text messages"
                description="Text the customers who asked to hear from you."
                back={{ href: '/admin/marketing', label: 'Marketing' }}
            >
                <EditDialog title="New text" trigger={<Button>New text</Button>}>
                    {(close) => <CampaignForm segments={segments} close={close} />}
                </EditDialog>
            </PageHeader>
            {!service && (
                <Notice tone="info">
                    Slate can't send texts yet. An owner has to connect a text service, such as Twilio, under{' '}
                    <Link href="/admin/modules">Modules</Link>.
                </Notice>
            )}
            {service && !service.number && (
                <Notice tone="info">
                    This store can&apos;t text anyone yet. It needs a phone number of its own from {service.name}. Enter
                    it in the settings on this page.
                </Notice>
            )}
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <div className="grid min-w-0 gap-6 *:min-w-0 lg:col-span-2">
                    <Campaigns campaigns={campaigns} segments={segments} />
                    <Messages messages={messages} />
                    <Replies replies={replies} />
                </div>
                <div className="grid min-w-0 gap-6 *:min-w-0">
                    <Joining service={service} settings={settings} wording={wording} subscribers={subscribers} />
                    <SettingsForm settings={settings} ownNumber={own_number} />
                    <StopForm />
                </div>
            </div>
        </>
    );
}

function Joining({
    service,
    settings,
    wording,
    subscribers,
}: Pick<Props, 'service' | 'settings' | 'wording' | 'subscribers'>) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Who gets texts</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-3 text-sm">
                <p>
                    <span className="block text-2xl font-semibold tabular-nums">{subscribers.toLocaleString()}</span>
                    <span className="text-muted-foreground">
                        {subscribers === 1 ? 'phone number has' : 'phone numbers have'} joined your marketing.
                    </span>
                </p>
                {service?.number && (
                    <>
                        <p>
                            People join by texting <strong>{settings.keyword}</strong> to{' '}
                            <strong>{service.number}</strong>, or in their account. Put this on a sign at the counter:
                        </p>
                        <blockquote className="rounded-md border bg-muted/50 p-3">
                            Text {settings.keyword} to {service.number} to hear about offers and your points. {wording}
                        </blockquote>
                        <p className="text-muted-foreground">
                            Set this address in {service.name} for incoming messages. Without it, nobody can join or
                            stop:
                        </p>
                        <CopyAddress address={service.webhook_url} />
                    </>
                )}
            </CardContent>
        </Card>
    );
}

function Campaigns({ campaigns, segments }: Pick<Props, 'campaigns' | 'segments'>) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Texts that you wrote</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                {campaigns.length === 0 ? (
                    <Empty icon={MessageSquareText} title="No texts yet">
                        Tell people about an event, a new release, or a sale.
                    </Empty>
                ) : (
                    <ul className="grid gap-3">
                        {campaigns.map((campaign) => (
                            <li key={campaign.id} className="grid gap-2 rounded-md border p-4 text-sm">
                                <div className="flex flex-wrap items-center gap-2">
                                    <h3 className="min-w-0 flex-1 font-medium">{campaign.name}</h3>
                                    <Status value={campaign.status} />
                                </div>
                                <p className="whitespace-pre-wrap">{campaign.body}</p>
                                <p className="text-muted-foreground">
                                    To{' '}
                                    {segments.find(({ id }) => id === campaign.marketing_segment_id)?.name ??
                                        'everyone who joined'}
                                    {campaign.status === 'scheduled' &&
                                        campaign.scheduled_at &&
                                        `, from ${moment(campaign.scheduled_at)}`}
                                    {campaign.started_at &&
                                        `, ${campaign.recipients.toLocaleString()} ${campaign.recipients === 1 ? 'person' : 'people'} on ${moment(campaign.started_at)}`}
                                </p>
                                {campaign.problem && <p className="text-destructive">{campaign.problem}</p>}
                                <Actions campaign={campaign} segments={segments} />
                            </li>
                        ))}
                    </ul>
                )}
            </CardContent>
        </Card>
    );
}

function Actions({ campaign, segments }: { campaign: Campaign; segments: Segment[] }) {
    const own = `${path}/campaigns/${campaign.id}`;

    if (campaign.status === 'draft') {
        return (
            <div className="flex flex-wrap gap-2">
                <Send campaign={campaign} />
                <EditDialog
                    title={campaign.name}
                    trigger={
                        <Button variant="outline" size="sm">
                            Edit
                        </Button>
                    }
                >
                    {(close) => <CampaignForm campaign={campaign} segments={segments} close={close} />}
                </EditDialog>
                <Confirm label="Delete" question={`Delete ${campaign.name}?`} href={own} />
            </div>
        );
    }

    if (campaign.status === 'scheduled' || campaign.status === 'sending') {
        return (
            <div>
                <Confirm label="Stop" question={`Stop ${campaign.name}?`} href={`${own}/schedule`} />
            </div>
        );
    }

    return null;
}

function Send({ campaign }: { campaign: Campaign }) {
    const [later, setLater] = useState(false);
    const [at, setAt] = useState('');
    const [refused, setRefused] = useState('');

    return (
        <EditDialog title={`Send ${campaign.name}`} trigger={<Button size="sm">Send or schedule</Button>}>
            {(close) => (
                <form
                    className="grid gap-4"
                    onSubmit={(event) => {
                        event.preventDefault();
                        router.post(
                            `${path}/campaigns/${campaign.id}/schedule`,
                            { scheduled_at: later ? new Date(at).toISOString() : null },
                            {
                                preserveScroll: true,
                                onSuccess: close,
                                onError: (errors) => setRefused(Object.values(errors).join(' ')),
                            },
                        );
                    }}
                >
                    <SelectField
                        label="When"
                        value={later ? 'later' : 'now'}
                        options={[
                            ['now', 'Now'],
                            ['later', 'At a time I choose'],
                        ]}
                        onChange={(value) => setLater(value === 'later')}
                    />
                    {later && (
                        <TextField
                            label="Date and time"
                            help="In your own time zone. Outside the hours in the settings, it waits until they start."
                            type="datetime-local"
                            required
                            value={at}
                            onChange={setAt}
                        />
                    )}
                    {!later && (
                        <p className="text-sm text-muted-foreground">
                            Once a text is sent you can&apos;t take it back, and each one costs money.
                        </p>
                    )}
                    {refused && (
                        <p role="alert" className="text-sm text-destructive">
                            {refused}
                        </p>
                    )}
                    <Button>{later ? 'Schedule' : 'Send now'}</Button>
                </form>
            )}
        </EditDialog>
    );
}

function CampaignForm({ campaign, segments, close }: { campaign?: Campaign; segments: Segment[]; close: () => void }) {
    const form = useForm({
        name: campaign?.name ?? '',
        body: campaign?.body ?? '',
        marketing_segment_id: campaign?.marketing_segment_id ?? null,
    });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        const options = { preserveScroll: true, onSuccess: close };

        if (campaign) {
            form.put(`${path}/campaigns/${campaign.id}`, options);
        } else {
            form.post(`${path}/campaigns`, options);
        }
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                help="Only your staff sees it."
                required
                value={data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <Body label="Text" value={data.body} error={errors.body} onChange={(body) => form.setData('body', body)} />
            <SelectField
                label="Who gets it"
                help="Segments only include people whose number Slate knows from their customer details."
                value={String(data.marketing_segment_id ?? '')}
                error={errors.marketing_segment_id}
                options={[
                    ['', 'Everyone who joined'],
                    ...segments.map(({ id, name }): [string, string] => [String(id), name]),
                ]}
                onChange={(id) => form.setData('marketing_segment_id', id ? Number(id) : null)}
            />
            <Button disabled={form.processing}>Save draft</Button>
        </form>
    );
}

/** A text, and how many parts the text service charges for. */
function Body({
    label,
    value,
    error,
    onChange,
}: {
    label: string;
    value: string;
    error?: string;
    onChange: (value: string) => void;
}) {
    const { length, parts, limited } = countParts(useComposed(value));

    return (
        <div className="grid gap-1">
            <TextAreaField
                label={label}
                rows={4}
                value={value}
                error={error}
                help="Slate adds your store's name in front, and how to stop at the end. {first_name|there} becomes the person's name."
                onChange={onChange}
            />
            <p className="text-xs text-muted-foreground">
                About {length} characters with what Slate adds, charged as {parts} {parts === 1 ? 'text' : 'texts'}.
                {limited && ' Emojis and curly quotes make texts more expensive.'}
            </p>
        </div>
    );
}

const hours = Array.from({ length: 14 }, (_, index) => index + 8);
const hourName = (hour: number) => new Date(2000, 0, 1, hour).toLocaleTimeString([], { timeStyle: 'short' });

function SettingsForm({ settings, ownNumber }: { settings: Settings; ownNumber: boolean }) {
    const form = useForm({
        number: settings.number,
        keyword: settings.keyword,
        consent_text: settings.consent_text,
        time_zone: settings.time_zone || Intl.DateTimeFormat().resolvedOptions().timeZone,
        from_hour: settings.from_hour,
        until_hour: settings.until_hour,
        birthdays: settings.birthday_since !== null,
        birthday_text: settings.birthday_text,
        rewards: settings.reward_since !== null,
        reward_text: settings.reward_text,
        updates_number: settings.updates_number,
        order_updates: settings.order_updates,
        repair_updates: settings.repair_updates,
    });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`${path}/settings`, { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Settings</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid gap-5">
                    {ownNumber && (
                        <TextField
                            label="Phone number"
                            help="The number this store texts from, such as +12605550100. Buy it in the same account as your first store's. Two stores can't share one."
                            type="tel"
                            value={data.number}
                            error={errors.number}
                            onChange={(value) => form.setData('number', value)}
                        />
                    )}
                    <CheckField
                        label="Offer texts about orders at checkout"
                        help="Shoppers tick a box and get a text when their order is confirmed, sent, or refunded."
                        checked={data.order_updates}
                        onChange={(value) => form.setData('order_updates', value)}
                    />
                    <CheckField
                        label="Offer texts about repairs"
                        help="You ask the customer when you take in their device."
                        checked={data.repair_updates}
                        onChange={(value) => form.setData('repair_updates', value)}
                    />
                    <TextField
                        label="Second number, for orders, repairs, and codes (optional)"
                        help="With one number, STOP ends everything it sends. With two, someone can stop your marketing and still hear that their repair is ready."
                        type="tel"
                        value={data.updates_number}
                        error={errors.updates_number}
                        onChange={(value) => form.setData('updates_number', value)}
                    />
                    <CheckField
                        label="Text customers on their birthday"
                        checked={data.birthdays}
                        onChange={(value) => form.setData('birthdays', value)}
                    />
                    {data.birthdays && (
                        <Body
                            label="Birthday text"
                            value={data.birthday_text}
                            error={errors.birthday_text}
                            onChange={(value) => form.setData('birthday_text', value)}
                        />
                    )}
                    <CheckField
                        label="Tell customers when they have enough points for a reward"
                        checked={data.rewards}
                        onChange={(value) => form.setData('rewards', value)}
                    />
                    {data.rewards && (
                        <Body
                            label="Reward text, with {points} and {reward}"
                            value={data.reward_text}
                            error={errors.reward_text}
                            onChange={(value) => form.setData('reward_text', value)}
                        />
                    )}
                    <div className="grid grid-cols-2 gap-3">
                        <SelectField
                            label="Send from"
                            value={String(data.from_hour)}
                            error={errors.from_hour}
                            options={hours.slice(0, -1).map((hour) => [String(hour), hourName(hour)])}
                            onChange={(value) => form.setData('from_hour', Number(value))}
                        />
                        <SelectField
                            label="Until"
                            value={String(data.until_hour)}
                            options={hours.slice(1).map((hour) => [String(hour), hourName(hour)])}
                            onChange={(value) => form.setData('until_hour', Number(value))}
                        />
                    </div>
                    <TextField
                        label="Time zone"
                        help="Of your store. Choose hours that also suit customers in other time zones."
                        required
                        value={data.time_zone}
                        error={errors.time_zone}
                        onChange={(value) => form.setData('time_zone', value)}
                    />
                    <TextField
                        label="Word to join"
                        required
                        maxLength={20}
                        value={data.keyword}
                        error={errors.keyword}
                        onChange={(value) => form.setData('keyword', value.toUpperCase())}
                    />
                    <TextAreaField
                        label="What people agree to"
                        help="Show it wherever you show the word to join. The law in the US asks for most of this, so check changes with someone who knows it."
                        rows={7}
                        value={data.consent_text}
                        error={errors.consent_text}
                        onChange={(value) => form.setData('consent_text', value)}
                    />
                    <Button className="w-fit" disabled={form.processing}>
                        Save
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

function StopForm() {
    const form = useForm({ phone: '' });

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Stop someone&apos;s texts</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form
                    className="grid gap-4"
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.post(`${path}/stops`, { preserveScroll: true, onSuccess: () => form.reset() });
                    }}
                >
                    <TextField
                        label="Phone number"
                        help="For people who ask you to stop in person, by email, or in their own words."
                        type="tel"
                        required
                        value={form.data.phone}
                        error={form.errors.phone}
                        onChange={(phone) => form.setData('phone', phone)}
                    />
                    <Button variant="outline" className="w-fit" disabled={form.processing}>
                        Stop texts
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

const kinds: Record<string, string> = {
    invite: 'Asked to confirm',
    joined: 'Welcome',
    stopped: 'Goodbye',
    help: 'Help',
    birthday: 'Birthday',
    reward: 'Reward',
    campaign: 'Your text',
    order: 'Order',
    repair: 'Repair',
    code: 'Sign-in code',
};

function Messages({ messages }: { messages: Message[] }) {
    if (messages.length === 0) {
        return null;
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Latest texts</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>To</TableHead>
                            <TableHead>What</TableHead>
                            <TableHead>Status</TableHead>
                            <TableHead>When</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {messages.map((message) => (
                            <TableRow key={message.id}>
                                <TableCell className="tabular-nums">{message.phone}</TableCell>
                                <TableCell>{kinds[message.kind] ?? message.kind}</TableCell>
                                <TableCell className="whitespace-normal">
                                    <Status value={message.status} />
                                    {message.reason && (
                                        <span className="mt-1 block text-muted-foreground">{message.reason}</span>
                                    )}
                                </TableCell>
                                <TableCell className="text-muted-foreground">{moment(message.created_at)}</TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </CardContent>
        </Card>
    );
}

function Replies({ replies }: { replies: Reply[] }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>What people texted you</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-3 text-sm">
                <p className="text-muted-foreground">
                    Slate understands the word to join, STOP, and HELP. Read the rest yourself. If someone doesn't want
                    any more texts, enter their number under “Stop someone’s texts”.
                </p>
                {replies.length > 0 && (
                    <ul className="grid gap-2">
                        {replies.map((reply) => (
                            <li key={reply.id} className="rounded-md border p-3">
                                <span className="text-muted-foreground">
                                    {reply.phone}, {moment(reply.created_at)}
                                </span>
                                <span className="block whitespace-pre-wrap">{reply.body}</span>
                            </li>
                        ))}
                    </ul>
                )}
            </CardContent>
        </Card>
    );
}
