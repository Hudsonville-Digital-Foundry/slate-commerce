declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: {
            /** The store that staff are working on in the admin, and the shopper's own elsewhere. */
            store: { id: number; name: string; currency: string; url: string };
            /** Every store of the installation. Only the admin has them. */
            stores?: { id: number; name: string }[];
            /** Whether nothing leaves this copy of the store. Only staff get to know. */
            paused?: boolean;
            auth?: { id: number; name: string; email: string; role: 'owner' | 'manager' | 'fulfillment' };
            /** The modules with pages in the admin that are switched on. */
            desks?: string[];
        };
        flashDataType: { success?: string; secret?: string; problem?: string };
    }
}

export {};
