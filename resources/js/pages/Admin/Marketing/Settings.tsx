import { useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PageHeader } from '@/components/admin';
import { CheckField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

interface Settings {
    postal_address: string;
    reply_to: string;
    sender: string;
    ask_at_checkout: boolean;
    consent_text: string;
    signup_form: boolean;
    signup_text: string;
}

interface Props {
    settings: Settings;
    /** Whether marketing has a mail account of its own. */
    own_account: boolean;
}

export default function MarketingSettings({ settings, own_account: ownAccount }: Props) {
    const { store } = usePage().props;

    return (
        <>
            <PageHeader ofStore title="Marketing settings" />
            <SettingsForm key={store.id} settings={settings} ownAccount={ownAccount} />
        </>
    );
}

function SettingsForm({ settings, ownAccount }: { settings: Settings; ownAccount: boolean }) {
    const form = useForm(settings);
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/marketing/settings', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Emails and signups</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-xl gap-5">
                    <TextAreaField
                        label="Postal address"
                        help="Shown at the bottom of every marketing email. The law asks for it in the US and many other countries. You can leave it empty until you send any."
                        rows={3}
                        value={data.postal_address}
                        error={errors.postal_address}
                        onChange={(value) => form.setData('postal_address', value)}
                    />
                    {ownAccount && (
                        <TextField
                            label="Marketing comes from"
                            help="An address at the domain you confirmed in the account that is only for marketing. Until you fill it in, this store's marketing goes through the account that sends your receipts."
                            type="email"
                            placeholder="hello@news.example.com"
                            value={data.sender}
                            error={errors.sender}
                            onChange={(value) => form.setData('sender', value)}
                        />
                    )}
                    <TextField
                        label="Replies go to"
                        help="Leave it empty to get them at the address that emails are sent from."
                        type="email"
                        value={data.reply_to}
                        error={errors.reply_to}
                        onChange={(value) => form.setData('reply_to', value)}
                    />
                    <CheckField
                        label="Ask at checkout"
                        help="Shows a box that shoppers can tick to get marketing emails. It is never ticked for them."
                        checked={data.ask_at_checkout}
                        onChange={(value) => form.setData('ask_at_checkout', value)}
                    />
                    {data.ask_at_checkout && (
                        <TextField
                            label="What the box says"
                            required
                            value={data.consent_text}
                            error={errors.consent_text}
                            onChange={(value) => form.setData('consent_text', value)}
                        />
                    )}
                    <CheckField
                        label="Take signups on your storefront"
                        help="Slate's storefront starter shows a form at the bottom of each page once you build the site again. People confirm their address by email."
                        checked={data.signup_form}
                        onChange={(value) => form.setData('signup_form', value)}
                    />
                    {data.signup_form && (
                        <TextField
                            label="What the form says"
                            required
                            value={data.signup_text}
                            error={errors.signup_text}
                            onChange={(value) => form.setData('signup_text', value)}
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
