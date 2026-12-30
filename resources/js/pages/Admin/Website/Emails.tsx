import { Link, router, useForm, useHttp, usePage } from '@inertiajs/react';
import { type FormEvent, useEffect, useRef, useState } from 'react';

import { Notice, PageHeader } from '@/components/admin';
import { BrandFileField } from '@/components/brand-file';
import { CheckField, SelectField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { BrandFile } from '@/lib/branding';
import { cn } from '@/lib/utils';

type Kind = 'order_confirmed' | 'order_sent' | 'order_refunded';

interface Design {
    logo: BrandFile | null;
    logo_size: string;
    centered: boolean;
    pictures: boolean;
    footer: string;
    texts: Record<Kind, { heading: string; message: string }>;
}

interface Props {
    design: Design;
    /** The logo from the branding, which emails have unless they have their own. */
    usual_logo: BrandFile | null;
    /** Mail apps can't show that one. */
    logo_missing: boolean;
}

const kinds: [Kind, string, string][] = [
    ['order_confirmed', 'Order confirmation', 'Thank you for your order'],
    ['order_sent', 'Order on its way', 'Your order is on its way'],
    ['order_refunded', 'Refund', "We've sent you a refund"],
];

const sent = ({ logo, ...rest }: Design) => ({ ...rest, logo_id: logo?.id ?? null });

export default function Emails(props: Props) {
    const { store } = usePage().props;

    return <EmailsForm key={store.id} {...props} />;
}

function EmailsForm({ design, usual_logo: usual, logo_missing: missing }: Props) {
    const form = useForm(design);
    const [kind, setKind] = useState<Kind>('order_confirmed');
    const { data } = form;
    const errors = form.errors as Record<string, string | undefined>;
    const [, , heading] = kinds.find(([each]) => each === kind)!;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(sent as never);
        form.put('/admin/website/emails', { preserveScroll: true, onSuccess: () => form.setDefaults() });
    };

    const write = (change: Partial<Design['texts'][Kind]>) =>
        form.setData((now) => ({ ...now, texts: { ...now.texts, [kind]: { ...now.texts[kind], ...change } } }));

    return (
        <form onSubmit={submit} className="grid gap-6">
            <PageHeader
                ofStore
                saves
                title="Emails"
                description="Choose how the emails to your customers look, and add a few words of your own."
            >
                <Button disabled={form.processing || !form.isDirty}>Save</Button>
            </PageHeader>
            {missing && !data.logo && (
                <Notice>
                    Many mail apps can&apos;t show your logo, because it&apos;s an SVG or WebP file. Your emails have
                    your store&apos;s name until you upload a PNG or JPG below.
                </Notice>
            )}
            <div className="grid items-start gap-6 xl:grid-cols-2">
                <div className="grid gap-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Look</h2>
                            </CardTitle>
                            <p className="text-sm text-muted-foreground">
                                Colors, fonts, and corners come from your{' '}
                                <Link href="/admin/website/branding" className="underline underline-offset-4">
                                    branding
                                </Link>
                                . Mail apps that can&apos;t load your fonts use one of their own.
                            </p>
                        </CardHeader>
                        <CardContent className="grid gap-5">
                            <BrandFileField
                                kind="image"
                                label="Logo for emails"
                                accept=".png,.jpg,.jpeg"
                                help={
                                    usual
                                        ? 'You only need this if emails should have another logo than your checkout. PNG or JPG.'
                                        : 'Without one, customers see the name of your store. PNG or JPG.'
                                }
                                file={data.logo}
                                error={errors.logo_id}
                                onChange={(logo) => form.setData('logo', logo)}
                            />
                            <div className="grid gap-5 sm:grid-cols-2">
                                <SelectField
                                    label="Size of the logo"
                                    value={data.logo_size}
                                    error={errors.logo_size}
                                    options={[
                                        ['small', 'Small'],
                                        ['medium', 'Medium'],
                                        ['large', 'Large'],
                                    ]}
                                    onChange={(size) => form.setData('logo_size', size)}
                                />
                                <SelectField
                                    label="Where the logo goes"
                                    value={data.centered ? 'center' : 'left'}
                                    options={[
                                        ['left', 'On the left'],
                                        ['center', 'In the middle'],
                                    ]}
                                    onChange={(place) => form.setData('centered', place === 'center')}
                                />
                            </div>
                            <CheckField
                                label="Show pictures of products"
                                help="They're next to what someone ordered."
                                checked={data.pictures}
                                onChange={(pictures) => form.setData('pictures', pictures)}
                            />
                            <TextAreaField
                                label="At the bottom of your emails"
                                help="A good place for your address, your hours, or how to reach you. Marketing emails leave it out, because they have your postal address there already."
                                rows={3}
                                value={data.footer}
                                error={errors.footer}
                                onChange={(footer) => form.setData('footer', footer)}
                            />
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Your own words</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-5">
                            <SelectField
                                label="Email"
                                value={kind}
                                options={kinds.map(([value, label]) => [value, label])}
                                onChange={(value) => setKind(value as Kind)}
                            />
                            <TextField
                                label="Heading"
                                placeholder={heading}
                                maxLength={150}
                                value={data.texts[kind].heading}
                                error={errors[`${kind}_heading`]}
                                onChange={(value) => write({ heading: value })}
                            />
                            <TextAreaField
                                label="Message"
                                help="It goes below the first lines, which Slate writes for you."
                                value={data.texts[kind].message}
                                error={errors[`${kind}_message`]}
                                onChange={(message) => write({ message })}
                            />
                        </CardContent>
                    </Card>
                </div>
                <Preview design={data} kind={kind} />
            </div>
        </form>
    );
}

