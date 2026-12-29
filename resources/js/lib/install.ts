import { useSyncExternalStore } from 'react';

interface InstallPrompt extends Event {
    prompt: () => Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

let waiting: InstallPrompt | null = null;
const listeners = new Set<() => void>();

function change(next: InstallPrompt | null) {
    waiting = next;
    listeners.forEach((listener) => listener());
}

// The browser offers this once, soon after the page loads, so it can't wait for a component.
if (typeof window !== 'undefined') {
    window.addEventListener('beforeinstallprompt', (event) => {
        event.preventDefault();
        change(event as InstallPrompt);
    });
    window.addEventListener('appinstalled', () => change(null));
}

const isInstalled = () =>
    window.matchMedia('(display-mode: standalone)').matches ||
    (navigator as { standalone?: boolean }).standalone === true;

/** iPads say that they are Macs, but no Mac has a touchscreen. */
const isApple = () =>
    /iPhone|iPad|iPod/.test(navigator.userAgent) || (/Mac/.test(navigator.userAgent) && navigator.maxTouchPoints > 1);

export type Way = 'ask' | 'by-hand' | null;

function way(): Way {
    if (isInstalled()) {
        return null;
    }

    return waiting ? 'ask' : isApple() ? 'by-hand' : null;
}

/** How this device can install the admin: by asking, or by hand on an iPhone. It's null when it can't, or has. */
export function useInstall(): Way {
    return useSyncExternalStore(
        (listener) => {
            listeners.add(listener);

            return () => listeners.delete(listener);
        },
        way,
        () => null,
    );
}

export async function install() {
    const prompt = waiting;
    // A browser lets us ask once with each offer...
    change(null);
    await prompt?.prompt();
}

/** Shows a page of our own when the admin opens without internet. */
export function keepWatch() {
    if ('serviceWorker' in navigator) {
        navigator.serviceWorker.register('/admin/worker.js', { scope: '/admin' }).catch(() => undefined);
    }
}
