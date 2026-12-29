/** A ticket that lets someone in. */
export interface Guest {
    code: string;
    name: string;
    /** Tells the tickets of one booking apart, such as 2 of 4. */
    number: number;
    of: number;
    check_in_key: string;
    checked_in_at: string | null;
}

/** Something this phone did that Slate may not know yet. */
export interface Scan {
    key: string;
    code: string;
    at: string;
    /** Takes the check-in with this key back. */
    out: boolean;
}

export interface ScanResult {
    key: string;
    code: string;
    result: 'in' | 'again' | 'refused' | 'out';
    at: string | null;
}

/** What a phone keeps about one date, so that it can go on without internet. */
export interface Kept {
    guests: Guest[];
    /** When Slate made the list. */
    at: string;
    waiting: Scan[];
    /** What turned out differently once Slate heard about it. */
    surprises: string[];
    saved_at: number;
}

const prefix = 'check-in:';
const cacheName = 'check-in-1';
const twoDays = 2 * 24 * 60 * 60 * 1000;

export function recall(id: number): Kept | null {
    try {
        return JSON.parse(localStorage.getItem(prefix + id) ?? 'null') as Kept | null;
    } catch {
        return null;
    }
}

export function remember(id: number, kept: Kept) {
    localStorage.setItem(prefix + id, JSON.stringify(kept));
}

const known = () =>
    Object.keys(localStorage)
        .filter((key) => key.startsWith(prefix))
        .map((key) => Number(key.slice(prefix.length)));

/** Removes lists of guests that nobody needs anymore. One that still has something to send stays. */
export function tidy(older = twoDays) {
    for (const id of known()) {
        const kept = recall(id);

        if (!kept || (kept.waiting.length === 0 && Date.now() - kept.saved_at >= older)) {
            localStorage.removeItem(prefix + id);
        }
    }
}

/** Removes the names of guests from this device when someone signs out. */
export function forget() {
    tidy(0);

    if ('caches' in window) {
        void caches.delete(cacheName);
    }
}

function started(registration: ServiceWorkerRegistration) {
    const worker = registration.active ?? registration.waiting ?? registration.installing;

    return new Promise<ServiceWorker | null>((resolve) => {
        const look = () => {
            if (!worker || worker.state === 'activated' || worker.state === 'redundant') {
                resolve(registration.active);
            }
        };

        worker?.addEventListener('statechange', look);
        look();
    });
}

/** Lets this page open without internet from now on. */
export async function keepPage() {
    if (!('serviceWorker' in navigator)) {
        return false;
    }

    try {
        // The rest of the admin has a worker too, so .ready could be about that one.
        const registration = await navigator.serviceWorker.register('/admin/check-in/worker.js');
        const active = await started(registration);
        const files = performance
            .getEntriesByType('resource')
            .map(({ name }) => name)
            .filter((name) => new URL(name).pathname.startsWith('/build/'));

        active?.postMessage({ files: [...new Set(files)], page: location.href, dates: known() });

        return true;
    } catch {
        return false;
    }
}

/** The list as it is once Slate has heard what this phone did. */
export function withWaiting(guests: Guest[], waiting: Scan[]): Guest[] {
    const list = guests.map((guest) => ({ ...guest }));

    for (const scan of waiting) {
        const guest = list.find(({ code }) => code === scan.code);

        if (guest && scan.out && guest.check_in_key === scan.key) {
            guest.checked_in_at = null;
            guest.check_in_key = '';
        } else if (guest && !scan.out && !guest.checked_in_at) {
            guest.checked_in_at = scan.at;
            guest.check_in_key = scan.key;
        }
    }

    return list;
}

export class SignedOut extends Error {}

export async function send(id: number, store: number, scans: Scan[]) {
    const token = /(?:^|; )XSRF-TOKEN=([^;]*)/.exec(document.cookie)?.[1] ?? '';
    const answer = await fetch(`/admin/check-in/${id}/scans`, {
        method: 'POST',
        headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            'X-XSRF-TOKEN': decodeURIComponent(token),
            'X-Store': String(store),
        },
        body: JSON.stringify({ scans }),
        signal: AbortSignal.timeout(10_000),
    });

    if (answer.status === 401 || answer.status === 419) {
        throw new SignedOut();
    }
    if (!answer.ok) {
        throw new Error(`Slate answered with ${answer.status}`);
    }

    return (await answer.json()) as { results: ScanResult[]; guests: Guest[]; at: string };
}
