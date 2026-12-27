import { expect, test } from 'vitest';

import { customerLabel } from './customers';

test('customers without a name are called by their email address or number', () => {
    expect(customerLabel({ id: 7, name: 'Ada Lovelace', email: 'ada@example.com' })).toBe('Ada Lovelace');
    expect(customerLabel({ id: 7, name: '', email: 'ada@example.com' })).toBe('ada@example.com');
    expect(customerLabel({ id: 7, name: '', email: null })).toBe('Customer #7');
    expect(customerLabel({ id: 7, name: 'Customer', email: '' })).toBe('Customer #7');
    expect(customerLabel({ id: 7, name: 'Customer Jones', email: '' })).toBe('Customer Jones');
});
