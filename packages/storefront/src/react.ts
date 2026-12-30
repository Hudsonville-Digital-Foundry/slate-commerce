import { useSyncExternalStore } from 'react';

import type { AccountState, AccountStore } from './account.js';
import type { CartState, CartStore } from './cart.js';
import type { StatusStore, StoreStatus } from './status.js';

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

const working: StoreStatus = { open: true };

/** Renders a component again when the store goes down, and when it's back. */
export function useStatus(store: StatusStore): StoreStatus {
    return useSyncExternalStore(store.subscribe, store.getState, () => working);
}
