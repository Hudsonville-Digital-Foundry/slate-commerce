import { router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Notice, PageHeader } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate } from '@/lib/money';

interface User {
    id: number;
    name: string;
    email: string;
    role: string;
    invited_at: string | null;
}

const emailGuide = 'https://slate.hudsonvilledigital.com/docs/emails/';

const roles: [string, string][] = [
    ['owner', 'Owner'],
    ['manager', 'Manager'],
    ['fulfillment', 'Fulfillment'],
];

export default function Staff({ users, only_logged }: { users: User[]; only_logged: boolean }) {
    const { auth } = usePage().props;

    return (
        <>
            <PageHeader title="Staff">
                <EditDialog title="Add staff" trigger={<Button>Add staff</Button>}>
                    {(close) => <StaffForm emails={!only_logged} close={close} />}
                </EditDialog>
            </PageHeader>
            <p className="text-sm text-muted-foreground">
                Owners can do everything. Managers run the store but can't change staff, modules, API keys, or the site.
                Fulfillment staff send orders and count stock.
            </p>
            {only_logged && (
                <Notice tone="info">
                    Slate can't send emails yet, so you'll have to choose a password for each person you add.{' '}
                    <a href={emailGuide} target="_blank" rel="noreferrer">
                        Set up email
                    </a>{' '}
                    and Slate can invite them for you.
                </Notice>
            )}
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
                                    <TableCell className="font-medium">
                                        {user.name}
                                        {user.invited_at && (
                                            <Badge variant="secondary" className="ml-2">
                                                Invited {formatDate(user.invited_at)}
                                            </Badge>
                                        )}
                                    </TableCell>
                                    <TableCell>{user.email}</TableCell>
                                    <TableCell>{roles.find(([role]) => role === user.role)?.[1]}</TableCell>
                                    <TableCell className="text-right">
                                        {user.invited_at && !only_logged && (
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                onClick={() => router.post(`/admin/staff/${user.id}/invitations`)}
                                            >
                                                Invite again
                                            </Button>
                                        )}
                                        <EditDialog
                                            title={user.name}
                                            trigger={
                                                <Button variant="ghost" size="sm">
                                                    Edit
                                                </Button>
                                            }
                                        >
                                            {(close) => <StaffForm user={user} emails={!only_logged} close={close} />}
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

function StaffForm({ user, emails, close }: { user?: User; emails: boolean; close: () => void }) {
    const [typing, setTyping] = useState(!!user || !emails);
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
            {typing ? (
                <TextField
                    label={user ? 'New password' : 'Password'}
                    help={user ? 'Leave it empty to keep things as they are.' : 'At least 12 characters.'}
                    type="password"
                    autoComplete="new-password"
                    minLength={12}
                    required={!user}
                    value={form.data.password}
                    error={form.errors.password}
                    onChange={(password) => form.setData('password', password)}
                />
            ) : (
                <p className="text-sm text-muted-foreground">
                    We'll email them a link to choose their own password.{' '}
                    <button
                        type="button"
                        className="rounded underline underline-offset-4 outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50"
                        onClick={() => setTyping(true)}
                    >
                        Choose one for them instead
                    </button>
                </p>
            )}
            <Button disabled={form.processing}>{typing ? 'Save' : 'Send invitation'}</Button>
        </form>
    );
}
