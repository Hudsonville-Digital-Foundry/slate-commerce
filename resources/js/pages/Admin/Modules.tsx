import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PageHeader } from '@/components/admin';
import { CheckField, SelectField, TextField } from '@/components/field';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

interface Setting {
    key: string;
    label: string;
    help: string;
    kind: 'text' | 'secret' | 'toggle' | 'select';
    required: boolean;
    options: string[] | null;
}

interface Module {
    id: string;
    name: string;
    description: string;
    settings: Setting[] | null;
    enabled: boolean;
    values: Record<string, string>;
    stored: string[];
    issues: { id: number; message: string }[];
}

export default function Modules({ modules }: { modules: Module[] }) {
    return (
        <>
            <PageHeader title="Modules" />
            {modules.map((module) => (
                <ModuleCard key={module.id} module={module} />
            ))}
        </>
    );
}

function ModuleCard({ module }: { module: Module }) {
    const form = useForm({ enabled: module.enabled, values: module.values });
    const errors = form.errors as Record<string, string | undefined>;

    const save = (enabled: boolean) => {
        form.transform((data) => ({ ...data, enabled }));
        form.put(`/admin/modules/${module.id}`, { preserveScroll: true });
    };
    const submit = (event: FormEvent) => {
        event.preventDefault();
        save(true);
    };
    const set = (key: string) => (value: string) => form.setData('values', { ...form.data.values, [key]: value });

    return (
        <Card>
            <CardHeader>
                <CardTitle className="flex items-center gap-2">
                    <h2>{module.name}</h2>
                    {module.enabled && <Badge variant="secondary">On</Badge>}
                </CardTitle>
                <p className="text-sm text-muted-foreground">{module.description}</p>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid gap-4">
                    {module.settings?.map((setting) => {
                        const value = form.data.values[setting.key] ?? '';
                        const shared = { label: setting.label, help: setting.help, error: errors[setting.key] };

                        if (setting.kind === 'toggle') {
                            return (
                                <CheckField
                                    key={setting.key}
                                    label={setting.label}
                                    help={setting.help}
                                    checked={value === 'true'}
                                    onChange={(checked) => set(setting.key)(String(checked))}
                                />
                            );
                        }

                        if (setting.kind === 'select') {
                            return (
                                <SelectField
                                    key={setting.key}
                                    {...shared}
                                    value={value}
                                    options={(setting.options ?? []).map((o): [string, string] => [
                                        o,
                                        o.charAt(0).toUpperCase() + o.slice(1),
                                    ])}
                                    onChange={set(setting.key)}
                                />
                            );
                        }

                        return (
                            <TextField
                                key={setting.key}
                                {...shared}
                                type={setting.kind === 'secret' ? 'password' : 'text'}
                                autoComplete="off"
                                placeholder={module.stored.includes(setting.key) ? 'Saved. Type to replace it.' : ''}
                                value={value}
                                onChange={set(setting.key)}
                            />
                        );
                    })}
                    {errors.enabled && (
                        <p role="alert" className="text-sm text-destructive">
                            {errors.enabled}
                        </p>
                    )}
                    <div className="flex gap-2">
                        {(!module.enabled || (module.settings?.length ?? 0) > 0) && (
                            <Button disabled={form.processing}>{module.enabled ? 'Save' : 'Switch on'}</Button>
                        )}
                        {module.enabled && (
                            <Button
                                type="button"
                                variant="outline"
                                disabled={form.processing}
                                onClick={() => save(false)}
                            >
                                Switch off
                            </Button>
                        )}
                    </div>
                </form>
                {module.issues.length > 0 && (
                    <div className="mt-6 border-t pt-4 text-sm">
                        <h3 className="font-medium">Needs a person</h3>
                        <ul className="mt-2 list-disc space-y-1 pl-5">
                            {module.issues.map((issue) => (
                                <li key={issue.id}>{issue.message}</li>
                            ))}
                        </ul>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
