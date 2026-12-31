/** A product, everything with a tag, or everything in a collection. */
export interface Goods {
    kind: 'product' | 'tag' | 'collection';
    id?: number;
    tag?: string;
    /** Missing for a product or a collection that is gone. */
    name?: string;
}

/** What a discount or a reward is good for. Zero is no limit, and an empty list is everything. */
export interface Limits {
    applies_to: Goods[];
    highest_price: number;
    most_off: number;
}

export const kinds: Record<Goods['kind'], string> = { product: 'Product', tag: 'Tag', collection: 'Collection' };

export const goodsKey = ({ kind, id, tag }: Goods) => `${kind}:${tag?.toLowerCase() ?? id}`;

export const nameOf = ({ kind, tag, name }: Goods) =>
    name || tag || (kind === 'product' ? 'a deleted product' : 'a deleted collection');

const list = new Intl.ListFormat('en', { type: 'disjunction' });

/** Says what the limits are, such as "Good for Boosters or Sleeves, up to $20.00 each", or nothing. */
export function describeLimits(limits: Limits, money: (amount: number) => string) {
    const { applies_to: goods, highest_price: price, most_off: most } = limits;
    const names = goods.slice(0, 3).map(nameOf);

    if (goods.length > names.length) {
        names.push(`${goods.length - names.length} more`);
    }

    const about = [
        goods.length > 0 && `for ${list.format(names)}`,
        price > 0 && `${goods.length > 0 ? '' : 'for items '}up to ${money(price)} each`,
        most > 0 && `${money(most)} off at most`,
    ]
        .filter(Boolean)
        .join(', ');

    return about && about.charAt(0).toUpperCase() + about.slice(1);
}
