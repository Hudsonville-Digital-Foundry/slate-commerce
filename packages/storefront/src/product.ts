import type { Product, Variant } from './client.js';

/** Finds the variant for a choice such as { Size: 'Small' }. */
export function findVariant(product: Product, choice: Record<string, string>): Variant | undefined {
    return product.variants.find((variant) =>
        product.options.every((option, index) => variant.option_values[index] === choice[option.name]),
    );
}
