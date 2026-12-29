import { Link, router } from '@inertiajs/react';
import { TriangleAlert } from 'lucide-react';
import { useState } from 'react';

import { PageHeader } from '@/components/admin';
import { type Module, ModuleCard } from '@/components/module-card';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

interface Industry {
    id: string;
    name: string;
    description: string;
}

interface Props {
    modules: Module[];
    industries: Industry[];
    /** The tab that is open. */
    industry: string;
}

export default function Modules({ modules, industries, industry }: Props) {
    const [switching, setSwitching] = useState(false);
    const within = (id: string) => modules.filter((module) => module.industries.includes(id));
    const open = industries.find(({ id }) => id === industry);
    const shown = within(industry);

    const switchAllOn = () =>
        router.post(`/admin/modules/industries/${industry}`, undefined, {
            preserveScroll: true,
            onStart: () => setSwitching(true),
            onFinish: () => setSwitching(false),
        });

    return (
        <>
            <PageHeader
                title="Modules"
                description="Switch on what your shop needs. What's off stays out of your menu, and keeps its data for when you want it back."
            />
            <nav aria-label="Kinds of shops" className="relative flex gap-1 overflow-x-auto border-b">
                {industries.map(({ id, name }) => {
                    const on = within(id).filter((module) => module.enabled).length;
                    const problems = within(id).some((module) => module.issues.length > 0);

                    return (
                        <Link
                            key={id}
                            href={`/admin/modules?industry=${id}`}
                            aria-current={id === industry ? 'page' : undefined}
                            className={cn(
                                'flex shrink-0 items-center gap-2 border-b-2 border-transparent px-3 py-2 text-sm font-medium text-muted-foreground hover:text-foreground',
                                id === industry && 'border-primary text-foreground',
                            )}
                        >
                            {name}
                            {on > 0 && (
                                <Badge variant="secondary">
                                    {on}
                                    <span className="sr-only"> on</span>
                                </Badge>
                            )}
                            {problems && (
                                <TriangleAlert className="size-4 text-destructive" aria-label="Needs a person" />
                            )}
                        </Link>
                    );
                })}
            </nav>
            <div className="flex flex-wrap items-center justify-between gap-3">
                <p className="text-sm text-muted-foreground">{open?.description}</p>
                {industry !== 'core' && shown.filter(isReady).length > 1 && (
                    <Button variant="outline" disabled={switching} onClick={switchAllOn}>
                        Switch all of these on
                    </Button>
                )}
            </div>
            <div className="grid gap-4">
                {shown.map((module) => (
                    <ModuleCard key={module.id} module={module} />
                ))}
            </div>
        </>
    );
}

/** Whether a module only has to be switched on, without filling anything in. */
function isReady({ enabled, settings, values, stored }: Module) {
    return !enabled && (settings ?? []).every(({ key, required }) => !required || values[key] || stored.includes(key));
}
