import { Link, usePage } from '@inertiajs/react';

import { Confirm } from '@/components/admin';
import { StaffHeader } from '@/components/staff';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import type { PermissionGroup, Role } from '@/lib/staff';

const root = '/admin/staff/roles';

export default function Roles({ roles, groups }: { roles: Role[]; groups: PermissionGroup[] }) {
    return (
        <>
            <StaffHeader>
                <Button asChild>
                    <Link href={`${root}/create`}>Make a role</Link>
                </Button>
            </StaffHeader>
            <p className="text-sm text-muted-foreground">
                A role says what someone can see and do. Slate comes with three. If none of them fits, make your own, or
                start from a copy.
            </p>
            <div className="grid gap-4 lg:grid-cols-2">
                {roles.map((role) => (
                    <RoleCard key={role.id} role={role} groups={groups} />
                ))}
            </div>
        </>
    );
}

function RoleCard({ role, groups }: { role: Role; groups: PermissionGroup[] }) {
    const { auth, desks = [] } = usePage().props;
    const can = useCan();
    const mine = role.permissions.every((permission) => can(permission)) && role.name !== auth?.role;

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{role.name}</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    {[
                        role.help,
                        role.people.length === 0
                            ? 'Nobody has this role yet.'
                            : `${new Intl.ListFormat('en').format(role.people)} ${role.people.length === 1 ? 'has' : 'have'} it.`,
                    ].join(' ')}
                </p>
            </CardHeader>
            <CardContent className="mt-auto grid gap-4 text-sm">
                <details>
                    <summary className="w-fit cursor-pointer rounded outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50">
                        What they can do
                    </summary>
                    <dl className="mt-3 grid gap-3">
                        {groups.map((group) => {
                            const allowed = group.permissions.filter(
                                ({ id, desk }) => role.permissions.includes(id) && (!desk || desks.includes(desk)),
                            );

                            return (
                                allowed.length > 0 && (
                                    <div key={group.name}>
                                        <dt className="font-medium">{group.name}</dt>
                                        {allowed.map(({ id, name }) => (
                                            <dd key={id} className="text-muted-foreground">
                                                {name}
                                            </dd>
                                        ))}
                                    </div>
                                )
                            );
                        })}
                    </dl>
                </details>
                <div className="flex flex-wrap items-center gap-2">
                    {!role.built_in && mine && (
                        <Button asChild variant="outline" size="sm">
                            <Link href={`${root}/${role.id}`} aria-label={`Edit ${role.name}`}>
                                Edit
                            </Link>
                        </Button>
                    )}
                    <Button asChild variant="outline" size="sm">
                        <Link href={`${root}/create?from=${role.id}`} aria-label={`Copy ${role.name}`}>
                            Copy
                        </Link>
                    </Button>
                    {!role.built_in && mine && role.people.length === 0 && (
                        <Confirm
                            label="Delete"
                            question={`Delete the role ${role.name}?`}
                            href={`${root}/${role.id}`}
                        />
                    )}
                </div>
            </CardContent>
        </Card>
    );
}
