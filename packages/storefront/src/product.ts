import type { OwnPrice, Product, SubscriptionPlan, Variant } from './client.js';

/** Finds the variant for a choice such as { Size: 'Small' }. */
export function findVariant(product: Product, choice: Record<string, string>): Variant | undefined {
    return product.variants.find((variant) =>
        product.options.every((option, index) => variant.option_values[index] === choice[option.name]),
    );
}

/** The product with what a signed-in customer pays, from client.account.prices. */
export function withPrices(product: Product, prices: OwnPrice[]): Product {
    const own = new Map(prices.map((price) => [price.variant_id, price]));
    const variants = product.variants.map((variant) => {
        const price = own.get(variant.id)?.price;

        return price === undefined || price === variant.price ? variant : { ...variant, price, compare_at_price: null };
    });
    const amounts = variants.map(({ price }) => price);

    return amounts.length === 0
        ? product
        : { ...product, variants, price_min: Math.min(...amounts), price_max: Math.max(...amounts) };
}

/**
 * Splits a product whose copies differ, such as a trading card. `regular` is the
 * product with only the variants that shoppers choose by its options, without
 * those that are sold out. `copies` are the ones to list by themselves, because
 * there is no other like them. Any other product stays whole, without copies.
 */
export function splitCopies(product: Product): { regular: Product; copies: Variant[] } {
    if (!hasCopies(product)) {
        return { regular: product, copies: [] };
    }

    const available = product.variants.filter((variant) => variant.available);
    const variants = available.filter((variant) => !variant.one_of_a_kind);
    const options = product.options.map((option, index) => ({
        ...option,
        values: option.values.filter((value) => variants.some((variant) => variant.option_values[index] === value)),
    }));

    return {
        regular: { ...product, options, variants },
        copies: available.filter((variant) => variant.one_of_a_kind),
    };
}

/** Whether a product's copies differ from each other and come and go, so that splitCopies has something to do. */
export function hasCopies(product: Product): boolean {
    return !!product.card || product.variants.some((variant) => variant.one_of_a_kind);
}

/** What to call a copy in a list, such as PSA 9. The certification number is in its card. */
export function copyName(variant: Variant): string {
    const { card } = variant;

    if (!card?.grader) {
        return variant.title;
    }

    const name = `${card.grader} ${card.grade}`;

    return card.finish && card.finish !== 'Normal' ? `${name}, ${card.finish}` : name;
}

/** What a variant costs each time for someone who subscribes, or its own price without a plan. */
export function planPrice(price: number, plan?: Pick<SubscriptionPlan, 'percent_off'> | null): number {
    return plan ? price - Math.floor((price * plan.percent_off + 5_000) / 10_000) : price;
}
