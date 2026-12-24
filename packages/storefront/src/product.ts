import type { OwnPrice, Product, Variant } from './client.js';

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
