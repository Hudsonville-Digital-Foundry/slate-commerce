import type { Permission } from '@/lib/access';

export interface PermissionInfo {
    id: Permission;
    name: string;
    help: string;
    /** What this one is no use without. */
    needs: Permission[] | null;
    /** The module that has to be on for it to matter, or empty. */
    desk: string;
}

export interface PermissionGroup {
    name: string;
    permissions: PermissionInfo[];
}

export interface Role {
    /** The name of a built-in role, or the number of one that someone made. */
    id: string;
    name: string;
    help: string;
    built_in: boolean;
    permissions: Permission[];
    people: string[];
}
