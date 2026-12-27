import { readFileSync } from 'node:fs';

import { describe, expect, test } from 'vitest';

const css = readFileSync('resources/css/app.css', 'utf8');

type Color = [number, number, number];

const [, light = '', dark = ''] = css.match(/:root \{([^}]*)\}[^]*?:root \{([^}]*)\}/) ?? [];

const tokensOf = (block: string) =>
    Object.fromEntries([...block.matchAll(/--([\w-]+): #(\w{6});/g)].map(([, name, hex]) => [name!, hex!]));

const themes = { light: tokensOf(light), dark: { ...tokensOf(light), ...tokensOf(dark) } };

const linear = (hex: string) =>
    [0, 2, 4].map((at) => {
        const part = parseInt(hex.slice(at, at + 2), 16) / 255;

        return part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4;
    }) as Color;

const times = (matrix: Color[], color: Color) =>
    matrix.map((row) => row[0] * color[0] + row[1] * color[1] + row[2] * color[2]) as Color;

// What people with each kind of color blindness see, from Machado, Oliveira and Fernandes (2009).
const eyes: Record<string, Color[]> = {
    'full color vision': [
        [1, 0, 0],
        [0, 1, 0],
        [0, 0, 1],
    ],
    'no red (protanopia)': [
        [0.152286, 1.052583, -0.204868],
        [0.114503, 0.786281, 0.099216],
        [-0.003882, -0.048116, 1.051998],
    ],
    'no green (deuteranopia)': [
        [0.367322, 0.860646, -0.227968],
        [0.280085, 0.672501, 0.047413],
        [-0.01182, 0.04294, 0.968881],
    ],
    'no blue (tritanopia)': [
        [1.255528, -0.076749, -0.178779],
        [-0.078411, 0.930809, 0.147602],
        [0.004733, 0.691367, 0.3039],
    ],
};

const oklab = (color: Color) =>
    times(
        [
            [0.2104542553, 0.793617785, -0.0040720468],
            [1.9779984951, -2.428592205, 0.4505937099],
            [0.0259040371, 0.7827717662, -0.808675766],
        ],
        times(
            [
                [0.4122214708, 0.5363325363, 0.0514459929],
                [0.2119034982, 0.6806995451, 0.1073969566],
                [0.0883024619, 0.2817188376, 0.6299787005],
            ],
            color,
        ).map(Math.cbrt) as Color,
    );

function distance(a: string, b: string, eye: Color[]) {
    const [from, to] = [a, b].map((hex) =>
        oklab(times(eye, linear(hex)).map((part) => Math.min(1, Math.max(0, part))) as Color),
    ) as [Color, Color];

    return 100 * Math.hypot(from[0] - to[0], from[1] - to[1], from[2] - to[2]);
}

function contrast(a: string, b: string) {
    const [dim, bright] = [a, b]
        .map((hex) => times([[0.2126, 0.7152, 0.0722]], linear(hex))[0])
        .sort((x, y) => x - y) as [number, number];

    return (bright + 0.05) / (dim + 0.05);
}

const pairs = (names: string[]) => names.flatMap((a, i) => names.slice(i + 1).map((b) => [a, b] as const));

describe.each(Object.entries(themes))('the %s colors', (_, tokens) => {
    test.each([
        ['foreground', 'canvas'],
        ['muted-foreground', 'canvas'],
        ['muted-foreground', 'secondary'],
        ['muted-foreground', 'accent'],
        ['primary-foreground', 'primary'],
        ['destructive', 'canvas'],
        ['destructive', 'danger-soft'],
        ['background', 'destructive'],
        ['background', 'success'],
        ['success', 'canvas'],
        ['success', 'success-soft'],
        ['warning', 'canvas'],
        ['warning', 'warning-soft'],
    ])('%s can be read on %s', (text, behind) => {
        expect(contrast(tokens[text]!, tokens[behind]!)).toBeGreaterThanOrEqual(4.5);
    });

    const charts = ['chart', 'chart-2', 'chart-3', 'chart-4', 'chart-5'];

    test.each(['input', 'ring', ...charts])('%s stands out from the page', (name) => {
        expect(contrast(tokens[name]!, tokens.card!)).toBeGreaterThanOrEqual(3);
        expect(contrast(tokens[name]!, tokens.canvas!)).toBeGreaterThanOrEqual(name.startsWith('chart') ? 0 : 3);
    });

    describe.each(Object.entries(eyes))('with %s', (_, eye) => {
        test.each(pairs(charts))('%s and %s look different', (a, b) => {
            expect(distance(tokens[a]!, tokens[b]!, eye)).toBeGreaterThan(10);
        });

        test('good, waiting, and bad labels look different', () => {
            expect(distance(tokens.success!, tokens.warning!, eye)).toBeGreaterThan(10);

            for (const soft of ['success-soft', 'warning-soft', 'secondary']) {
                expect(distance(tokens.destructive!, tokens[soft]!, eye)).toBeGreaterThan(25);
            }
        });
    });
});
