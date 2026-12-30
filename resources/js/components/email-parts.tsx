import { useHttp } from '@inertiajs/react';
import {
    AlignCenter,
    AlignLeft,
    AlignRight,
    Columns2,
    Heading,
    Image,
    type LucideIcon,
    Minus,
    MousePointerClick,
    MoveVertical,
    Package,
    TicketPercent,
    Trash2,
    Type,
} from 'lucide-react';
import { type ReactNode, useId } from 'react';

import { CheckField, SelectField, TextField } from '@/components/field';
import { ProductPicker } from '@/components/marketing';
import { RichTextField } from '@/components/rich-text';
import { Button } from '@/components/ui/button';
import type { BlockKind, ProductChoice } from '@/lib/campaigns';
import { htmlOf, type Part } from '@/lib/email-designer';
import { cn } from '@/lib/utils';

export const partIcons: Record<BlockKind, LucideIcon> = {
    heading: Heading,
    text: Type,
    image: Image,
    button: MousePointerClick,
    product: Package,
    discount: TicketPercent,
    columns: Columns2,
    divider: Minus,
    space: MoveVertical,
};

export interface Around {
    /** Names of products by ID. */
    names: Record<number, string>;
    onName: (product: ProductChoice) => void;
    /** The store's discount codes. */
    codes: string[];
    /** The colors that a background can have, from the store's branding. */
    colors: Record<'page' | 'soft' | 'button' | 'header', string>;
}

interface FieldsProps extends Around {
    part: Part;
    /** Parts in columns have the background of the columns. */
    nested: boolean;
    /** Changes with every undo, so that the text field starts over. */
    round: number;
    onChange: (values: Partial<Part>) => void;
}

/** What staff can change about a part of an email. */
export function PartFields(props: FieldsProps) {
    const { part, nested, colors, onChange } = props;

    return (
        <div className="grid gap-5">
            <OwnFields {...props} />
            {!['columns', 'divider', 'space'].includes(part.kind) && part.size !== 'bleed' && (
                <Options
                    label="Where it goes"
                    value={part.align ?? ''}
                    options={[
                        ['', 'Left', AlignLeft],
                        ['center', 'Middle', AlignCenter],
                        ['right', 'Right', AlignRight],
                    ]}
                    onChange={(align) => onChange({ align })}
                />
            )}
            {!nested && part.size !== 'bleed' && <Background part={part} colors={colors} onChange={onChange} />}
        </div>
    );
}

const sizes: [NonNullable<Part['size']>, string][] = [
    ['small', 'Small'],
    ['', 'Medium'],
    ['large', 'Large'],
];

function OwnFields({ part, nested, round, names, onName, codes, onChange }: FieldsProps) {
    switch (part.kind) {
        case 'heading':
            return (
                <>
                    <TextField label="Text" value={part.text} onChange={(text) => onChange({ text })} />
                    <Options
                        label="Size"
                        value={part.size ?? ''}
                        options={sizes}
                        onChange={(size) => onChange({ size })}
                    />
                </>
            );
        case 'text':
            return (
                <RichTextField
                    key={`${part.id} ${round}`}
                    simple
                    label="Text"
                    help="Write {first_name|there} for someone's first name. If you don't know it, they get the word after the line."
                    value={htmlOf(part)}
                    onChange={(html) => onChange({ html, text: '' })}
                />
            );
        case 'button':
            return (
                <>
                    <TextField label="What it says" value={part.text} onChange={(text) => onChange({ text })} />
                    <LinkField label="Where it leads" part={part} onChange={onChange} />
                    <Options
                        label="Look"
                        value={part.outline ? 'outline' : ''}
                        options={[
                            ['', 'Filled in'],
                            ['outline', 'Only a line'],
                        ]}
                        onChange={(look) => onChange({ outline: look === 'outline' })}
                    />
                </>
            );
        case 'image':
            return <ImageFields part={part} nested={nested} onChange={onChange} />;
        case 'product':
            return <ProductFields part={part} nested={nested} names={names} onName={onName} onChange={onChange} />;
        case 'discount':
            return (
                <>
                    <SelectField
                        label="Discount code"
                        help={
                            codes.length === 0
                                ? "You don't have any yet. Make one under Discounts first."
                                : 'It has to work on the day your email goes out.'
                        }
                        value={part.code ?? ''}
                        options={[['', 'Choose a code'], ...codes]}
                        onChange={(code) => onChange({ code })}
                    />
                    <TextField label="Text above it" value={part.text} onChange={(text) => onChange({ text })} />
                </>
            );
        case 'columns':
            return (
                <>
                    <p className="text-sm text-muted-foreground">
                        Drag other parts into either side, or add them below. On a phone, the right side goes below the
                        left one.
                    </p>
                    <Options
                        label="Which side is wider"
                        value={part.wide ?? ''}
                        options={[
                            ['left', 'Left'],
                            ['', 'Neither'],
                            ['right', 'Right'],
                        ]}
                        onChange={(wide) => onChange({ wide })}
                    />
                </>
            );
        case 'space':
            return (
                <Options
                    label="Height"
                    value={part.size ?? ''}
                    options={sizes}
                    onChange={(size) => onChange({ size })}
                />
            );
        case 'divider':
            return null;
    }
}

