import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';

import { AdminLayout } from '@/layouts/admin';

void createInertiaApp({
    serverHead: true,
    layout: (name) => (name.startsWith('Admin/') ? AdminLayout : undefined),
    progress: {
        color: '#8a9c2c',
    },
});
