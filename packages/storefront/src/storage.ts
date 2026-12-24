export type Memory = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;

/** Falls back to memory on a server, and where the browser blocks storage. */
export function browserStorage(): Memory {
    try {
        globalThis.localStorage.getItem('');

        return globalThis.localStorage;
    } catch {
        const values = new Map<string, string>();

        return {
            getItem: (name) => values.get(name) ?? null,
            setItem: (name, value) => void values.set(name, value),
            removeItem: (name) => void values.delete(name),
        };
    }
}
