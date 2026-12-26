import { Link, router, useForm } from '@inertiajs/react';
import { ChevronDown } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { PageHeader } from '@/components/admin';
import { type Setting, SettingFields } from '@/components/settings';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { cn } from '@/lib/utils';

interface Industry {
    id: string;
    name: string;
    description: string;
}

interface Module {
    id: string;
    name: string;
    description: string;
    settings: Setting[] | null;
    industries: string[];
    enabled: boolean;
    values: Record<string, string>;
    stored: string[];
    issues: { id: number; message: string }[];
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
                                <span className="size-2 rounded-full bg-destructive">
                                    <span className="sr-only">Needs a person</span>
                                </span>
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

function ModuleCard({ module }: { module: Module }) {
    const [open, setOpen] = useState(false);
    const form = useForm({ enabled: module.enabled, values: module.values });
    const errors = form.errors as Record<string, string | undefined>;
    const settings = module.settings ?? [];
    const formID = `settings-${module.id}`;

    const save = (enabled: boolean) => {
        form.transform((data) => ({ ...data, enabled }));
        // Whatever is wrong may be about a setting that is folded away...
        form.put(`/admin/modules/${module.id}`, { preserveScroll: true, onError: () => setOpen(true) });
    };
    const submit = (event: FormEvent) => {
        event.preventDefault();
        save(true);
    };

    const flip = (
        <Button
            type="button"
            variant={module.enabled ? 'outline' : 'default'}
            disabled={form.processing}
            aria-label={`Switch ${module.enabled ? 'off' : 'on'} ${module.name}`}
            onClick={() => save(!module.enabled)}
        >
            {module.enabled ? 'Switch off' : 'Switch on'}
        </Button>
    );

    return (
        <Card className="gap-4">
            <CardHeader>
                <CardTitle className="flex items-center gap-2">
                    <h2>{module.name}</h2>
                    {module.enabled && <Badge variant="secondary">On</Badge>}
                </CardTitle>
                <p className="max-w-prose text-sm text-muted-foreground">{module.description}</p>
                <CardAction>
                    {settings.length === 0 ? (
                        flip
                    ) : (
                        <Button
                            type="button"
                            variant="outline"
                            aria-expanded={open}
                            aria-controls={open ? formID : undefined}
                            aria-label={`${module.enabled ? 'Settings of' : 'Set up'} ${module.name}`}
                            onClick={() => setOpen(!open)}
                        >
                            {module.enabled ? 'Settings' : 'Set up'}
                            <ChevronDown className={cn('transition-transform', open && 'rotate-180')} aria-hidden />
                        </Button>
                    )}
                </CardAction>
            </CardHeader>
            {(open || errors.enabled || module.issues.length > 0) && (
                <CardContent className="grid gap-6">
                    {settings.length > 0 && open && (
                        <form id={formID} onSubmit={submit} className="grid gap-4 border-t pt-4">
                            <SettingFields
                                settings={settings}
                                values={form.data.values}
                                stored={module.stored}
                                errors={errors}
                                onChange={(values) => form.setData('values', values)}
                            />
                            <div className="flex gap-2">
                                <Button disabled={form.processing}>{module.enabled ? 'Save' : 'Switch on'}</Button>
                                {module.enabled && flip}
                            </div>
                        </form>
                    )}
                    {errors.enabled && (
                        <p role="alert" className="text-sm text-destructive">
                            {errors.enabled}
                        </p>
                    )}
                    {module.issues.length > 0 && (
                        <div className="border-t pt-4 text-sm">
                            <h3 className="font-medium">Needs a person</h3>
                            <ul className="mt-2 list-disc space-y-1 pl-5">
                                {module.issues.map((issue) => (
                                    <li key={issue.id}>{issue.message}</li>
                                ))}
                            </ul>
                        </div>
                    )}
                </CardContent>
            )}
        </Card>
    );
}
