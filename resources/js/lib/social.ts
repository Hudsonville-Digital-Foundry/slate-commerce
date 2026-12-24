export interface SocialImage {
    url: string;
    alt: string;
}

export interface Delivery {
    id: number;
    social_account_id: number | null;
    network: string;
    account_name: string;
    text: string;
    status: 'draft' | 'waiting' | 'posted' | 'failed';
    reason: string;
    url: string;
    posted_at: string | null;
}

export interface SocialPost {
    /** Zero for one that isn't saved yet. */
    id: number;
    store_id: number;
    text: string;
    link: string;
    link_title: string;
    images: SocialImage[];
    status: 'draft' | 'scheduled' | 'posted' | 'failed';
    scheduled_at: string | null;
    deliveries: Delivery[];
}

export interface SocialAccount {
    id: number;
    store_id: number;
    network: string;
    name: string;
    problem: string;
}

/** An account to post on, with what its network allows. */
export interface Place extends SocialAccount {
    network_name: string;
    traits: { max_text: number; max_images: number; needs_image: boolean; ignores_links: boolean };
}

/** What the networks are called, by module ID. */
export type NetworkNames = Record<string, string>;

const two = (value: number) => String(value).padStart(2, '0');

/** The day that a moment is on here, such as 2026-12-24. */
export const dayOf = (at: Date) => `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;

/** A moment as a date and time field has it. */
export const toField = (at: string | null) => {
    if (!at) {
        return '';
    }

    const moment = new Date(at);

    return `${dayOf(moment)}T${two(moment.getHours())}:${two(moment.getMinutes())}`;
};

/** The days that a calendar shows for a month such as 2026-12, in weeks that start on Sunday. */
export function weeksOf(month: string): Date[][] {
    const [year = 0, number = 1] = month.split('-').map(Number);
    const first = new Date(year, number - 1, 1);
    const days = new Date(year, number, 0).getDate();
    const count = Math.ceil((first.getDay() + days) / 7);

    return Array.from({ length: count }, (_, week) =>
        Array.from({ length: 7 }, (__, day) => new Date(year, number - 1, 1 - first.getDay() + week * 7 + day)),
    );
}

/** The month before or after another one. */
export function monthFrom(month: string, by: number) {
    const [year = 0, number = 1] = month.split('-').map(Number);
    const at = new Date(year, number - 1 + by, 1);

    return `${at.getFullYear()}-${two(at.getMonth() + 1)}`;
}
