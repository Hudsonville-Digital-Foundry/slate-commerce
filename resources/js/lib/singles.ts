import type { Product, Variant } from '@/types';

export interface Game {
    id: string;
    name: string;
}

export interface Condition {
    code: string;
    name: string;
}

export interface Offer {
    cash: number;
    credit: number;
}

/** Copies of a card in one condition and finish, or one graded copy. */
export interface Single {
    id: number;
    variant_id: number;
    /** Empty when the card is graded. */
    condition: string;
    finish: string;
    grader: string;
    grade: string;
    cert_number: string;
    market_price: number | null;
    market_priced_at: string | null;
    follows_market: boolean;
    /** A price that is far from the current one, so it waits for staff. */
    proposed_price: number | null;
    card: {
        product_id: number;
        game_name: string;
        set_name: string;
        number: string;
        name: string;
        rarity: string;
        language: string;
        product: Product;
    };
    variant: Variant;
}

/** A card that a catalog knows. */
export interface CatalogCard {
    source: string;
    source_id: string;
    game: Game;
    set_code: string;
    set_name: string;
    number: string;
    name: string;
    rarity: string;
    language: string;
    finishes: string[];
    image_url: string;
}

export interface CardDetails {
    card: CatalogCard;
    suggestions: { condition: string; finish: string; market: number; price: number; offer: Offer }[];
    have: { condition: string; finish: string; grader: string; grade: string; price: number; on_hand: number }[];
    problem: string;
}

export interface OfferRule {
    game: string;
    rarity: string;
    condition: string;
    from: number | null;
    below: number | null;
    in_stock: number;
    cash_percent: number;
    credit_percent: number;
}

export interface Pricing {
    percent: number;
    minimum_price: number;
    rounding: string;
    cash_percent: number;
    credit_percent: number;
    offer_rules: OfferRule[];
    lightly_played_percent: number;
    moderately_played_percent: number;
    heavily_played_percent: number;
    damaged_percent: number;
    hold_percent: number;
}

/** Where a card is from, such as Magic 2010 #146. */
export const printing = (card: { set_name: string; number: string }) =>
    [card.set_name, card.number && `#${card.number}`].filter(Boolean).join(' ');

/** What the store pays for a card, in words. */
export function offerText({ cash, credit }: Offer, money: (amount: number) => string): string {
    if (cash === 0 && credit === 0) {
        return "Don't buy";
    }

    if (cash === 0 || credit === 0) {
        return cash === 0 ? `${money(credit)}, only credit` : `${money(cash)}, only cash`;
    }

    return `${money(cash)} or ${money(credit)}`;
}
