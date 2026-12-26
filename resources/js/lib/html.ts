const known = new Set(
    (
        'h1 h2 h3 h4 h5 h6 p br hr blockquote pre code strong b em i u s strike del a ul ol li img ' +
        'table colgroup col thead tbody tfoot tr th td div span meta'
    ).split(' '),
);

const embeds = /^(https?:)?\/\/((www\.)?youtube(-nocookie)?\.com\/embed|player\.vimeo\.com\/video)\//;

/** Whether the editor can show everything in this HTML, so that changing the text there loses nothing. */
export function isPlain(html: string): boolean {
    // Most texts have none of this, and the editor asks after every key...
    if (!/\s(style|class|id)\s*=|<(?!\/?(p|br|h[2-4]|ul|ol|li|strong|em|a)\b)/i.test(html)) {
        return true;
    }

    const page = new DOMParser().parseFromString(html, 'text/html');

    return [...page.querySelectorAll('head > :not(meta), body *')].every((element) => {
        const name = element.localName;

        return (
            (known.has(name) || (name === 'iframe' && embeds.test(element.getAttribute('src') ?? ''))) &&
            !['style', 'class', 'id'].some((attribute) => element.getAttribute(attribute))
        );
    });
}

/** Puts paragraphs, items and rows on lines of their own, to read them more easily. */
export function inLines(html: string): string {
    return html.replace(
        /(<\/(?:p|h[1-6]|ul|ol|li|blockquote|pre|table|tr|div)>|<(?:ul|ol|tbody|hr)>)(?=<(?!\/(?:li|td|th|blockquote)>))/gi,
        '$1\n',
    );
}

/** What the editor wrote, without the widths it gives tables on screen and the empty lines at the end. */
export function tidy(html: string): string {
    return html
        .replace(/<colgroup>.*?<\/colgroup>/gs, '')
        .replace(/<table style="[^"]*">/g, '<table>')
        .replace(/(<p><\/p>)+$/, '');
}
