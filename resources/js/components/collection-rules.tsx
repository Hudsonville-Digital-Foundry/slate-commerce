import { useHttp } from '@inertiajs/react';
import { Trash2, X } from 'lucide-react';
import { useId, useState } from 'react';

import { MoneyField, SelectField, TextField, WeightField } from '@/components/field';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { fields, needsValue, type Rule } from '@/lib/collections';
import { useMoney } from '@/lib/money';

export interface Counted {
    products?: number;
    fits?: number;
    absent?: number;
}

const ownCounts: NonNullable<RulesProps['counts']> = {
    path: '/admin/collections/counts',
    say: ({ products = 0 }) => (products === 1 ? '1 product fits' : `${products.toLocaleString()} products fit`),
};

interface RulesProps {
    rules: Rule[];
    anyRule: boolean;
    /** Tags that the store's products have, the most used first. */
    tags: string[];
    error?: string;
    /** What rules can look at. Everything, unless this says otherwise. */
    looksAt?: string[];
    /** Says what happens without any rule. */
    empty?: string;
    /** Explains the number in a rule about stock. */
    stockHelp?: string;
    whenLabel?: string;
    /** Where products are counted, and how to say what came back. */
    counts?: { path: string; say: (answer: Counted) => string };
    onChange: (change: { rules?: Rule[]; any_rule?: boolean }) => void;
}

/** What a product has to be like to belong to a collection. */
export function CollectionRules({
    rules,
    anyRule,
    tags,
    error,
    looksAt = Object.keys(fields),
    empty = 'Without rules, this collection only has the products you pick. Add a rule, such as a tag, and every product that fits shows up by itself, including the ones you add next year.',
    stockHelp = "What you can sell online now. Products whose stock you don't track never run out.",
    whenLabel = 'A product belongs here when',
    counts = ownCounts,
    onChange,
}: RulesProps) {
    const [counted, setCounted] = useState<Counted | null>(null);
    const count = useHttp<{ rules: Rule[]; any_rule: boolean }, Counted>({ rules: [], any_rule: false });

    const change = (values: Parameters<typeof onChange>[0]) => {
        setCounted(null);
        onChange(values);
    };
    const changeRule = (index: number, values: Partial<Rule>) =>
        change({ rules: rules.map((rule, i) => (i === index ? { ...rule, ...values } : rule)) });

    const look = () => {
        count.transform(() => ({ rules, any_rule: anyRule }));
        void count.post(counts.path, { onSuccess: setCounted });
    };

    const problem = error ?? count.errors.rules;

    return (
        <div className="grid gap-4">
            {rules.length === 0 && <p className="text-sm text-muted-foreground">{empty}</p>}
            {rules.length > 1 && (
                <SelectField
                    className="w-fit"
                    label={whenLabel}
                    value={anyRule ? 'any' : 'all'}
                    options={[
                        ['all', 'all of these are true'],
                        ['any', 'at least one of these is true'],
                    ]}
                    onChange={(value) => change({ any_rule: value === 'any' })}
                />
            )}
            <ol className="grid gap-3 empty:hidden">
                {rules.map((rule, index) => (
                    // Rules have no name of their own, and their fields are filled from the form...
                    // oxlint-disable-next-line react/no-array-index-key
                    <li key={`${index}-${rule.field}`} className="flex items-start gap-2 rounded-md border p-3">
                        <div className="grid min-w-0 flex-1 gap-3 sm:grid-cols-2">
                            <SelectField
                                label="Look at"
                                value={rule.field}
                                options={looksAt.map((value) => [value, fields[value]?.label ?? value])}
                                onChange={(field) =>
                                    changeRule(index, {
                                        field,
                                        operator: fields[field]?.operators[0]?.[0] ?? '',
                                        values: [],
                                    })
                                }
                            />
                            <SelectField
                                label="How"
                                value={rule.operator}
                                options={fields[rule.field]?.operators ?? []}
                                onChange={(operator) => changeRule(index, { operator })}
                            />
                            {needsValue(rule) && (
                                <div className="sm:col-span-2">
                                    <Value
                                        rule={rule}
                                        tags={tags}
                                        stockHelp={stockHelp}
                                        onChange={(values) => changeRule(index, { values })}
                                    />
                                </div>
                            )}
                        </div>
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            aria-label="Remove rule"
                            onClick={() => change({ rules: rules.filter((_, i) => i !== index) })}
                        >
                            <Trash2 aria-hidden />
                        </Button>
                    </li>
                ))}
            </ol>
            {problem && (
                <p role="alert" className="text-sm text-destructive">
                    {problem}
                </p>
            )}
            <div className="flex flex-wrap items-center gap-2">
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => change({ rules: [...rules, { field: 'tag', operator: 'is', values: [] }] })}
                >
                    Add rule
                </Button>
                {rules.length > 0 && (
                    <Button type="button" variant="outline" size="sm" disabled={count.processing} onClick={look}>
                        Count products
                    </Button>
                )}
                {counted !== null && (
                    <span role="status" className="text-sm">
                        {counts.say(counted)}
                    </span>
                )}
            </div>
        </div>
    );
}

