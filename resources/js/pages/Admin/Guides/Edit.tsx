import { useForm } from '@inertiajs/react';
import { Trash2 } from 'lucide-react';
import type { FormEvent } from 'react';

import { PageHeader } from '@/components/admin';
import { MoneyField, TextAreaField, TextField } from '@/components/field';
import { type FoundVariant, VariantFinder } from '@/components/lookups';
import { RichTextField } from '@/components/rich-text';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { type Guide, titleOf } from '@/lib/guides';
import { useMoney } from '@/lib/money';
import { nameOf } from '@/lib/parts';

/** Without a guide, this writes a new one. */
export default function Edit({ guide }: { guide: Guide | null }) {
    const { currency } = useMoney();
    const form = useForm({
        title: guide ? titleOf(guide) : '',
        body: guide?.article.current_revision.body ?? '',
        device: guide?.device ?? '',
        fault: guide?.fault ?? '',
        labor_title: guide?.labor_title ?? '',
        labor_price: guide?.labor_price ?? 0,
        labor_minutes: guide?.labor_minutes ?? 0,
        note: guide?.note ?? '',
        parts: (guide?.parts ?? []).map(({ variant_id, quantity, variant }) => ({
            variant_id,
            quantity,
            title: nameOf(variant),
        })),
    });
    const errors = form.errors as Record<string, string | undefined>;
    const { parts } = form.data;

    const addPart = ({ id, title, variant }: FoundVariant) => {
        if (!parts.some((part) => part.variant_id === id)) {
            const name = [title, variant].filter(Boolean).join(', ');
            form.setData('parts', [...parts, { variant_id: id, quantity: 1, title: name }]);
        }
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();

        if (guide) {
            form.put(`/admin/guides/${guide.id}`);
        } else {
            form.post('/admin/guides');
        }
    };

    return (
        <>
            <PageHeader
                title={guide ? `Edit ${titleOf(guide)}` : 'New guide'}
                back={
                    guide
                        ? { href: `/admin/guides/${guide.id}`, label: titleOf(guide) }
                        : { href: '/admin/guides', label: 'Repair guides' }
                }
            />
            <form onSubmit={submit} className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardContent className="grid gap-5">
                        <TextField
                            label="Title"
                            placeholder="Replace the disc drive"
                            required
                            maxLength={255}
                            value={form.data.title}
                            error={errors.title}
                            onChange={(title) => form.setData('title', title)}
                        />
                        <RichTextField
                            media="pictures and videos"
                            uploadTo="/admin/guides/images"
                            label="Steps"
                            help="Put costs and anything private in the note for staff, because you can share these steps on your website."
                            value={form.data.body}
                            error={errors.body}
                            onChange={(body) => form.setData('body', body)}
                        />
                        <TextAreaField
                            label="Note for staff"
                            help="This never leaves the admin."
                            rows={3}
                            value={form.data.note}
                            error={errors.note}
                            onChange={(note) => form.setData('note', note)}
                        />
                    </CardContent>
                </Card>
                <div className="grid gap-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>When to show it</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4">
                            <TextField
                                label="Device"
                                help="The brand and model. Leave it empty if it goes for any device."
                                maxLength={255}
                                value={form.data.device}
                                error={errors.device}
                                onChange={(device) => form.setData('device', device)}
                            />
                            <TextField
                                label="Fault"
                                help="In your customers' words, like a stuck disc or a game that won't load."
                                maxLength={255}
                                value={form.data.fault}
                                error={errors.fault}
                                onChange={(fault) => form.setData('fault', fault)}
                            />
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Work and parts</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4">
                            <TextField
                                label="Work"
                                placeholder="Labor"
                                maxLength={200}
                                value={form.data.labor_title}
                                error={errors.labor_title}
                                onChange={(title) => form.setData('labor_title', title)}
                            />
                            <div className="grid grid-cols-2 items-start gap-3">
                                <MoneyField
                                    label="Price"
                                    currency={currency}
                                    value={form.data.labor_price}
                                    error={errors.labor_price}
                                    onChange={(price) => form.setData('labor_price', price)}
                                />
                                <TextField
                                    label="Minutes"
                                    type="number"
                                    min={0}
                                    required
                                    value={String(form.data.labor_minutes)}
                                    error={errors.labor_minutes}
                                    onChange={(minutes) => form.setData('labor_minutes', Number(minutes))}
                                />
                            </div>
                            {parts.map((part, index) => (
                                <div key={part.variant_id} className="flex items-end gap-2">
                                    <TextField
                                        label={part.title}
                                        className="flex-1"
                                        type="number"
                                        min={1}
                                        required
                                        value={String(part.quantity)}
                                        error={errors[`parts.${index}.quantity`]}
                                        onChange={(quantity) =>
                                            form.setData(
                                                'parts',
                                                parts.with(index, { ...part, quantity: Number(quantity) }),
                                            )
                                        }
                                    />
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="icon-sm"
                                        aria-label={`Remove ${part.title}`}
                                        onClick={() =>
                                            form.setData(
                                                'parts',
                                                parts.filter((each) => each !== part),
                                            )
                                        }
                                    >
                                        <Trash2 aria-hidden />
                                    </Button>
                                </div>
                            ))}
                            <div className="grid gap-2">
                                <p className="text-sm font-medium">Add a part</p>
                                <VariantFinder onChoose={addPart} />
                            </div>
                            {errors.parts && (
                                <p role="alert" className="text-sm text-destructive">
                                    {errors.parts}
                                </p>
                            )}
                        </CardContent>
                    </Card>
                    <Button disabled={form.processing}>Save guide</Button>
                </div>
            </form>
        </>
    );
}
