import type { CSSProperties } from 'react';

export interface BrandFile {
    id: number;
    url: string;
    /** The font has every weight, instead of a single one. */
    variable: boolean;
}

/** How a store wants the pages that Slate hosts for its customers to look. An empty color is Slate's own. */
export interface Look {
    logo: BrandFile | null;
    /** The logo for emails, unless mail apps can show the other one. */
    logo_png: BrandFile | null;
    icon: BrandFile | null;
    heading_font: BrandFile | null;
    body_font: BrandFile | null;
    page_color: string;
    text_color: string;
    button_color: string;
    header_color: string;
    corners: 'square' | 'soft' | 'round';
    credits_slate: boolean;
}

/** What an empty color stands for. */
export const defaults = { page_color: '#ffffff', text_color: '#1f292e', button_color: '#34474f' };

type Color = [number, number, number];

const parse = (hex: string) => [1, 3, 5].map((at) => parseInt(hex.slice(at, at + 2), 16)) as Color;
const format = (color: Color) => `#${color.map((part) => Math.round(part).toString(16).padStart(2, '0')).join('')}`;

function brightness(hex: string) {
    const [r, g, b] = parse(hex).map((part) => {
        const share = part / 255;

        return share <= 0.04045 ? share / 12.92 : ((share + 0.055) / 1.055) ** 2.4;
    }) as Color;

    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function contrast(a: string, b: string) {
    const [dim, bright] = [brightness(a), brightness(b)].sort((x, y) => x - y) as [number, number];

    return (bright + 0.05) / (dim + 0.05);
}

/** The first color, with a share of the second one in it. */
function mix(a: string, b: string, share: number) {
    const other = parse(b);

    return format(parse(a).map((part, i) => part + (other[i]! - part) * share) as Color);
}

const darkest = '#000000';
const brightest = '#ffffff';
const opposite = (color: string) => (contrast(color, darkest) > contrast(color, brightest) ? darkest : brightest);

/** The color itself if it stands out enough from all of these, or else the closest one that does. */
function readable(color: string, behind: string[], least = 4.5) {
    const end = opposite(behind[0]!);

    for (let share = 0; share < 1; share += 0.05) {
        const candidate = mix(color, end, share);

        if (behind.every((each) => contrast(candidate, each) >= least)) {
            return candidate;
        }
    }

    return end;
}

/** The text for a colored area, out of the store's own colors if one of those can be read there. */
const textOn = (area: string, own: string[]) => own.find((color) => contrast(color, area) >= 4.5) ?? opposite(area);

/** Every color that the pages need, made from the few that staff choose. All of them can be read. */
export function palette(look: Pick<Look, 'page_color' | 'text_color' | 'button_color' | 'header_color'>) {
    const page = look.page_color || defaults.page_color;
    const button = look.button_color || defaults.button_color;
    const header = look.header_color || page;
    const dark = opposite(page) === brightest;
    const wanted = look.text_color || (dark ? '#f0f3f1' : defaults.text_color);

    const canvas = mix(page, wanted, 0.03);
    const muted = mix(page, wanted, 0.06);
    const accent = mix(page, button, 0.1);
    const areas = [page, canvas, muted, accent];
    const text = readable(wanted, areas);

    const soft = (color: string) => mix(page, color, 0.12);
    const [danger, success, warning] = dark ? ['#ef7a6f', '#7fd3e0', '#f1c765'] : ['#b3261e', '#0b5563', '#7a4f00'];
    const state = (color: string) => readable(color, [page, canvas, soft(color)]);

    return {
        dark,
        text,
        header,
        headerText: textOn(header, [text, page]),
        tokens: {
            background: page,
            canvas,
            card: page,
            popover: page,
            foreground: text,
            'card-foreground': text,
            'popover-foreground': text,
            primary: button,
            'primary-foreground': textOn(button, [page, text]),
            secondary: muted,
            'secondary-foreground': text,
            muted,
            'muted-foreground': readable(mix(text, page, 0.3), areas),
            accent,
            'accent-foreground': text,
            border: mix(page, text, 0.18),
            input: readable(mix(page, text, 0.45), [page, canvas], 3),
            ring: readable(button, [page, canvas], 3),
            brand: button,
            'brand-foreground': textOn(button, [page, text]),
            'brand-strong': readable(button, areas),
            destructive: state(danger!),
            'danger-soft': soft(danger!),
            success: state(success!),
            'success-soft': soft(success!),
            warning: state(warning!),
            'warning-soft': soft(warning!),
        },
    };
}

const radius = { square: '0px', soft: '0.625rem', round: '1.25rem' };

const family = (font: BrandFile) => `brand-${font.id}`;
const familyOr = (font: BrandFile | null) => font && `'${family(font)}', ui-sans-serif, system-ui, sans-serif`;

/** Whether the store has colors of its own. A logo counts, because it's made for one background. */
export const hasColors = (look: Look) =>
    !!(look.logo || look.page_color || look.text_color || look.button_color || look.header_color);

/** What goes on the element around a page, so that everything in it follows the store. */
export function styleOf(look: Look): { scheme?: 'light' | 'dark'; style: CSSProperties; header: CSSProperties } {
    const style: Record<string, string> = { '--radius': radius[look.corners] };
    const body = familyOr(look.body_font);
    const headings = familyOr(look.heading_font) ?? body;

    if (body) {
        style.fontFamily = body;
    }
    if (headings) {
        style['--heading-font'] = headings;
    }

    if (!hasColors(look)) {
        return { style, header: {} };
    }

    const { dark, tokens, header, headerText } = palette(look);
    for (const [name, color] of Object.entries(tokens)) {
        style[`--${name}`] = color;
    }
    const scheme = dark ? 'dark' : 'light';

    return { scheme, style: { ...style, colorScheme: scheme }, header: { background: header, color: headerText } };
}

/** Loads the fonts. A font with one weight leaves bold text in the body to the browser. */
export function fontFaces(look: Look) {
    const fonts = new Map<number, string>();
    const add = (font: BrandFile | null, weight: string) => {
        if (font && !fonts.has(font.id)) {
            fonts.set(
                font.id,
                `@font-face{font-family:'${family(font)}';src:url('${font.url}');font-weight:${weight};font-display:swap}`,
            );
        }
    };

    add(look.body_font, look.body_font?.variable ? '100 900' : '400');
    add(look.heading_font, '100 900');

    return [...fonts.values()].join('');
}
