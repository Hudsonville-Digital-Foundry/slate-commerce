import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { PageHeader } from '@/components/admin';
import { cn } from '@/lib/utils';

const tabs: [string, string][] = [
    ['/admin/staff', 'People'],
    ['/admin/staff/roles', 'Roles'],
];

export function StaffHeader({ children }: { children?: ReactNode }) {
    const path = usePage().url.split('?')[0];

    return (
        <header className="space-y-4">
            <PageHeader title="Staff">{children}</PageHeader>
            <nav aria-label="Staff" className="flex gap-4 overflow-x-auto border-b text-sm">
                {tabs.map(([to, label]) => (
                    <Link
                        key={to}
                        href={to}
                        aria-current={path === to ? 'page' : undefined}
                        className={cn(
                            '-mb-px shrink-0 border-b-2 border-transparent pb-2 text-muted-foreground hover:text-foreground',
                            path === to && 'border-foreground font-medium text-foreground',
                        )}
                    >
                        {label}
                    </Link>
                ))}
            </nav>
        </header>
    );
}
