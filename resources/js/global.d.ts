import type { Permission } from '@/lib/access';
import type { Look } from '@/lib/branding';
import type { Tour } from '@/lib/practice/guide';
import type { Release } from '@/lib/whats-new';

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: {
            /** The store that staff are working on in the admin, and the shopper's own elsewhere. */
            store: { id: number; name: string; currency: string; url: string };
            /** How the store wants its pages to look. Pages of the staff don't have it. */
            branding?: Look;
            /** Every store of the installation. Only the admin has them. */
            stores?: { id: number; name: string }[];
            /** Whether nothing leaves this copy of the store. Only staff get to know. */
            paused?: boolean;
            /** Who is signed in, the name of their role, and what they may do. */
            auth?: { id: number; name: string; email: string; role: string; can: Permission[] };
            /** The modules with pages in the admin that are switched on. */
            desks?: string[];
            /** What changed in Slate since whoever is signed in last looked, up to this version. */
            news?: { version: string; releases: Release[] };
            /** How far whoever is signed in is in the tour. */
            tour?: Tour;
        };
        flashDataType: { success?: string; secret?: string; problem?: string; backup_codes?: string[] };
    }
}
