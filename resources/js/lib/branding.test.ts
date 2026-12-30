import { describe, expect, test } from 'vitest';

import { contrast, fontFaces, type Look, palette, styleOf } from './branding';

const plain: Look = {
    logo: null,
    logo_png: null,
    icon: null,
    heading_font: null,
    body_font: null,
    page_color: '',
    text_color: '',
    button_color: '',
    header_color: '',
    corners: 'soft',
    credits_slate: true,
};

const colors = (page: string, text: string, button: string, header = '') => ({
    page_color: page,
    text_color: text,
    button_color: button,
    header_color: header,
});

describe.each([
    ['nothing chosen', colors('', '', '')],
    ['paper and ink', colors('#ffefce', '#0d2535', '#f25a1c', '#0d2535')],
    ['cream and orange', colors('#fffdf7', '#1a1a1a', '#ff6b35')],
    ['a dark shop', colors('#14191c', '', '#c8d96f', '#000000')],
    ['a middle gray', colors('#808080', '#777777', '#7f7f7f', '#818181')],
    ['white on white', colors('#ffffff', '#ffffff', '#ffffff', '#ffffff')],
    ['yellow on red', colors('#d01010', '#e0c020', '#1010f0')],
])('with %s', (_, chosen) => {
    const { tokens, header, headerText } = palette(chosen);

    test('all text can be read', () => {
        for (const [text, areas] of [
            [tokens.foreground, [tokens.background, tokens.canvas, tokens.muted, tokens.accent]],
            [tokens['muted-foreground'], [tokens.background, tokens.canvas]],
            [tokens['primary-foreground'], [tokens.primary]],
            [tokens.destructive, [tokens.background, tokens.canvas, tokens['danger-soft']]],
            [headerText, [header]],
        ] as const) {
            for (const area of areas) {
                expect(contrast(text, area), `${text} on ${area}`).toBeGreaterThanOrEqual(4);
            }
        }
    });

    test('fields and the focus stand out', () => {
        expect(contrast(tokens.input, tokens.background)).toBeGreaterThanOrEqual(3);
        expect(contrast(tokens.ring, tokens.background)).toBeGreaterThanOrEqual(3);
    });
});

test('colors that work stay as they are', () => {
    const { tokens, headerText } = palette(colors('#ffefce', '#0d2535', '#f25a1c', '#0d2535'));

    expect(tokens).toMatchObject({ background: '#ffefce', foreground: '#0d2535', primary: '#f25a1c' });
    expect(tokens['primary-foreground']).toBe('#0d2535');
    expect(headerText).toBe('#ffefce');
});

test("without colors, the pages keep following the shopper's own setting", () => {
    expect(styleOf(plain).scheme).toBeUndefined();
    expect(styleOf(plain).style).not.toHaveProperty('--background');
    expect(styleOf({ ...plain, logo: { id: 1, url: '/a.svg', variable: false } }).scheme).toBe('light');
    expect(styleOf({ ...plain, page_color: '#101010' }).scheme).toBe('dark');
});

test('a font with one weight can still be bold', () => {
    const font = { id: 3, url: '/brand-files/a.woff2', variable: false };

    expect(fontFaces({ ...plain, body_font: font, heading_font: font })).toMatch(/^@font-face\{[^}]*font-weight:400;/);
    expect(fontFaces({ ...plain, heading_font: font })).toContain('font-weight:100 900');
    expect(styleOf({ ...plain, body_font: font }).style).toHaveProperty('--heading-font');
});
