import type { Block, BlockKind } from '@/lib/campaigns';

/** A block as the designer has it, always with a name of its own. */
export type Part = Omit<Block, 'id' | 'columns'> & { id: string; columns?: Part[][] };

/** Where a part is, or goes: between the others of the email itself, or of a column. */
export interface Place {
    /** The columns that it's in, or null for the email itself. */
    parent: string | null;
    column: number;
    index: number;
}

let made = 0;
const newID = () => `${Date.now().toString(36)}${(made++).toString(36)}${Math.random().toString(36).slice(2, 6)}`;

/** Names the parts that have no name yet, such as those of emails from before the designer. */
export function named(blocks: Block[]): Part[] {
    return blocks.map(({ id, columns, ...block }) => ({
        ...block,
        id: id || newID(),
        ...(columns && { columns: columns.map(named) }),
    }));
}

const beginnings: Partial<Record<BlockKind, Partial<Part>>> = {
    product: { source: 'newest', count: 2, per_row: 2 },
    discount: { text: 'Your code', align: 'center' },
    columns: { columns: [[], []] },
};

/** A new part, like the others next to it. */
export function begin(kind: BlockKind, site: string, near?: Part): Part {
    return {
        kind,
        text: '',
        url: kind === 'button' ? site : '',
        image_url: '',
        product_id: 0,
        align: ['heading', 'text', 'button'].includes(kind) ? near?.align : undefined,
        ...(near?.tone ? { tone: near.tone, color: near.color } : {}),
        ...beginnings[kind],
        id: newID(),
    };
}

export function find(parts: Part[], id: string | null): Part | undefined {
    for (const part of parts) {
        const found = part.id === id ? part : part.columns?.flat().find((nested) => nested.id === id);

        if (found) {
            return found;
        }
    }
}

export function placeOf(parts: Part[], id: string): Place | undefined {
    const index = parts.findIndex((part) => part.id === id);

    if (index >= 0) {
        return { parent: null, column: 0, index };
    }

    for (const part of parts) {
        for (const [column, nested] of (part.columns ?? []).entries()) {
            const at = nested.findIndex((each) => each.id === id);

            if (at >= 0) {
                return { parent: part.id, column, index: at };
            }
        }
    }
}

/** The parts above and below a place. */
export function around(parts: Part[], { parent, column }: Pick<Place, 'parent' | 'column'>): Part[] {
    return parent === null ? parts : (find(parts, parent)?.columns?.[column] ?? []);
}

function change(parts: Part[], place: Pick<Place, 'parent' | 'column'>, with_: (parts: Part[]) => Part[]): Part[] {
    if (place.parent === null) {
        return with_(parts);
    }

    return parts.map((part) =>
        part.id === place.parent
            ? { ...part, columns: part.columns?.map((nested, i) => (i === place.column ? with_(nested) : nested)) }
            : part,
    );
}

/** Parts in a column have the background of the columns, and columns can't go in columns. */
export const fits = (kind: BlockKind, { parent }: Pick<Place, 'parent'>) => parent === null || kind !== 'columns';

export function insert(parts: Part[], part: Part, place: Place): Part[] {
    if (!fits(part.kind, place)) {
        return parts;
    }

    const put = place.parent === null ? part : { ...part, tone: undefined, color: undefined };

    return change(parts, place, (now) => now.toSpliced(place.index, 0, put));
}

export function remove(parts: Part[], id: string): Part[] {
    const place = placeOf(parts, id);

    return place ? change(parts, place, (now) => now.toSpliced(place.index, 1)) : parts;
}

/** Moves a part to a place, as the places are before it moves. */
export function move(parts: Part[], id: string, to: Place): Part[] {
    const part = find(parts, id);
    const from = placeOf(parts, id);

    if (!part || !from || to.parent === id || !fits(part.kind, to)) {
        return parts;
    }

    const same = from.parent === to.parent && from.column === to.column;
    if (same && (to.index === from.index || to.index === from.index + 1)) {
        return parts;
    }

    return insert(remove(parts, id), part, { ...to, index: same && to.index > from.index ? to.index - 1 : to.index });
}

