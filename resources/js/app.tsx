import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';

import { AdminLayout } from '@/layouts/admin';
import { SetupLayout } from '@/layouts/setup';

void createInertiaApp({
    serverHead: true,
    layout: (name) => {
        if (name === 'Admin/Setup') {
            return SetupLayout;
        }

        return name.startsWith('Admin/') ? AdminLayout : undefined;
    },
    progress: {
        color: 'var(--ring)',
    },
});