function LinkField({ label, part, onChange }: { label: string } & Pick<FieldsProps, 'part' | 'onChange'>) {
    return (
        <TextField
            label={label}
            inputMode="url"
            placeholder="https:// or /products/mug"
            value={part.url}
            onChange={(url) => onChange({ url })}
        />
    );
}

function ImageFields({ part, nested, onChange }: Pick<FieldsProps, 'part' | 'nested' | 'onChange'>) {
    const upload = useHttp<{ image: File | null }, { url: string }>({ image: null });

    const send = (file: File | undefined) => {
        if (file) {
            upload.transform(() => ({ image: file }));
            void upload.post('/admin/products/images', { onSuccess: ({ url }) => onChange({ image_url: url }) });
        }
    };

    return (
        <>
            <div className="grid gap-2">
                {part.image_url && (
                    <img src={part.image_url} alt="" className="max-h-32 w-fit max-w-full rounded-md border" />
                )}
                <label className="grid justify-items-start gap-1.5 text-sm font-medium">
                    {part.image_url ? 'Use another image' : 'Image'}
                    <input
                        type="file"
                        accept="image/jpeg,image/png,image/gif"
                        className="max-w-full text-sm font-normal"
                        disabled={upload.processing}
                        onChange={(event) => send(event.target.files?.[0])}
                    />
                    <span className="text-xs font-normal text-muted-foreground">
                        {upload.processing ? 'Uploading...' : 'JPEG, PNG, or GIF.'}
                    </span>
                </label>
                {upload.errors.image && (
                    <p role="alert" className="text-sm text-destructive">
                        {upload.errors.image}
                    </p>
                )}
            </div>
            <TextField
                label="Description"
                help="For people who can't see the image."
                value={part.text}
                onChange={(text) => onChange({ text })}
            />
            <LinkField label="Where it leads, if anywhere" part={part} onChange={onChange} />
            <Options
                label="Size"
                value={part.size ?? ''}
                options={[
                    ['small', 'Small'],
                    ['medium', 'Medium'],
                    ['', 'Large'],
                    ...(nested ? [] : ([['bleed', 'Full']] as [Part['size'] & string, string][])),
                ]}
                onChange={(size) => onChange({ size })}
            />
        </>
    );
}

const numbers = (most: number) => Array.from({ length: most }, (_, i) => String(i + 1));

