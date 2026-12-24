import { usePage } from '@inertiajs/react';

import { Select } from '@/components/field';

/** Finds the name of a store. It's null while there is only one, because then nobody has to be told. */
export function useStoreName() {
    const { stores = [] } = usePage().props;

    return (id: number) => (stores.length > 1 ? (stores.find((store) => store.id === id)?.name ?? null) : null);
}

/** A filter of a list that shows every store at first. */
export function StoreFilter({ value }: { value: number }) {
    const { stores = [] } = usePage().props;

    if (stores.length < 2) {
        return null;
    }

    return (
        <Select
            name="store_id"
            aria-label="Store"
            defaultValue={value ? String(value) : ''}
            options={[['', 'All stores'], ...stores.map(({ id, name }): [string, string] => [String(id), name])]}
        />
    );
}
