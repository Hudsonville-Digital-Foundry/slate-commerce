import type { VariantInput } from '@/types';

/** What the product form changes when someone works on its options. */
export interface Choices {
    options: string[];
    variants: VariantInput[];
}

/** More than this many variants make a page that nobody wants to fill in. */
export const mostVariants = 250;

export const variantName = (values: string[]) => values.filter(Boolean).join(' / ');

const sameValues = (a: string[], b: string[]) => a.length === b.length && a.every((value, i) => value === b[i]);

/** A variant that isn't saved yet has a negative ID, so that the form can tell new ones apart. */
const newId = (variants: VariantInput[]) => Math.min(0, ...variants.map(({ id }) => id)) - 1;

/** One-of-a-kind copies are never made or removed along with a value. */
const regular = (variants: VariantInput[]) => variants.filter((v) => !v.one_of_a_kind);

/** The values of an option, in the order that shoppers see them. */
export function valuesOf(variants: VariantInput[], option: number): string[] {
    return [...new Set(regular(variants).map((v) => v.option_values[option] ?? ''))].filter(Boolean);
}

/** Splits "S, M, L" into values. The comma in "1,5 L" belongs to the number. */
export function splitValues(text: string): string[] {
    return text
        .split(/(?<!\d),|,(?!\d)/)
        .map((value) => value.trim())
        .filter(Boolean);
}

export function hasValue(values: string[], value: string): boolean {
    return values.some((other) => other.toLowerCase() === value.toLowerCase());
}

/** A copy of a variant with other values, and without what belongs to only one variant. */
export function copyVariant(variants: VariantInput[], from: VariantInput, values: string[]): VariantInput {
    return {
        ...from,
        id: newId(variants),
        sku: '',
        barcode: '',
        option_values: values,
        one_of_a_kind: false,
        image_url: '',
        photos: [],
        downloads: [],
    };
}

/**
 * Adds a variant for each of the combinations. One that was saved and then
 * removed comes back as it was. Others start as a copy of the variant that is
 * the most like them, so a new color of XL costs what XL costs.
 */
function addCombinations(variants: VariantInput[], combinations: string[][], saved: VariantInput[]): VariantInput[] {
    const all = [...variants];

    for (const values of combinations) {
        const before = saved.find((v) => sameValues(v.option_values, values) && all.every(({ id }) => id !== v.id));
        const alike = (v: VariantInput) => v.option_values.filter((value, i) => value === values[i]).length;
        const from = regular(variants).reduce<VariantInput | undefined>(
            (best, v) => (!best || alike(v) >= alike(best) ? v : best),
            undefined,
        );

        if (before ?? from) {
            all.splice(placeOf(all, values), 0, before ?? copyVariant(all, from!, values));
        }
    }

    return all;
}

/** Keeps S / Red next to S / Blue, without moving what is already there. */
function placeOf(variants: VariantInput[], values: string[]): number {
    for (let length = values.length - 1; length > 0; length--) {
        const last = variants.findLastIndex((v) =>
            sameValues(v.option_values.slice(0, length), values.slice(0, length)),
        );

        if (last >= 0) {
            return last + 1;
        }
    }

    return variants.length;
}

function combine(values: string[][]): string[][] {
    return values.reduce<string[][]>((all, next) => all.flatMap((start) => next.map((v) => [...start, v])), [[]]);
}

/** Every combination of the values that has no variant. */
export function missing({ options, variants }: Choices): string[][] {
    const values = options.map((_, i) => valuesOf(variants, i));

    if (options.length < 2 || values.reduce((product, { length }) => product * length, 1) > mostVariants) {
        return [];
    }

    return combine(values).filter((c) => !variants.some((v) => sameValues(v.option_values, c)));
}

export function addMissing(choices: Choices, saved: VariantInput[]): VariantInput[] {
    return addCombinations(choices.variants, missing(choices), saved);
}

/**
 * Adds a value to an option, with its variants. Only the new value's
 * combinations are made: those that someone removed before stay away. The first
 * value of an option goes to the variants that are already there.
 */
