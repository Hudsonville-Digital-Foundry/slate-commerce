import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
    return twMerge(clsx(inputs));
}

/** A key that makes a repeated request count once. It also works without HTTPS. */
export function newKey(): string {
    return crypto.getRandomValues(new Uint32Array(4)).join('-');
}
