import { useForm, useHttp, usePage } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useId } from 'react';

import { Notice, PageHeader } from '@/components/admin';
import { Lines, Totals } from '@/components/checkout';
import { CheckField, FieldNote, SelectField, TextField } from '@/components/field';
import { FileButton } from '@/components/gallery';
import { StorePage } from '@/components/store-page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { type BrandFile, defaults, type Look, palette } from '@/lib/branding';
import { formatMoney } from '@/lib/money';

export default function Branding({ look }: { look: Look }) {
    const { store } = usePage().props;

    return <BrandingForm key={store.id} look={look} />;
}

function BrandingForm({ look }: { look: Look }) {
    const form = useForm(look);
    const { data } = form;
    // The form sends which files the store uses, so problems with them have other names...
    const errors = form.errors as Record<string, string | undefined>;
    const chosen = palette(typed(data));

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ logo, icon, heading_font, body_font, ...rest }) => ({
            ...rest,
            logo_id: logo?.id ?? null,
            icon_id: icon?.id ?? null,
            heading_font_id: heading_font?.id ?? null,
            body_font_id: body_font?.id ?? null,
        }));
        form.put('/admin/website/branding', { preserveScroll: true, onSuccess: () => form.setDefaults() });
    };

    return (
        <form onSubmit={submit} className="grid gap-6">
            <PageHeader
                ofStore
                saves
                title="Branding"
                description="Make your checkout and the other pages Slate hosts look like the rest of your site."
            >
                <Button disabled={form.processing || !form.isDirty}>Save</Button>
            </PageHeader>
            <div className="grid items-start gap-6 lg:grid-cols-2">
                <div className="grid gap-6">
                    <Section title="Logo and icon">
                        <FileField
                            kind="image"
                            label="Logo"
                            help="Goes at the top of every page. Without one, customers see your store's name. SVG, PNG, JPG, or WebP."
                            file={data.logo}
                            error={errors.logo_id}
                            onChange={(logo) => form.setData('logo', logo)}
                        />
                        <FileField
                            kind="image"
                            label="Tab icon"
                            help="The small picture in the browser's tab. A square one works best."
                            file={data.icon}
                            error={errors.icon_id}
                            onChange={(icon) => form.setData('icon', icon)}
                        />
                    </Section>
                    <Section title="Colors">
                        <ColorField
                            label="Page"
                            value={data.page_color}
                            standard={defaults.page_color}
                            error={errors.page_color}
                            onChange={(color) => form.setData('page_color', color)}
                        />
                        <ColorField
                            label="Text"
                            value={data.text_color}
                            standard={chosen.text}
                            help={
                                data.text_color && chosen.text !== data.text_color.toLowerCase()
                                    ? `That's hard to read on your page, so Slate uses ${chosen.text}.`
                                    : undefined
                            }
                            error={errors.text_color}
                            onChange={(color) => form.setData('text_color', color)}
                        />
                        <ColorField
                            label="Buttons"
                            help="Slate picks a color for the words on them that people can read."
                            value={data.button_color}
                            standard={defaults.button_color}
                            error={errors.button_color}
                            onChange={(color) => form.setData('button_color', color)}
                        />
                        <ColorField
                            label="Header"
                            help="Behind your logo. If you leave it empty, it's the color of the page."
                            value={data.header_color}
                            standard={chosen.header}
                            error={errors.header_color}
                            onChange={(color) => form.setData('header_color', color)}
                        />
                    </Section>
                    <Section title="Fonts and corners">
                        <FileField
                            kind="font"
                            label="Font for headings"
                            help="Upload the font that your site uses, as a WOFF2, WOFF, TTF, or OTF file."
                            file={data.heading_font}
                            error={errors.heading_font_id}
                            onChange={(font) => form.setData('heading_font', font)}
                        />
                        <FileField
                            kind="font"
                            label="Font for everything else"
                            help="Headings use this one too if they don't have their own."
                            file={data.body_font}
                            error={errors.body_font_id}
                            onChange={(font) => form.setData('body_font', font)}
                        />
                        <SelectField
                            label="Corners"
                            value={data.corners}
                            error={errors.corners}
                            options={[
                                ['square', 'Square'],
                                ['soft', 'Slightly round'],
                                ['round', 'Round'],
                            ]}
                            onChange={(corners) => form.setData('corners', corners as Look['corners'])}
                        />
                        <CheckField
                            label="Show Runs on Slate at the bottom"
                            help="It helps other shops find Slate. It's fine to turn it off."
                            checked={data.credits_slate}
                            onChange={(credits) => form.setData('credits_slate', credits)}
                        />
                    </Section>
                </div>
                <div className="grid gap-4 lg:sticky lg:top-6">
                    <Preview look={data} />
                    <Notice tone="info">
                        The page where people pay belongs to Stripe, PayPal, or Square. If they let you change how it
                        looks, you do that in your account there.
                    </Notice>
                </div>
            </div>
        </form>
    );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{title}</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-5">{children}</CardContent>
        </Card>
    );
}

