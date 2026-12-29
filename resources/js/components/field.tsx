import { CircleAlert } from 'lucide-react';
import { type ComponentProps, type ReactNode, useId, useState } from 'react';

import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { decimalsOf, parseMoney, toDecimal } from '@/lib/money';
import { fromGrams, toGrams, usePreferredWeightUnit, type WeightUnit, weightUnits } from '@/lib/units';
import { cn } from '@/lib/utils';

interface FieldProps {
    label: string;
    help?: string;
    error?: string;
    className?: string;
}

/** What is wrong with a field, or else its help. The icon tells them apart for people who don't see the red. */
export function FieldNote({ id, error, help }: { id: string; error?: string; help?: string }) {
    if (error) {
        return (
            <p id={id} className="flex gap-1.5 text-xs text-destructive">
                <CircleAlert className="mt-px size-3.5 shrink-0" aria-hidden />
                <span className="min-w-0">{error}</span>
            </p>
        );
    }

    return (
        help && (
            <p id={id} className="text-xs text-muted-foreground">
                {help}
            </p>
        )
    );
}

function Field({
    label,
    help,
    error,
    className,
    children,
}: FieldProps & {
    children: (control: { id: string; 'aria-invalid': boolean; 'aria-describedby'?: string }) => ReactNode;
}) {
    const id = useId();
    const note = error ?? help;

    return (
        <div className={cn('grid content-start gap-1.5', className)}>
            <Label htmlFor={id} className="leading-snug">
                {label}
            </Label>
            {children({ id, 'aria-invalid': !!error, 'aria-describedby': note ? `${id}-note` : undefined })}
            <FieldNote id={`${id}-note`} error={error} help={help} />
        </div>
    );
}

type InputProps = Omit<ComponentProps<'input'>, 'className' | 'onChange' | 'value'>;

export function TextField({
    label,
    help,
    error,
    className,
    value,
    onChange,
    ...input
}: FieldProps & InputProps & { value: string; onChange: (value: string) => void }) {
    return (
        <Field {...{ label, help, error, className }}>
            {(control) => (
                <Input {...input} {...control} value={value} onChange={(event) => onChange(event.target.value)} />
            )}
        </Field>
    );
}

export function TextAreaField({
    label,
    help,
    error,
    className,
    value,
    rows = 4,
    onChange,
}: FieldProps & { value: string; rows?: number; onChange: (value: string) => void }) {
    return (
        <Field {...{ label, help, error, className }}>
            {(control) => (
                <Textarea {...control} rows={rows} value={value} onChange={(event) => onChange(event.target.value)} />
            )}
        </Field>
    );
}

export function SelectField({
    label,
    help,
    error,
    className,
    value,
    options,
    onChange,
    ...select
}: FieldProps & {
    value: string;
    name?: string;
    autoComplete?: string;
    required?: boolean;
    options: SelectOption[];
    onChange: (value: string) => void;
}) {
    return (
        <Field {...{ label, help, error, className }}>
            {(control) => (
                <Select
                    {...select}
                    {...control}
                    value={value}
                    options={options}
                    onChange={(e) => onChange(e.target.value)}
                />
            )}
        </Field>
    );
}

type SelectOption = string | [value: string, label: string] | { label: string; options: SelectOption[] };

export function Select({ options, className, ...props }: ComponentProps<'select'> & { options: SelectOption[] }) {
    return (
        <select
            {...props}
            className={cn(
                'field-arrow h-(--control) rounded-md border border-input bg-background pl-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring aria-invalid:border-destructive',
                className,
            )}
        >
            {options.map(choice)}
        </select>
    );
}

function choice(option: SelectOption): ReactNode {
    if (typeof option === 'object' && !Array.isArray(option)) {
        return (
            <optgroup key={option.label} label={option.label}>
                {option.options.map(choice)}
            </optgroup>
        );
    }

    const [value, label] = typeof option === 'string' ? [option, option] : option;

    return (
        <option key={value} value={value}>
            {label}
        </option>
    );
}

export function CheckField({
    label,
    help,
    checked,
    onChange,
}: {
    label: string;
    help?: string;
    checked: boolean;
    onChange: (checked: boolean) => void;
}) {
    const id = useId();

    return (
        <div className="flex items-start gap-2">
            <Checkbox id={id} checked={checked} onCheckedChange={(value) => onChange(value === true)} />
            <div className="grid gap-1">
                <Label htmlFor={id} className="leading-snug">
                    {label}
                </Label>
                {help && <p className="text-xs text-muted-foreground">{help}</p>}
            </div>
        </div>
    );
}

/** A weight that is typed in a unit of choice and kept in whole grams. */
export function WeightField({
    label,
    help,
    error,
    className,
    value,
    onChange,
}: FieldProps & { value: number | null; onChange: (value: number | null) => void }) {
    const [preferred, prefer] = usePreferredWeightUnit();
    const [unit, setUnit] = useState(preferred);
    const [text, setText] = useState(value ? fromGrams(value, unit) : '');
    const [bad, setBad] = useState(false);

    const change = (typed: string, next: WeightUnit) => {
        const amount = Number(typed.trim().replace(',', '.'));
        const wrong = Number.isNaN(amount) || amount < 0;

        setText(typed);
        setUnit(next);
        prefer(next);
        setBad(wrong);

        if (!wrong) {
            onChange(typed.trim() === '' ? null : toGrams(amount, next));
        }
    };

    return (
        <Field {...{ label, help, className }} error={bad ? 'Enter a weight.' : error}>
            {(control) => (
                <div className="flex gap-2">
                    <Input
                        {...control}
                        inputMode="decimal"
                        value={text}
                        onChange={(event) => change(event.target.value, unit)}
                        // The form would otherwise be sent with the last weight that made sense...
                        ref={(input) => input?.setCustomValidity(bad ? 'Enter a weight.' : '')}
                    />
                    <Select
                        aria-label={`Unit of ${label.toLowerCase()}`}
                        value={unit}
                        options={[...weightUnits]}
                        onChange={(event) => change(text, event.target.value as WeightUnit)}
                    />
                </div>
            )}
        </Field>
    );
}

/** An amount that is typed as 12.50 and kept as 1250. */
export function MoneyField({
    label,
    help,
    error,
    className,
    currency,
    value,
    optional,
    onChange,
}: FieldProps &
    (
        | { currency: string; value: number | null; optional: true; onChange: (value: number | null) => void }
        | { currency: string; value: number; optional?: false; onChange: (value: number) => void }
    )) {
    const [text, setText] = useState(value === null ? '' : toDecimal(value, currency));
    const [bad, setBad] = useState(false);

    const type = (typed: string) => {
        setText(typed);

        if (typed.trim() === '' && optional) {
            setBad(false);
            onChange(null);

            return;
        }

        const amount = parseMoney(typed, currency);
        setBad(amount === null);

        if (amount !== null) {
            onChange(amount);
        }
    };

    return (
        <Field {...{ help, className }} label={`${label} (${currency})`} error={bad ? 'Enter an amount.' : error}>
            {(control) => (
                <Input
                    {...control}
                    inputMode={decimalsOf(currency) > 0 ? 'decimal' : 'numeric'}
                    value={text}
                    onChange={(event) => type(event.target.value)}
                    // The form would otherwise be sent with the last amount that made sense...
                    ref={(input) => input?.setCustomValidity(bad ? 'Enter an amount.' : '')}
                />
            )}
        </Field>
    );
}