export function addValue({ options, variants }: Choices, option: number, value: string, saved: VariantInput[]) {
    if (valuesOf(variants, option).length === 0) {
        return variants.map((v) =>
            v.option_values[option] ? v : { ...v, option_values: v.option_values.with(option, value) },
        );
    }

    // Another option may not have any values yet...
    const values = options.map((_, i) => {
        const known = valuesOf(variants, i);

        return i === option ? [value] : known.length > 0 ? known : [''];
    });
    const added = combine(values).filter((c) => !variants.some((v) => sameValues(v.option_values, c)));

    return addCombinations(variants, added, saved);
}

export function renameValue(variants: VariantInput[], option: number, from: string, to: string): VariantInput[] {
    return variants.map((v) =>
        v.option_values[option] === from ? { ...v, option_values: v.option_values.with(option, to) } : v,
    );
}

/** Removes a value with its variants. The last value leaves them, waiting for another. */
export function removeValue(variants: VariantInput[], option: number, value: string): VariantInput[] {
    if (valuesOf(variants, option).length === 1) {
        return regularOnly(variants, (v) => ({ ...v, option_values: v.option_values.with(option, '') }));
    }

    return variants.filter((v) => v.one_of_a_kind || v.option_values[option] !== value);
}

const regularOnly = (variants: VariantInput[], change: (v: VariantInput) => VariantInput) =>
    variants.map((v) => (v.one_of_a_kind ? v : change(v)));

export function addOption({ options, variants }: Choices): Choices {
    return {
        options: [...options, ''],
        variants: variants.map((v) => ({ ...v, option_values: [...v.option_values, ''] })),
    };
}

/** Removes an option. Of the variants that only differed by it, the first one stays. */
export function removeOption({ options, variants }: Choices, option: number): Choices {
    const seen = new Set<string>();

    return {
        options: options.toSpliced(option, 1),
        variants: variants
            .map((v) => ({ ...v, option_values: v.option_values.toSpliced(option, 1) }))
            .filter((v) => {
                const key = JSON.stringify(v.option_values);
                const stays = v.one_of_a_kind || !seen.has(key);
                seen.add(key);

                return stays;
            }),
    };
}

/** The saved variants that go away with the next save. */
export function removed(saved: VariantInput[], variants: VariantInput[]): VariantInput[] {
    return saved.filter(
        (before) =>
            before.id > 0 &&
            // The server gives a new variant with the same options the old one's place...
            !variants.some(
                (v) => v.id === before.id || (v.id <= 0 && sameValues(v.option_values, before.option_values)),
            ),
    );
}

/** The part of a SKU that stands for some text, such as LIGHT-BLUE. */
export function skuPart(text: string): string {
    return text
        .toUpperCase()
        .replaceAll(/[^\p{L}\p{N}]+/gu, '-')
        .replaceAll(/^-|-$/g, '');
}

/** A short start for a product's SKUs, made of the first words of its title. */
export function skuStart(title: string): string {
    const [first = '', ...rest] = skuPart(title).split('-');

    return rest.reduce(
        ([start, open], word) =>
            open && start.length + word.length < 12 ? ([`${start}-${word}`, true] as const) : ([start, false] as const),
        [first.slice(0, 12), true] as readonly [string, boolean],
    )[0];
}

/** Gives a SKU such as TEE-S-RED to every variant that has none. */
export function fillSkus(variants: VariantInput[], start: string): VariantInput[] {
    const taken = new Set(variants.map((v) => v.sku.trim()));

    return regularOnly(variants, (v) => {
        if (v.sku.trim() !== '') {
            return v;
        }

        const wanted = [start.trim(), ...v.option_values.map(skuPart)].filter(Boolean).join('-');
        let sku = wanted;
        for (let n = 2; taken.has(sku); n++) {
            sku = `${wanted}-${n}`;
        }
        taken.add(sku);

        return { ...v, sku };
    });
}
