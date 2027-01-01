import { useForm } from '@inertiajs/react';
import { ChevronDown } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { CopyAddress } from '@/components/copy-address';
import { type Setting, SettingFields } from '@/components/settings';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { cn } from '@/lib/utils';

export interface Module {
    id: string;
    name: string;
    description: string;
    settings: Setting[] | null;
    /** What another system reads, for staff to copy. */
    addresses: { label: string; url: string }[] | null;
    industries: string[];
    enabled: boolean;
    values: Record<string, string>;
    stored: string[];
    issues: { id: number; message: string }[];
}

export function ModuleCard({ module }: { module: Module }) {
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
                            {module.addresses?.map(({ label, url }) => (
                                <CopyAddress key={url} label={label} address={url} />
                            ))}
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