function Value({
    rule,
    tags,
    stockHelp,
    onChange,
}: {
    rule: Rule;
    tags: string[];
    stockHelp: string;
    onChange: (values: string[]) => void;
}) {
    const { currency } = useMoney();
    const [value = ''] = rule.values;
    const number = value === '' ? null : Number(value);
    const set = (amount: number | null) => onChange(amount === null ? [] : [String(amount)]);

    switch (fields[rule.field]?.kind) {
        case 'money':
            return <MoneyField optional label="Amount" currency={currency} value={number} onChange={set} />;
        case 'weight':
            return <WeightField label="Weight" value={number} onChange={set} />;
        case 'number':
            return (
                <TextField
                    label="Number"
                    help={stockHelp}
                    type="number"
                    min={0}
                    required
                    value={value}
                    onChange={(text) => onChange(text === '' ? [] : [text])}
                />
            );
        default:
            return <Words rule={rule} suggestions={rule.field === 'tag' ? tags : []} onChange={onChange} />;
    }
}

function Words({
    rule,
    suggestions,
    onChange,
}: {
    rule: Rule;
    suggestions: string[];
    onChange: (values: string[]) => void;
}) {
    const id = useId();
    const [text, setText] = useState('');
    const not = rule.operator === 'is_not' || rule.operator === 'contains_not';

    const add = () => {
        const word = text.trim();
        if (word && !rule.values.includes(word)) {
            onChange([...rule.values, word]);
        }
        setText('');
    };

    return (
        <div className="grid gap-1.5">
            <Label htmlFor={id}>{rule.field === 'tag' ? 'Tags' : 'Words'}</Label>
            {rule.values.length > 0 && (
                <ul className="flex flex-wrap gap-1.5">
                    {rule.values.map((value) => (
                        <li key={value}>
                            <Badge variant="secondary" className="gap-1">
                                {value}
                                <button
                                    type="button"
                                    aria-label={`Remove ${value}`}
                                    className="rounded outline-none hover:text-destructive focus-visible:ring-2 focus-visible:ring-ring"
                                    onClick={() => onChange(rule.values.filter((other) => other !== value))}
                                >
                                    <X aria-hidden className="size-3" />
                                </button>
                            </Badge>
                        </li>
                    ))}
                </ul>
            )}
            <Input
                id={id}
                aria-describedby={`${id}-note`}
                list={suggestions.length > 0 ? `${id}-list` : undefined}
                maxLength={255}
                value={text}
                onChange={(event) => setText(event.target.value)}
                // What was typed last counts too, when someone goes straight to Save...
                onBlur={add}
                onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                        event.preventDefault();
                        add();
                    }
                }}
            />
            {suggestions.length > 0 && (
                <datalist id={`${id}-list`}>
                    {suggestions.map((tag) => (
                        <option key={tag} value={tag} />
                    ))}
                </datalist>
            )}
            <p id={`${id}-note`} className="text-xs text-muted-foreground">
                {not
                    ? "Press Enter after each one. A product that has any of them doesn't fit."
                    : 'Press Enter after each one. A product fits when it has at least one of them.'}
                {rule.field === 'tag' && ' Capitals, spaces, and hyphens make no difference.'}
            </p>
        </div>
    );
}