export function update(parts: Part[], id: string, values: Partial<Part>): Part[] {
    const place = placeOf(parts, id);

    return place
        ? change(parts, place, (now) => now.map((part) => (part.id === id ? { ...part, ...values } : part)))
        : parts;
}

/** Puts a copy right below a part, and says which one that is. */
export function duplicate(parts: Part[], id: string): [Part[], string] {
    const part = find(parts, id);
    const place = placeOf(parts, id);

    if (!part || !place) {
        return [parts, id];
    }

    const renamed = (each: Part): Part => ({
        ...each,
        id: newID(),
        ...(each.columns ? { columns: each.columns.map((nested) => nested.map(renamed)) } : {}),
    });
    const copy = renamed(part);

    return [insert(parts, copy, { ...place, index: place.index + 1 }), copy.id];
}

/** What the server made of a text without formatting, for the editor. */
export function htmlOf({ html, text }: Pick<Part, 'html' | 'text'>): string {
    if (html || !text) {
        return html ?? '';
    }

    const safe = text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');

    return safe
        .split(/\n{2,}/)
        .map((paragraph) => `<p>${paragraph.replaceAll('\n', '<br>')}</p>`)
        .join('');
}

export interface Box {
    left: number;
    top: number;
    width: number;
    height: number;
}

/** Where parts can go: the email itself, or a column, with what is in it from top to bottom. */
export interface Zone extends Pick<Place, 'parent' | 'column'> {
    box: Box;
    parts: Box[];
}

export interface Drop {
    place: Place;
    /** The line that shows where it goes. */
    line: Pick<Box, 'left' | 'top' | 'width'>;
}

/** Finds the place that is closest to a point. */
export function dropAt(zones: Zone[], kind: BlockKind, x: number, y: number): Drop | null {
    const inside = ({ box }: Zone) =>
        x >= box.left && x <= box.left + box.width && y >= box.top && y <= box.top + box.height;
    const zone =
        zones.find((each) => each.parent !== null && fits(kind, each) && inside(each)) ??
        zones.find((each) => each.parent === null);

    if (!zone || x < zone.box.left - 60 || x > zone.box.left + zone.box.width + 60) {
        return null;
    }

    const { box, parts } = zone;
    const index = parts.filter((part) => y > part.top + part.height / 2).length;
    const above = parts[index - 1];
    const below = parts[index];
    const top =
        above && below
            ? (above.top + above.height + below.top) / 2
            : above
              ? above.top + above.height
              : (below?.top ?? box.top + box.height / 2);

    return {
        place: { parent: zone.parent, column: zone.column, index },
        line: { left: box.left, top, width: box.width },
    };
}

/**
 * Makes a page like another one with as few changes as possible, so that pictures don't blink and
 * the page stays where it is.
 */
export function morph(from: Element, to: Element) {
    for (const name of from.getAttributeNames()) {
        if (!to.hasAttribute(name)) {
            from.removeAttribute(name);
        }
    }
    for (const { name, value } of to.attributes) {
        if (from.getAttribute(name) !== value) {
            from.setAttribute(name, value);
        }
    }

    const wanted = [...to.childNodes];
    while (from.childNodes.length > wanted.length) {
        from.lastChild?.remove();
    }

    for (const [i, node] of wanted.entries()) {
        const old = from.childNodes[i];

        if (!old) {
            from.append(from.ownerDocument.importNode(node, true));
        } else if (old.nodeType !== node.nodeType || old.nodeName !== node.nodeName) {
            old.replaceWith(from.ownerDocument.importNode(node, true));
        } else if (node.nodeType === 1) {
            morph(old as Element, node as Element);
        } else if (old.nodeValue !== node.nodeValue) {
            old.nodeValue = node.nodeValue;
        }
    }
}