interface FileFieldProps {
    kind: 'image' | 'font';
    label: string;
    help: string;
    file: BrandFile | null;
    error?: string;
    onChange: (file: BrandFile | null) => void;
}

/** A file that is uploaded as soon as someone chooses it, and used once they save. */
function FileField({ kind, label, help, file, error, onChange }: FileFieldProps) {
    const upload = useHttp<{ kind: string; file: File | null }, BrandFile>({ kind, file: null });
    const id = useId();

    const send = (chosen: File | undefined) => {
        if (chosen) {
            upload.transform(() => ({ kind, file: chosen }));
            void upload.post('/admin/website/branding/files', { onSuccess: onChange });
        }
    };

    return (
        <div role="group" aria-labelledby={id} className="grid justify-items-start gap-2">
            <p id={id} className="text-sm leading-none font-medium">
                {label}
            </p>
            {file && kind === 'image' && (
                <img
                    src={file.url}
                    alt={`Your ${label.toLowerCase()}`}
                    className="h-16 max-w-full rounded-md border bg-[repeating-conic-gradient(#d5d9da_0_25%,#eef0f0_0_50%)] bg-size-[1rem_1rem] object-contain p-2"
                />
            )}
            {file && kind === 'font' && (
                <p className="text-sm text-muted-foreground">You have your own font here. The preview shows it.</p>
            )}
            <div className="flex flex-wrap items-center gap-2">
                <FileButton
                    label={upload.processing ? 'Uploading...' : file ? 'Choose another' : 'Choose a file'}
                    accept={kind === 'image' ? '.svg,.png,.jpg,.jpeg,.webp' : '.woff2,.woff,.ttf,.otf'}
                    busy={upload.processing}
                    onChoose={send}
                />
                {file && (
                    <Button type="button" variant="ghost" size="sm" onClick={() => onChange(null)}>
                        Remove
                    </Button>
                )}
            </div>
            <FieldNote id={`${id}-note`} error={upload.errors.file ?? error} help={help} />
        </div>
    );
}

interface ColorFieldProps {
    label: string;
    help?: string;
    value: string;
    /** What an empty field stands for. */
    standard: string;
    error?: string;
    onChange: (color: string) => void;
}

const isColor = (value: string) => /^#[0-9a-f]{6}$/i.test(value);

/** A color from the browser's picker, or typed as it is in the code of a site. */
function ColorField({ label, help, value, standard, error, onChange }: ColorFieldProps) {
    const id = useId();

    return (
        <div className="grid gap-1.5">
            <Label htmlFor={id}>{label}</Label>
            <div className="flex items-center gap-2">
                <input
                    type="color"
                    aria-label={`Pick the color: ${label}`}
                    value={isColor(value) ? value : standard}
                    onChange={(event) => onChange(event.target.value)}
                    className="h-(--control) w-12 shrink-0 cursor-pointer rounded-md border border-input bg-background p-1 outline-none focus-visible:ring-2 focus-visible:ring-ring"
                />
                <Input
                    id={id}
                    className="max-w-32 font-mono"
                    placeholder={standard}
                    spellCheck={false}
                    maxLength={7}
                    value={value}
                    aria-invalid={!!error}
                    aria-describedby={`${id}-note`}
                    onChange={(event) => onChange(event.target.value.trim())}
                />
                {value && (
                    <Button type="button" variant="ghost" size="sm" onClick={() => onChange('')}>
                        Reset<span className="sr-only"> {label}</span>
                    </Button>
                )}
            </div>
            <FieldNote id={`${id}-note`} error={error} help={help} />
        </div>
    );
}

const line = {
    id: 1,
    properties: [],
    title: 'Coffee mug',
    variant_title: 'Blue',
    price: 1800,
    quantity: 2,
};

/** A small checkout that nobody can use. */
function Preview({ look }: { look: Look }) {
    const { store } = usePage().props;
    const money = (amount: number) => formatMoney(amount, store.currency);

    return (
        <figure className="grid gap-2">
            <figcaption className="text-sm font-medium">Preview</figcaption>
            <div inert className="overflow-hidden rounded-xl border">
                <StorePage store={store} preview={typed(look)} note="Secure checkout">
                    <div className="grid gap-5 px-4 py-6 text-sm">
                        <h3 className="text-2xl font-semibold tracking-tight">Checkout</h3>
                        <TextField label="Email" help="We send your receipt here." value="" onChange={() => {}} />
                        <div className="grid gap-5 rounded-xl border bg-canvas p-5">
                            <Lines currency={store.currency} lines={[line]} />
                            <Totals
                                rows={[
                                    ['Subtotal', money(3600)],
                                    ['Delivery', money(600)],
                                ]}
                                total={money(4200)}
                            />
                        </div>
                        <Button type="button" size="lg">
                            Pay {money(4200)}
                        </Button>
                    </div>
                </StorePage>
            </div>
        </figure>
    );
}

/** The look without colors that someone is still typing. */
function typed(look: Look): Look {
    const color = (value: string) => (isColor(value) ? value : '');

    return {
        ...look,
        page_color: color(look.page_color),
        text_color: color(look.text_color),
        button_color: color(look.button_color),
        header_color: color(look.header_color),
    };
}
