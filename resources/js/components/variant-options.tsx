import { Plus, Trash2, X } from 'lucide-react';
import { useId, useState } from 'react';

import { MoneyField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import {
    addMissing,
    addValue,
    type Choices,
    fillSkus,
    hasValue,
    missing,
    mostVariants,
    removeValue,
    renameValue,
    skuStart,
    splitValues,
    valuesOf,
    variantName,
} from '@/lib/variants';
import type { VariantInput } from '@/types';

interface OptionFieldsProps {
    index: number;
    choices: Choices;
    /** The variants as they were last saved. */
    saved: VariantInput[];
    error?: string;
    /** Leaves out the values, for a product that gets its variants in another way. */
    namesOnly: boolean;
    onName: (name: string) => void;
    onVariants: (variants: VariantInput[]) => void;
    onRemove?: () => void;
}

/** An option such as Size, and its values, which make the variants. */
export function OptionFields({
    index,
    choices,
    saved,
    error,
    namesOnly,
    onName,
    onVariants,
    onRemove,
}: OptionFieldsProps) {
    const { variants } = choices;
    const name = choices.options[index] ?? '';
    const values = valuesOf(variants, index);
    // Copies that are one of a kind are added by hand, each with its own name...
    const onlyCopies = variants.every((v) => v.one_of_a_kind);
    const inherits = variants.some((v) => v.id > 0 && v.track_inventory && index >= optionsBefore(saved, v.id));

    return (
        <div className="grid gap-3 rounded-md border p-4">
            <div className="flex items-end gap-2">
                <TextField
                    className="flex-1"
                    label={`Option ${index + 1}`}
                    placeholder="Size, color, or material"
                    required
                    value={name}
                    error={error}
                    onChange={onName}
                />
                {onRemove && (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label={`Remove option ${index + 1}`}
                        onClick={onRemove}
                    >
                        <Trash2 />
                    </Button>
                )}
            </div>
            {!namesOnly && !onlyCopies && (
                <Values
                    name={name || `option ${index + 1}`}
                    values={values}
                    onAdd={(added) => {
                        const next = added.reduce(
                            (now, value) => ({ ...now, variants: addValue(now, index, value, saved) }),
                            choices,
                        );

                        if (next.variants.length > Math.max(mostVariants, variants.length)) {
                            return `That would make ${next.variants.length} variants. Slate makes up to ${mostVariants} for one product.`;
                        }

                        onVariants(next.variants);

                        return '';
                    }}
                    onRename={(from, to) => onVariants(renameValue(variants, index, from, to))}
                    onRemove={(value) => onVariants(removeValue(variants, index, value))}
                />
            )}
            {!namesOnly && inherits && values[0] && (
                <p className="text-xs text-muted-foreground">
                    The stock you already have now counts as {values[0]}. You can move it on the Inventory page after
                    you save.
                </p>
            )}
        </div>
    );
}

const optionsBefore = (saved: VariantInput[], id: number) =>
    saved.find((v) => v.id === id)?.option_values.length ?? Infinity;

interface ValuesProps {
    name: string;
    values: string[];
    /** Answers with what is wrong, or nothing. */
    onAdd: (values: string[]) => string;
    onRename: (from: string, to: string) => void;
    onRemove: (value: string) => void;
}

function Values({ name, values, onAdd, onRename, onRemove }: ValuesProps) {
    const id = useId();
    const [text, setText] = useState('');
    const [problem, setProblem] = useState('');

    const add = (typed: string) => {
        const added = splitValues(typed).filter(
            (value, i, all) => !hasValue(values, value) && !hasValue(all.slice(0, i), value),
        );

        const refused = added.length > 0 ? onAdd(added) : '';
        setProblem(refused);
        setText(refused ? typed : '');
    };

    return (
        <div className="grid gap-1.5">
            <Label htmlFor={id}>Values</Label>
            <div className="flex flex-wrap gap-2">
                {values.map((value) => (
                    <Value
                        key={value}
                        option={name}
                        value={value}
                        others={values.filter((other) => other !== value)}
                        onRename={(to) => onRename(value, to)}
                        onRemove={() => onRemove(value)}
                    />
                ))}
                <span className="flex min-w-40 flex-1 gap-1">
                    <Input
                        id={id}
                        value={text}
                        placeholder={values.length > 0 ? 'Add another' : 'Such as S, M, L'}
                        aria-label={`Add values of ${name}`}
                        aria-describedby={`${id}-note`}
                        aria-invalid={problem !== ''}
                        className="bg-background"
                        // An option without values can't tell variants apart...
                        required={values.length === 0}
                        onChange={(event) => setText(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === 'Enter' && !event.nativeEvent.isComposing) {
                                event.preventDefault();
                                add(text);
                            }
                        }}
                        onBlur={() => text.trim() && add(text)}
                    />
                    <Button
                        type="button"
                        variant="outline"
                        size="icon"
                        className="bg-background"
                        aria-label={`Add to ${name}`}
                        // Leaving the field adds what was typed...
                        onClick={() => text.trim() && add(text)}
                    >
                        <Plus />
                    </Button>
                </span>
            </div>
            <p
                id={`${id}-note`}
                role={problem ? 'alert' : undefined}
                className={problem ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}
            >
                {problem || 'Press Enter after each one, or type a few with commas. Slate makes the variants for you.'}
            </p>
        </div>
    );
}

