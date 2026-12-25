import type { Variant } from '@/types';

export interface Revision {
    id: number;
    title: string;
    /** HTML that the server cleaned. */
    body: string;
    created_at: string;
    updated_at: string;
    user?: { name: string } | null;
}

export interface Guide {
    id: number;
    device: string;
    fault: string;
    labor_title: string;
    labor_price: number;
    labor_minutes: number;
    /** For staff only, also when the text is published. */
    note: string;
    updated_at: string;
    article: { current_revision: Revision };
    parts?: { id: number; variant_id: number; quantity: number; variant?: Variant }[];
}

/** What someone learned from an earlier repair. */
export interface Lesson {
    id: number;
    number: string;
    device: string;
    problem: string;
    findings: string;
}

export const titleOf = (guide: Guide) => guide.article.current_revision.title;

export function duration(minutes: number): string {
    const hours = Math.floor(minutes / 60);

    return [hours > 0 && `${hours} h`, minutes % 60 > 0 && `${minutes % 60} min`].filter(Boolean).join(' ');
}