function Preview({ design, kind }: { design: Design; kind: Kind }) {
    const { auth, errors } = usePage().props;
    const [shown, setShown] = useState({ subject: '', html: '' });
    const [phone, setPhone] = useState(false);
    const [sending, setSending] = useState(false);
    const body = JSON.stringify({ ...sent(design), email: kind });
    const http = useHttp<Record<string, never>, { subject: string; html: string }>({});
    const load = useRef(() => {});

    load.current = () => {
        http.transform(() => JSON.parse(body) as Record<string, never>);
        void http.post('/admin/website/emails/previews', { onSuccess: setShown });
    };

    useEffect(() => {
        const timer = setTimeout(() => load.current(), 300);

        return () => clearTimeout(timer);
    }, [body]);

    const send = () =>
        router.post('/admin/website/emails/tests', JSON.parse(body) as Record<string, never>, {
            preserveScroll: true,
            preserveState: true,
            onStart: () => setSending(true),
            onFinish: () => setSending(false),
        });

    return (
        <Card className="xl:sticky xl:top-6">
            <CardHeader>
                <CardTitle>
                    <h2>{shown.subject || 'Preview'}</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    This is a made-up order. Mail apps differ a little, so send it to yourself to see it in yours.
                </p>
            </CardHeader>
            <CardContent className="grid gap-4">
                <div className="flex flex-wrap items-center gap-2">
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="max-sm:hidden"
                        onClick={() => setPhone(!phone)}
                    >
                        {phone ? 'See it on a computer' : 'See it on a phone'}
                    </Button>
                    <Button type="button" variant="outline" size="sm" disabled={sending} onClick={send}>
                        {sending ? 'Sending...' : `Send it to ${auth?.email}`}
                    </Button>
                </div>
                {errors.test && (
                    <p role="alert" className="text-sm text-destructive">
                        {errors.test}
                    </p>
                )}
                <iframe
                    title="Preview of the email"
                    srcDoc={shown.html}
                    sandbox=""
                    className={cn('h-[75vh] w-full rounded-md border bg-white', phone && 'mx-auto max-w-[390px]')}
                />
            </CardContent>
        </Card>
    );
}
