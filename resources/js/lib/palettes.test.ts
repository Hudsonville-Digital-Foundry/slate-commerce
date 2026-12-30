import { expect, test } from 'vitest';

import { palette } from './branding';
import palettes from './palettes.json';

// Emails get their colors from actions/branding/palette.go, whose test reads the same file.
test.each(palettes)('emails and pages have the same colors: $name', ({ look, palette: colors }) => {
    const { dark, text, header, headerText, tokens } = palette(look);

    expect({
        dark,
        page: tokens.background,
        around: tokens.muted,
        text,
        muted: tokens['muted-foreground'],
        border: tokens.border,
        button: tokens.primary,
        button_text: tokens['primary-foreground'],
        link: tokens['brand-strong'],
        header,
        header_text: headerText,
    }).toEqual(colors);
});
