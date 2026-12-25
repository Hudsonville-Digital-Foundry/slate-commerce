import { fromGrams, type WeightUnit } from '@/lib/units';

export interface Rule {
    field: string;
    operator: string;
    values: string[];
}

export interface Collection {
    id: number;
    title: string;
    handle: string;
    description: string;
    rules: Rule[];
    any_rule: boolean;
    sort: string;
    image_url: string;
    image_alt: string;
    seo_title: string;
    seo_description: string;
}

export const sorts: [string, string][] = [
    ['newest', 'Newest first'],
    ['oldest', 'Oldest first'],
    ['title', 'Title, A to Z'],
    ['-title', 'Title, Z to A'],
    ['price', 'Price, low to high'],
    ['-price', 'Price, high to low'],
];

const words: [string, string][] = [
    ['is', 'is'],
    ['is_not', "isn't"],
    ['contains', 'contains'],
    ['contains_not', "doesn't contain"],
    ['starts_with', 'starts with'],
    ['ends_with', 'ends with'],
];
const amounts: [string, string][] = [
    ['more_than', 'is more than'],
    ['less_than', 'is less than'],
    ['is', 'is exactly'],
    ['is_not', "isn't"],
];

/** What a rule can look at, and the ways to compare it. */
export const fields: Record<
    string,
    { label: string; kind: 'words' | 'money' | 'weight' | 'number'; operators: [string, string][] }
> = {
    tag: {
        label: 'Tag',
        kind: 'words',
        operators: [
            ['is', 'is'],
            ['is_not', "isn't"],
        ],
    },
    title: { label: 'Title', kind: 'words', operators: words },
    product_type: { label: 'Type', kind: 'words', operators: words },
    vendor: { label: 'Vendor', kind: 'words', operators: words },
    price: { label: 'Price', kind: 'money', operators: amounts },
    compare_at_price: {
        label: 'Compare-at price',
        kind: 'money',
        operators: [['is_set', 'shows a markdown'], ['is_not_set', "doesn't show a markdown"], ...amounts],
    },
    stock: { label: 'Stock', kind: 'number', operators: amounts },
    weight: { label: 'Weight', kind: 'weight', operators: amounts },
    variant_title: { label: 'Variant title', kind: 'words', operators: words },
};

export const needsValue = ({ operator }: Rule) => operator !== 'is_set' && operator !== 'is_not_set';

const either = new Intl.ListFormat('en-US', { type: 'disjunction' });

/** Says a rule in words, such as "Tag is toys or pins". */
export function describe(rule: Rule, money: (amount: number) => string, unit: WeightUnit) {
    const field = fields[rule.field];
    const operator = field?.operators.find(([value]) => value === rule.operator)?.[1] ?? rule.operator;
    const values = rule.values.map((value) => {
        switch (field?.kind) {
            case 'money':
                return money(Number(value));
            case 'weight':
                return `${fromGrams(Number(value), unit)} ${unit}`;
            default:
                return value;
        }
    });

    return [field?.label ?? rule.field, operator, needsValue(rule) && either.format(values)].filter(Boolean).join(' ');
}
