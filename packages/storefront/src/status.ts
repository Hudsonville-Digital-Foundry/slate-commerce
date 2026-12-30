import { type Client, SlateError } from './client.js';

export interface StoreStatus {
    /** False while Slate can't be reached, or is closed for a moment. */
    open: boolean;
}

export interface StatusStore {
    getState: () => StoreStatus;
    /** Calls back when the store goes down and when it's back, and returns a function that stops it. */
    subscribe: (listener: () => void) => () => void;
    /** Starts asking, and returns a function that stops it. Call it once in the browser. */
    watch: () => () => void;
}

export interface StatusOptions {
    /** How long an answer counts, in milliseconds, also on the next page. A minute by default. */
    fresh?: number;
    /** How often to ask while the store is down, in milliseconds. 30 seconds by default. */
    again?: number;
}

const seenKey = 'slate-seen';

/**
 * Knows whether the store works, for a site that stays up without it. Shoppers
 * can then look around, and hear that they can't check out right now.
 */
export function createStatus(client: Client, { fresh = 60_000, again = 30_000 }: StatusOptions = {}): StatusStore {
    const listeners = new Set<() => void>();
    let state: StoreStatus = { open: true };
    let timer: ReturnType<typeof setTimeout> | undefined;
    let checking = false;
    let watching = false;

    /** Null when it's the visitor who is offline. */
    const reach = async (): Promise<boolean | null> => {
        let late: ReturnType<typeof setTimeout> | undefined;

        try {
            await Promise.race([
                client.store(),
                new Promise((_, reject) => {
                    late = setTimeout(() => reject(new Error('Slate took too long to answer')), 8000);
                }),
            ]);

            return true;
        } catch (error) {
            if (error instanceof SlateError) {
                return error.status < 500;
            }

            return navigator.onLine ? false : null;
        } finally {
            clearTimeout(late);
        }
    };

    const check = async () => {
        if (checking) {
            return;
        }

        checking = true;
        clearTimeout(timer);
        let open = await reach();

        if (open === false && state.open) {
            // One request can always go wrong...
            await new Promise((resolve) => setTimeout(resolve, 3000));
            open = await reach();
        }

        checking = false;

        if (!watching) {
            return;
        }

        remember(open === true);

        if (open !== null && open !== state.open) {
            state = { open };
            listeners.forEach((listener) => listener());
        }

        if (!state.open && document.visibilityState === 'visible') {
            timer = setTimeout(check, again);
        }
    };

    const look = () => {
        if (document.visibilityState === 'visible' && (!state.open || Date.now() - seen() > fresh)) {
            void check();
        }
    };

    return {
        getState: () => state,
        subscribe(listener) {
            listeners.add(listener);

            return () => listeners.delete(listener);
        },
        watch() {
            watching = true;
            look();
            document.addEventListener('visibilitychange', look);
            window.addEventListener('online', check);

            return () => {
                watching = false;
                clearTimeout(timer);
                document.removeEventListener('visibilitychange', look);
                window.removeEventListener('online', check);
            };
        },
    };
}

// Where the browser blocks storage, every page asks...
function seen(): number {
    try {
        return Number(sessionStorage.getItem(seenKey) ?? 0);
    } catch {
        return 0;
    }
}

function remember(works: boolean) {
    try {
        if (works) {
            sessionStorage.setItem(seenKey, String(Date.now()));
        } else {
            sessionStorage.removeItem(seenKey);
        }
    } catch {
        // See above...
    }
}
