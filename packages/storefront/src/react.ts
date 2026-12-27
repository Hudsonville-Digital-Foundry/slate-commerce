import { useSyncExternalStore } from 'react';

import type { AccountState, AccountStore } from './account.js';
import type { CartState, CartStore } from './cart.js';

const empty: CartState = { cart: null, busy: false, error: null };

/** Renders a component again whenever the cart changes. */
export function useCart(store: CartStore): CartState {
    return useSyncExternalStore(store.subscribe, store.getState, () => empty);
}

const guest: AccountState = { account: null, ready: false, busy: false, canText: false, error: null };

/** Renders a component again whenever someone signs in or out, or changes their account. */
export function useAccount(store: AccountStore): AccountState {
    return useSyncExternalStore(store.subscribe, store.getState, () => guest);
}