/** One value, which can be renamed where it stands. */
function Value({
    option,
    value,
    others,
    onRename,
    onRemove,
}: {
    option: string;
    value: string;
    others: string[];
    onRename: (to: string) => void;
    onRemove: () => void;
}) {
    const [text, setText] = useState(value);
    const taken = hasValue(others, text.trim());

    const rename = () => {
        const to = text.trim();

        if (to === '' || taken) {
            setText(value);
        } else if (to !== value) {
            onRename(to);
        }
    };

    return (
        <span className="flex h-(--control) items-center rounded-md border border-input bg-background pr-1 shadow-xs focus-within:border-ring focus-within:ring-2 focus-within:ring-ring">
            <input
                aria-label={`Rename ${value}`}
                aria-invalid={taken}
                className="field-sizing-content min-w-8 max-w-48 bg-transparent pl-3 text-sm outline-none aria-invalid:text-destructive"
                value={text}
                onChange={(event) => setText(event.target.value)}
                onKeyDown={(event) => {
                    if (event.key === 'Enter' && !event.nativeEvent.isComposing) {
                        event.preventDefault();
                        rename();
                    } else if (event.key === 'Escape') {
                        setText(value);
                    }
                }}
                onBlur={rename}
            />
            <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={`Remove ${value} from ${option}`}
                onClick={onRemove}
            >
                <X />
            </Button>
        </span>
    );
}

interface AllVariantsProps {
    choices: Choices;
    saved: VariantInput[];
    title: string;
    currency: string;
    onChange: (variants: VariantInput[]) => void;
    onPrice: (price: number) => void;
}

/** What someone does to every variant at once, instead of one by one. */
export function AllVariants({ choices, saved, title, currency, onChange, onPrice }: AllVariantsProps) {
    const { variants } = choices;
    const regular = variants.filter((v) => !v.one_of_a_kind);
    const absent = missing(choices);
    const withoutSku = regular.filter((v) => v.sku.trim() === '').length;
    const [price, setPrice] = useState<number | null>(null);
    const [start, setStart] = useState<string>();
    const beginning = start ?? skuStart(title);

    return (
        <div className="grid gap-4">
            {absent.length > 0 && (
                <div className="flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground">
                    <span>
                        You don't sell{' '}
                        {absent.length > 3
                            ? `${absent.length} of the combinations`
                            : new Intl.ListFormat('en-US', { type: 'disjunction' }).format(absent.map(variantName))}
                        .
                    </span>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => onChange(addMissing(choices, saved))}
                    >
                        Add {absent.length === 1 ? 'it' : 'them'}
                    </Button>
                </div>
            )}
            {regular.length > 1 && (
                <div className="grid items-start gap-4 sm:grid-cols-2">
                    <div className="flex items-end gap-2">
                        <MoneyField
                            className="flex-1"
                            label="One price for all"
                            currency={currency}
                            optional
                            value={price}
                            onChange={setPrice}
                        />
                        <Button
                            type="button"
                            variant="outline"
                            disabled={price === null}
                            onClick={() => price !== null && onPrice(price)}
                        >
                            Set
                        </Button>
                    </div>
                    {withoutSku > 0 && (
                        <div className="flex items-end gap-2">
                            <TextField
                                className="flex-1"
                                label="Start of the empty SKUs"
                                value={beginning}
                                onChange={setStart}
                            />
                            <Button
                                type="button"
                                variant="outline"
                                disabled={beginning.trim() === ''}
                                onClick={() => onChange(fillSkus(variants, beginning))}
                            >
                                Fill in {withoutSku}
                            </Button>
                        </div>
                    )}
                </div>
            )}
        </div>
    );
}
