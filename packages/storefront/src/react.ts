import { useSyncExternalStore } from 'react';

import type { CartState, CartStore } from './cart.js';

const empty: CartState = { cart: null, busy: false, error: null };

/** Renders a component again whenever the cart changes. */
export function useCart(store: CartStore): CartState {
    return useSyncExternalStore(store.subscribe, store.getState, () => empty);
}
