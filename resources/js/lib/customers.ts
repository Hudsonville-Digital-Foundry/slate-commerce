import type { Order } from '@/types';

export const customerNumber = (id: number) => `Customer #${id}`;

/** A name, or nothing when it only says "Customer". Some tills fill that in for people who gave no name. */
export function realName(...parts: string[]) {
    const name = parts.join(' ').trim();

    return name.toLowerCase() === 'customer' ? '' : name;
}

/** What to call someone. A number tells apart those who gave neither a name nor an email address. */
export function customerLabel({ id, name, email }: { id: number; name: string; email: string | null }) {
    return realName(name) || email || customerNumber(id);
}

/** Who bought something, or nothing for a sale to someone unknown. */
export function buyerOf({ email, shipping_address: address, customer_id: id }: Order) {
    return email || (address && realName(address.first_name, address.last_name)) || (id ? customerNumber(id) : '');
}
