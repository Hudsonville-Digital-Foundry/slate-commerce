import { describe, expect, test } from 'vitest';

import type { VariantInput } from '@/types';

import {
    addMissing,
    addOption,
    addValue,
    type Choices,
    fillSkus,
    missing,
    removed,
    removeOption,
    removeValue,
    renameValue,
    skuStart,
    splitValues,
    variantName,
} from './variants';

const variant = (id: number, values: string[], other: Partial<VariantInput> = {}): VariantInput => ({
    id,
    sku: '',
    barcode: '',
    price: 2000,
    compare_at_price: null,
    option_values: values,
    track_inventory: true,
    made_to_order: false,
    requires_shipping: true,
    taxable: true,
    weight_grams: 0,
    one_of_a_kind: false,
    photos: [],
    image_url: '',
    downloads: [],
    bundle: [],
    ...other,
});

const names = (variants: VariantInput[]) => variants.map((v) => variantName(v.option_values));

const type = (choices: Choices, option: number, values: string[], saved: VariantInput[] = []) =>
    values.reduce((now, value) => ({ ...now, variants: addValue(now, option, value, saved) }), choices);

const tees = (): VariantInput[] => [
    variant(1, ['S', 'Red'], { sku: 'S-RED', barcode: '123', image_url: '/red.jpg' }),
    variant(2, ['S', 'Blue'], { sku: 'S-BLUE' }),
    variant(3, ['XL', 'Red'], { sku: 'XL-RED', price: 2500 }),
];

const options = ['Size', 'Color'];

describe('adding values', () => {
    test('makes every combination, and the first keeps the variant that was there', () => {
        let choices: Choices = { options: [], variants: [variant(7, [], { sku: 'TEE' })] };
        choices = type(addOption(choices), 0, ['S', 'M']);
        choices = type(addOption(choices), 1, ['Red', 'Blue']);

        expect(names(choices.variants)).toEqual(['S / Red', 'S / Blue', 'M / Red', 'M / Blue']);
        expect(choices.variants[0]).toMatchObject({ id: 7, sku: 'TEE' });
        expect(new Set(choices.variants.map(({ id }) => id)).size).toBe(4);
        expect(choices.variants.slice(1).every(({ id, sku }) => id < 0 && sku === '')).toBe(true);
    });

    test('works when an earlier option has no values yet', () => {
        let choices = addOption(addOption({ options: [], variants: [variant(7, [])] }));
        choices = type(type(choices, 1, ['Red', 'Blue']), 0, ['S', 'M']);

        expect(names(choices.variants)).toEqual(['S / Red', 'S / Blue', 'M / Red', 'M / Blue']);
    });

    test('leaves what is there alone, and leaves out what someone removed', () => {
        const { variants } = type({ options, variants: tees() }, 1, ['Green']);

        expect(names(variants)).toEqual(['S / Red', 'S / Blue', 'S / Green', 'XL / Red', 'XL / Green']);
        expect(variants.filter(({ id }) => id > 0)).toEqual(tees());
    });

    test('copies the price of the variant that is the most alike, but not what is only its own', () => {
        const { variants } = type({ options, variants: tees() }, 1, ['Green']);

        expect(variants[4]).toMatchObject({ price: 2500, sku: '', barcode: '', image_url: '' });
    });

    test('a new color of each size costs what that size costs', () => {
        const variants = [variant(1, ['Red', 'S']), variant(2, ['Red', 'XL'], { price: 2500 })];
        const added = type({ options: ['Color', 'Size'], variants }, 0, ['Green']).variants.slice(2);

        expect(added.map(({ price }) => price)).toEqual([2000, 2500]);
    });

    test('never copies or multiplies one-of-a-kind variants', () => {
        const copy = variant(9, ['XL', 'Signed'], { one_of_a_kind: true, price: 90000 });
        const { variants } = type({ options, variants: [...tees(), copy] }, 0, ['M']);

        expect(names(variants)).toEqual(['S / Red', 'S / Blue', 'XL / Red', 'XL / Signed', 'M / Red', 'M / Blue']);
        expect(variants.at(-1)).toMatchObject({ price: 2000, one_of_a_kind: false });
    });
});

test('missing combinations can be added', () => {
    const choices = { options, variants: tees() };

    expect(missing(choices)).toEqual([['XL', 'Blue']]);
    expect(names(addMissing(choices, []))).toEqual(['S / Red', 'S / Blue', 'XL / Red', 'XL / Blue']);
});

test('a value that is removed and typed again brings its saved variants back', () => {
    const without = removeValue(tees(), 0, 'S');
    expect(names(without)).toEqual(['XL / Red']);
    expect(names(removed(tees(), without))).toEqual(['S / Red', 'S / Blue']);

    const { variants } = type({ options, variants: without }, 0, ['S'], tees());
    expect(variants.find(({ id }) => id === 1)).toEqual(tees()[0]);
    expect(names(removed(tees(), variants))).toEqual(['S / Blue']);
});

test('removing a value leaves one-of-a-kind variants, and the last value leaves its variants', () => {
    const copy = variant(9, ['S', 'Signed'], { one_of_a_kind: true });
    expect(names(removeValue([...tees(), copy], 0, 'S'))).toEqual(['XL / Red', 'S / Signed']);

    expect(removeValue([variant(1, ['S'])], 0, 'S')).toEqual([variant(1, [''])]);
});

test('a renamed value keeps its variants', () => {
    const variants = renameValue(tees(), 1, 'Red', 'Crimson');

    expect(names(variants)).toEqual(['S / Crimson', 'S / Blue', 'XL / Crimson']);
    expect(removed(tees(), variants)).toEqual([]);
});

test('removing an option keeps the first of the variants that are now the same', () => {
    const { variants } = removeOption({ options, variants: tees() }, 1);

    expect(variants.map(({ id, option_values }) => [id, ...option_values])).toEqual([
        [1, 'S'],
        [3, 'XL'],
    ]);
});

test('values can be typed in one go', () => {
    expect(splitValues('S, M,L , ')).toEqual(['S', 'M', 'L']);
    expect(splitValues('1,5 L, 2 L')).toEqual(['1,5 L', '2 L']);
});

test('only empty SKUs are filled in, each with another one', () => {
    const variants = [variant(1, ['S'], { sku: 'TEE-M' }), variant(2, ['M']), variant(3, ['Light blue'])];

    expect(fillSkus(variants, 'TEE').map(({ sku }) => sku)).toEqual(['TEE-M', 'TEE-M-2', 'TEE-LIGHT-BLUE']);
});

test('the start of a SKU is made of whole words', () => {
    expect(['Harbor Hoodie', 'Big mug, blue', 'Supercalifragilistic', ''].map(skuStart)).toEqual([
        'HARBOR',
        'BIG-MUG-BLUE',
        'SUPERCALIFRA',
        '',
    ]);
});
