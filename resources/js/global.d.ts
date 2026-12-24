declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: {
            store: { name: string; currency: string; url: string };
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
