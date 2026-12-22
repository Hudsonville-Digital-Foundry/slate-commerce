import { useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, PageHeader } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

interface User {
    id: number;
    name: string;
    email: string;
    role: string;
}

const roles: [string, string][] = [
    ['owner', 'Owner'],
    ['manager', 'Manager'],
    ['fulfillment', 'Fulfillment'],
];

export default function Staff({ users }: { users: User[] }) {
    const { auth } = usePage().props;

    return (
        <>
            <PageHeader title="Staff">
                <EditDialog title="Add staff" trigger={<Button>Add staff</Button>}>
                    {(close) => <StaffForm close={close} />}
                </EditDialog>
            </PageHeader>
            <p className="text-sm text-muted-foreground">
                Owners can do everything. Managers run the store but can't change staff, modules, API keys or the site.
                Fulfillment staff send orders and count stock.
            </p>
            <Card>
                <CardContent>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Name</TableHead>
                                <TableHead>Email</TableHead>
                                <TableHead>Role</TableHead>
                                <TableHead>
                                    <span className="sr-only">Actions</span>
                                </TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {users.map((user) => (
                                <TableRow key={user.id}>
                                    <TableCell className="font-medium">{user.name}</TableCell>
                                    <TableCell>{user.email}</TableCell>
                                    <TableCell>{roles.find(([role]) => role === user.role)?.[1]}</TableCell>
                                    <TableCell className="text-right">
                                        <EditDialog
                                            title={user.name}
                                            trigger={
                                                <Button variant="ghost" size="sm">
                                                    Edit
                                                </Button>
                                            }
                                        >
                                            {(close) => <StaffForm user={user} close={close} />}
                                        </EditDialog>
                                        {user.id !== auth?.id && (
                                            <Confirm
                                                label="Remove"
                                                question={`Remove ${user.name}?`}
                                                href={`/admin/staff/${user.id}`}
                                            />
                                        )}
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
        </>
    );
}

function StaffForm({ user, close }: { user?: User; close: () => void }) {
    const form = useForm({
        name: user?.name ?? '',
        email: user?.email ?? '',
        role: user?.role ?? 'fulfillment',
        password: '',
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(user ? 'put' : 'post', `/admin/staff${user ? `/${user.id}` : ''}`, { onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Email"
                type="email"
                autoComplete="off"
                required
                value={form.data.email}
                error={form.errors.email}
                onChange={(email) => form.setData('email', email)}
            />
            <SelectField
                label="Role"
                value={form.data.role}
                error={form.errors.role}
                options={roles}
                onChange={(role) => form.setData('role', role)}
            />
            <TextField
                label={user ? 'New password' : 'Password'}
                help={user ? 'Leave it empty to keep the current one.' : 'At least 12 characters.'}
                type="password"
                autoComplete="new-password"
                minLength={12}
                required={!user}
                value={form.data.password}
                error={form.errors.password}
                onChange={(password) => form.setData('password', password)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
