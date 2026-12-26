import { router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Notice } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { StaffHeader } from '@/components/staff';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate } from '@/lib/money';

interface User {
    id: number;
    name: string;
    email: string;
    /** The ID of their role. */
    has: string;
    /** Whether you may change their account. */
    mine: boolean;
    invited_at: string | null;
}

const emailGuide = 'https://slate.hudsonvilledigital.com/docs/emails/';

interface Role {
    id: string;
    name: string;
    /** Whether you may hand it out. */
    mine: boolean;
}

interface Props {
    users: User[];
    roles: Role[];
    only_logged: boolean;
}

export default function Staff({ users, roles, only_logged }: Props) {
    const { auth, errors } = usePage().props;

    return (
        <>
            <StaffHeader>
                <EditDialog title="Add staff" trigger={<Button>Add staff</Button>}>
                    {(close) => <StaffForm roles={roles} emails={!only_logged} close={close} />}
                </EditDialog>
            </StaffHeader>
            {errors?.user && <Notice tone="danger">{errors.user}</Notice>}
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
                                    <TableCell>{roles.find(({ id }) => id === user.has)?.name}</TableCell>
                                    <TableCell className="text-right">
                                        {user.mine && user.invited_at && !only_logged && (
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                onClick={() => router.post(`/admin/staff/${user.id}/invitations`)}
                                            >
                                                Invite again
                                            </Button>
                                        )}
                                        {user.mine && (
                                            <EditDialog
                                                title={user.name}
                                                trigger={
                                                    <Button variant="ghost" size="sm">
                                                        Edit
                                                    </Button>
                                                }
                                            >
                                                {(close) => (
                                                    <StaffForm
                                                        user={user}
                                                        roles={roles}
                                                        emails={!only_logged}
                                                        close={close}
                                                    />
                                                )}
                                            </EditDialog>
                                        )}
                                        {user.mine && user.id !== auth?.id && (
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

interface StaffFormProps {
    user?: User;
    roles: Role[];
    emails: boolean;
    close: () => void;
}

function StaffForm({ user, roles, emails, close }: StaffFormProps) {
    const offered = roles.filter(({ id, mine }) => mine || id === user?.has);
    const [typing, setTyping] = useState(!!user || !emails);
    const form = useForm({
        name: user?.name ?? '',
        email: user?.email ?? '',
        role: user?.has ?? (offered.find(({ id }) => id === 'fulfillment') ?? offered[0])?.id ?? '',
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
                help="What they can see and do. You can make your own under Roles."
                value={form.data.role}
                error={form.errors.role}
                options={offered.map(({ id, name }): [string, string] => [id, name])}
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
