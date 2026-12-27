import type { CardDetails, CatalogCard } from '@/lib/singles';

/** A card that was held in front of the camera and waits to be added. */
export interface Scan {
    id: number;
    key: string;
    /** A small copy of the photo, as a data URL. */
    photo: string;
    /** Null as long as nobody knows which card it is. */
    card: CatalogCard | null;
    others: CatalogCard[];
    /** What to look at. */
    note: string;
    /** Why the card couldn't be added. */
    problem: string;
    /** Empty when the card is graded. */
    condition: string;
    finish: string;
    grader: string;
    grade: string;
    cert_number: string;
    quantity: number;
    /** Null keeps the price that the store has, or follows the market. */
    price: number | null;
    suggestions: CardDetails['suggestions'];
    have: CardDetails['have'];
}

export interface Picture {
    photo: Blob;
    small: string;
}

/** What staff say about everything they are about to scan. */
export interface Habits {
    game: string;
    condition: string;
    foil: boolean;
    language: string;
}

/** An answer that asking again won't change. */
export class Refused extends Error {}

/** Talks to Slate next to the page's own visits. It throws a Refused, or another error when it's worth trying again. */
export async function call<T>(store: number, method: string, path: string, body?: object | FormData): Promise<T> {
    const token = /(?:^|; )XSRF-TOKEN=([^;]*)/.exec(document.cookie)?.[1] ?? '';
    const form = body instanceof FormData;
    const answer = await fetch(path, {
        method,
        headers: {
            Accept: 'application/json',
            'X-XSRF-TOKEN': decodeURIComponent(token),
            'X-Store': String(store),
            ...(body && !form && { 'Content-Type': 'application/json' }),
        },
        body: form ? body : body && JSON.stringify(body),
        signal: AbortSignal.timeout(90_000),
    });

    if (answer.status === 401 || answer.status === 419) {
        throw new Refused(
            'You were signed out. Open this page again in another tab, sign in, and then try again here.',
        );
    }
    if (answer.status === 422) {
        const { errors } = (await answer.json()) as { errors: Record<string, string | string[]> };

        throw new Refused(Object.values(errors).flat().join(' '));
    }
    if (answer.status >= 500) {
        throw new Error(`Slate answered with ${answer.status}`);
    }
    if (!answer.ok) {
        throw new Refused(`Slate refused this (${answer.status}). Reload the page and try again.`);
    }

    return (answer.status === 204 ? undefined : await answer.json()) as T;
}

const widest = 1600;
const smallWidth = 180;

/** Makes a photo small enough to send, and an even smaller copy to show. */
export async function pictureOf(
    source: CanvasImageSource,
    from: { x: number; y: number; width: number; height: number },
): Promise<Picture> {
    const draw = (scale: number) => {
        const canvas = document.createElement('canvas');
        canvas.width = Math.round(from.width * scale);
        canvas.height = Math.round(from.height * scale);
        canvas
            .getContext('2d')!
            .drawImage(source, from.x, from.y, from.width, from.height, 0, 0, canvas.width, canvas.height);

        return canvas;
    };
    const large = draw(Math.min(1, widest / Math.max(from.width, from.height)));
    const photo = await new Promise<Blob | null>((resolve) => large.toBlob(resolve, 'image/jpeg', 0.88));

    if (!photo) {
        throw new Error('This picture could not be read.');
    }

    return { photo, small: draw(Math.min(1, smallWidth / from.width)).toDataURL('image/jpeg', 0.6) };
}

/** Reads a picture from a file, the right way up. */
export async function pictureFrom(file: File): Promise<Picture> {
    const image = await createImageBitmap(file);

    try {
        return await pictureOf(image, { x: 0, y: 0, width: image.width, height: image.height });
    } finally {
        image.close();
    }
}

/** How much two views differ on average, from 0 to 255. They are gray values. */
export function difference(a: ArrayLike<number>, b: ArrayLike<number>): number {
    let sum = 0;
    for (let i = 0; i < a.length; i++) {
        sum += Math.abs((a[i] ?? 0) - (b[i] ?? 0));
    }

    return a.length === 0 ? 0 : sum / a.length;
}

const moving = 6;
const changed = 10;
const looksForStill = 3;

/**
 * Tells when a new card lies still in front of the camera. What it sees first is
 * the empty table.
 */
export class Watcher {
    private last: ArrayLike<number> | null = null;
    private table: ArrayLike<number> | null = null;
    private taken: ArrayLike<number> | null = null;
    private still = 0;

    /** Takes one view after another, and returns true for the one to keep. */
    look(view: ArrayLike<number>): boolean {
        const moved = this.last !== null && difference(view, this.last) > moving;
        this.last = view;
        this.still = moved ? 0 : this.still + 1;

        if (this.still < looksForStill) {
            return false;
        }

        this.table ??= view;
        const fresh = difference(view, this.taken ?? this.table) > changed;
        if (fresh) {
            this.taken = view;
        }

        return fresh && difference(view, this.table) > changed;
    }

    /** Someone took a photo themselves. */
    keep(view: ArrayLike<number>) {
        this.taken = view;
    }
}
