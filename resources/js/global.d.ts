declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: {
            store: { name: string; currency: string; url: string };
            auth?: { id: number; name: string; email: string; role: 'owner' | 'manager' | 'fulfillment' };
            /** The modules with pages in the admin that are switched on. */
            desks?: string[];
        };
        flashDataType: { success?: string; secret?: string; problem?: string };
    }
}

export {};
