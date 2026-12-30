import { describe, expect, it } from 'vite-plus/test';

import {
    begin,
    dropAt,
    duplicate,
    find,
    htmlOf,
    insert,
    move,
    named,
    type Part,
    placeOf,
    remove,
    update,
} from './email-designer';

const part = (id: string, more: Partial<Part> = {}): Part => ({
    id,
    kind: 'text',
    text: id,
    url: '',
    image_url: '',
    product_id: 0,
    ...more,
});

const email = () => [part('a'), part('cols', { kind: 'columns', columns: [[part('b'), part('c')], []] }), part('d')];

const outline = (parts: Part[]): unknown[] =>
    parts.map(({ id, columns }) => (columns ? [id, ...columns.map(outline)] : id));

describe('the parts of an email', () => {
    it('move up and down, and in and out of columns', () => {
        const parts = email();

        expect(outline(move(parts, 'a', { parent: null, column: 0, index: 3 }))).toEqual([
            ['cols', ['b', 'c'], []],
            'd',
            'a',
        ]);
        expect(outline(move(parts, 'd', { parent: null, column: 0, index: 0 }))).toEqual([
            'd',
            'a',
            ['cols', ['b', 'c'], []],
        ]);
        expect(outline(move(parts, 'b', { parent: 'cols', column: 0, index: 2 }))).toEqual([
            'a',
            ['cols', ['c', 'b'], []],
            'd',
        ]);
        expect(outline(move(parts, 'b', { parent: 'cols', column: 1, index: 0 }))).toEqual([
            'a',
            ['cols', ['c'], ['b']],
            'd',
        ]);
        expect(outline(move(parts, 'a', { parent: 'cols', column: 1, index: 0 }))).toEqual([
            ['cols', ['b', 'c'], ['a']],
            'd',
        ]);
        expect(outline(move(parts, 'c', { parent: null, column: 0, index: 0 }))).toEqual([
            'c',
            'a',
            ['cols', ['b'], []],
            'd',
        ]);
    });

    it('stay when a move makes no difference, or no sense', () => {
        const parts = email();

        expect(move(parts, 'a', { parent: null, column: 0, index: 0 })).toBe(parts);
        expect(move(parts, 'a', { parent: null, column: 0, index: 1 })).toBe(parts);
        expect(move(parts, 'cols', { parent: 'cols', column: 0, index: 0 })).toBe(parts);
        expect(insert(parts, part('x', { kind: 'columns' }), { parent: 'cols', column: 0, index: 0 })).toBe(parts);
    });

    it('can be changed, copied, and removed anywhere', () => {
        const parts = email();
        const [copied, id] = duplicate(parts, 'cols');
        const copy = find(copied, id);

        expect(find(update(parts, 'c', { text: 'New' }), 'c')?.text).toBe('New');
        expect(outline(remove(parts, 'b'))).toEqual(['a', ['cols', ['c'], []], 'd']);
        expect(placeOf(copied, id)?.index).toBe(2);
        expect(copy?.columns?.[0]?.map(({ text }) => text)).toEqual(['b', 'c']);
        expect(copy?.columns?.[0]?.[0]?.id).not.toBe('b');
    });

    it('begin like the one next to them, but leave their background when they go in a column', () => {
        const near = part('a', { tone: 'soft', align: 'center' });
        const button = begin('button', 'https://corner.shop', near);

        expect(button).toMatchObject({ url: 'https://corner.shop', tone: 'soft', align: 'center' });
        expect(find(insert(email(), button, { parent: 'cols', column: 1, index: 0 }), button.id)?.tone).toBeUndefined();
    });

    it('get names, also those in columns', () => {
        const parts = named([
            { ...part('a'), id: undefined },
            { ...part('b'), columns: [[{ ...part('c'), id: undefined }]] },
        ]);

        expect(parts[0]?.id).toBeTruthy();
        expect(parts[1]?.id).toBe('b');
        expect(parts[1]?.columns?.[0]?.[0]?.id).toBeTruthy();
    });

    it('keep the lines of a text without formatting', () => {
        expect(htmlOf({ text: 'Hi <you>,\n\nOne\nTwo' })).toBe('<p>Hi &lt;you&gt;,</p><p>One<br>Two</p>');
        expect(htmlOf({ text: 'Old', html: '<p>New</p>' })).toBe('<p>New</p>');
    });
});

describe('dropping', () => {
    const box = (left: number, top: number, width: number, height: number) => ({ left, top, width, height });
    const zones = [
        { parent: null, column: 0, box: box(0, 0, 600, 300), parts: [box(0, 0, 600, 100), box(0, 100, 600, 200)] },
        { parent: 'cols', column: 0, box: box(36, 130, 250, 140), parts: [box(36, 130, 250, 40)] },
        { parent: 'cols', column: 1, box: box(310, 130, 250, 140), parts: [] },
    ];

    it('goes between the closest parts', () => {
        expect(dropAt(zones, 'text', 300, 20)?.place).toEqual({ parent: null, column: 0, index: 0 });
        expect(dropAt(zones, 'text', 300, 80)).toEqual({
            place: { parent: null, column: 0, index: 1 },
            line: { left: 0, top: 100, width: 600 },
        });
        expect(dropAt(zones, 'text', 300, 900)?.place.index).toBe(2);
    });

    it('goes into a column, except for columns', () => {
        expect(dropAt(zones, 'text', 100, 200)?.place).toEqual({ parent: 'cols', column: 0, index: 1 });
        expect(dropAt(zones, 'text', 400, 200)?.place).toEqual({ parent: 'cols', column: 1, index: 0 });
        expect(dropAt(zones, 'columns', 100, 150)?.place.parent).toBeNull();
    });

    it('goes nowhere next to the email', () => {
        expect(dropAt(zones, 'text', 800, 50)).toBeNull();
    });
});