function ProductFields({
    part,
    nested,
    names,
    onName,
    onChange,
}: Pick<FieldsProps, 'part' | 'nested' | 'names' | 'onName' | 'onChange'>) {
    const chosen = part.product_ids?.length ? part.product_ids : part.product_id ? [part.product_id] : [];
    const choose = (ids: number[]) => onChange({ product_ids: ids, product_id: 0 });

    return (
        <>
            <SelectField
                label="Which products"
                help={
                    part.source === 'popular'
                        ? 'What sold best lately. Slate leaves out what someone has already bought, so not everyone sees the same.'
                        : part.source === 'newest'
                          ? 'Slate looks for them when your email goes out.'
                          : undefined
                }
                value={part.source ?? ''}
                options={[
                    ['newest', 'My newest products'],
                    ['popular', 'My best sellers'],
                    ['', 'The ones I choose'],
                ]}
                onChange={(source) => onChange({ source: source as Part['source'] })}
            />
            {part.source ? (
                <SelectField
                    label="How many"
                    value={String(part.count || 3)}
                    options={numbers(12)}
                    onChange={(count) => onChange({ count: Number(count) })}
                />
            ) : (
                <div className="grid gap-3">
                    {chosen.length > 0 && (
                        <ul className="grid gap-1">
                            {chosen.map((id) => (
                                <li
                                    key={id}
                                    className="flex items-center gap-2 rounded-md border py-1 pr-1 pl-3 text-sm"
                                >
                                    <span className="min-w-0 flex-1 truncate">{names[id] || 'A deleted product'}</span>
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="icon-sm"
                                        aria-label={`Take out ${names[id] || 'this product'}`}
                                        onClick={() => choose(chosen.filter((each) => each !== id))}
                                    >
                                        <Trash2 aria-hidden />
                                    </Button>
                                </li>
                            ))}
                        </ul>
                    )}
                    {chosen.length < 12 && (
                        <ProductPicker
                            title={chosen.length > 0 ? 'Add another' : 'Choose a product'}
                            onChoose={(product) => {
                                onName(product);
                                choose([...chosen.filter((id) => id !== product.id), product.id]);
                            }}
                        />
                    )}
                </div>
            )}
            {!nested && (
                <Options
                    label="Next to each other"
                    value={String(part.per_row || 1)}
                    options={numbers(3).map((n): [string, string] => [n, n])}
                    onChange={(per) => onChange({ per_row: Number(per) })}
                />
            )}
            <CheckField
                label="Button below each"
                checked={!!part.button}
                onChange={(on) => onChange({ button: on ? 'Take a look' : '' })}
            />
            {part.button && (
                <TextField label="What it says" value={part.button} onChange={(button) => onChange({ button })} />
            )}
        </>
    );
}

function Background({ part, colors, onChange }: Pick<FieldsProps, 'part' | 'colors' | 'onChange'>) {
    const id = useId();
    const tone = part.tone ?? '';
    const swatches: [NonNullable<Part['tone']>, string, string][] = [
        ['', 'None', colors.page],
        ['soft', 'Soft', colors.soft],
        ['button', 'Color of your buttons', colors.button],
        // Many stores have a header that is like the page...
        ...(colors.header === colors.page
            ? []
            : ([['header', 'Color of your header', colors.header]] as [NonNullable<Part['tone']>, string, string][])),
    ];

    return (
        <fieldset className="grid gap-2">
            <legend className="mb-2 text-sm leading-none font-medium">Background</legend>
            <div className="flex flex-wrap items-center gap-2">
                {swatches.map(([value, name, color]) => (
                    <button
                        key={value}
                        type="button"
                        title={name}
                        aria-label={name}
                        aria-pressed={tone === value}
                        className={cn(
                            'size-9 rounded-md border border-input outline-none focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:size-11',
                            tone === value && 'ring-2 ring-foreground ring-offset-2 ring-offset-background',
                        )}
                        style={{ background: color }}
                        onClick={() => onChange({ tone: value, color: undefined })}
                    />
                ))}
                <span className="flex items-center gap-2 text-sm">
                    <input
                        id={id}
                        type="color"
                        className={cn(
                            'size-9 cursor-pointer rounded-md border border-input bg-background p-1 pointer-coarse:size-11',
                            tone === 'own' && 'ring-2 ring-foreground ring-offset-2 ring-offset-background',
                        )}
                        value={part.color ?? '#ffffff'}
                        onChange={(event) => onChange({ tone: 'own', color: event.target.value })}
                    />
                    <label htmlFor={id}>Your own</label>
                </span>
            </div>
            <p className="text-xs text-muted-foreground">
                Slate picks a color for the text that people can read on it.
            </p>
        </fieldset>
    );
}

/** A few choices next to each other. */
function Options<T extends string>({
    label,
    value,
    options,
    onChange,
}: {
    label: string;
    value: T;
    options: [value: T, label: string, icon?: LucideIcon][];
    onChange: (value: T) => void;
}): ReactNode {
    const id = useId();

    return (
        <div role="group" aria-labelledby={id} className="grid gap-2">
            <span id={id} className="text-sm leading-none font-medium">
                {label}
            </span>
            <div className="flex w-full rounded-md border border-input p-0.5">
                {options.map(([each, name, Icon]) => (
                    <button
                        key={each}
                        type="button"
                        aria-pressed={each === value}
                        className={cn(
                            'flex h-[calc(var(--control)-6px)] flex-1 items-center justify-center gap-1.5 rounded px-2 text-sm outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring',
                            each === value && 'bg-primary font-medium text-primary-foreground hover:bg-primary',
                        )}
                        onClick={() => onChange(each)}
                    >
                        {Icon && <Icon className="size-4" aria-hidden />}
                        {name}
                    </button>
                ))}
            </div>
        </div>
    );
}
