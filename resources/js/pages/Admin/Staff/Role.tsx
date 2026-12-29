import { useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useId } from 'react';

import { Notice, PageHeader } from '@/components/admin';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { type Permission, useCan } from '@/lib/access';
import type { PermissionGroup, PermissionInfo } from '@/lib/staff';

interface Props {
    /** Null for a new one. */
    role: { id: number; name: string } | null;
    permissions: Permission[];
    groups: PermissionGroup[];
}

const root = '/admin/staff/roles';

export default function Role({ role, permissions, groups }: Props) {
    const { desks = [], errors } = usePage().props;
    const can = useCan();
    const form = useForm({ name: role?.name ?? '', permissions });
    const all = groups.flatMap((group) => group.permissions);
    const shown = ({ desk }: PermissionInfo) => !desk || desks.includes(desk);

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(role ? 'put' : 'post', role ? `${root}/${role.id}` : root);
    };

    // Ticking one ticks what it needs, and unticking one unticks what needs it.
    const toggle = ({ id, needs }: PermissionInfo, on: boolean) => {
        const others = form.data.permissions.filter((permission) => permission !== id);

        form.setData(
            'permissions',
            on
                ? [...new Set([...others, id, ...(needs ?? [])])]
                : others.filter((other) => !all.find((info) => info.id === other)?.needs?.includes(id)),
        );
    };

    return (
        <form onSubmit={submit} className="space-y-6">
            <PageHeader saves title={role ? role.name : 'New role'} back={{ href: root, label: 'Roles' }}>
                <Button disabled={form.processing}>Save</Button>
            </PageHeader>
            {(errors?.role ?? form.errors.permissions) && (
                <Notice tone="danger">{errors?.role ?? form.errors.permissions}</Notice>
            )}
            <Card>
                <CardContent>
                    <TextField
                        label="Name"
                        placeholder="Bookkeeper"
                        required
                        maxLength={100}
                        value={form.data.name}
                        error={form.errors.name}
                        onChange={(name) => form.setData('name', name)}
                    />
                </CardContent>
            </Card>
            {!all.every(shown) && (
                <p className="text-sm text-muted-foreground">
                    Some modules are switched off, so what people can do with them isn&apos;t listed here.
                </p>
            )}
            <div className="grid items-start gap-6 lg:grid-cols-2">
                {groups
                    .map((group) => ({ ...group, permissions: group.permissions.filter(shown) }))
                    .filter((group) => group.permissions.length > 0)
                    .map((group) => (
                        <Card key={group.name}>
                            <CardHeader>
                                <CardTitle>
                                    <h2>{group.name}</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="grid gap-4">
                                {group.permissions.map((info) => (
                                    <Tick
                                        key={info.id}
                                        info={info}
                                        checked={form.data.permissions.includes(info.id)}
                                        mine={can(info.id)}
                                        onChange={(on) => toggle(info, on)}
                                    />
                                ))}
                            </CardContent>
                        </Card>
                    ))}
            </div>
        </form>
    );
}

interface TickProps {
    info: PermissionInfo;
    checked: boolean;
    /** Whether the person who makes the role can do this too. */
    mine: boolean;
    onChange: (on: boolean) => void;
}

function Tick({ info, checked, mine, onChange }: TickProps) {
    const id = useId();
    const help = mine ? info.help : "You can't do this yourself, so you can't hand it out.";

    return (
        <div className="flex items-start gap-2">
            <Checkbox
                id={id}
                checked={checked}
                disabled={!mine}
                aria-describedby={help ? `${id}-help` : undefined}
                onCheckedChange={(value) => onChange(value === true)}
            />
            <div className="grid gap-1">
                <Label htmlFor={id} className="leading-snug">
                    {info.name}
                </Label>
                {help && (
                    <p id={`${id}-help`} className="text-xs text-muted-foreground">
                        {help}
                    </p>
                )}
            </div>
        </div>
    );
}
