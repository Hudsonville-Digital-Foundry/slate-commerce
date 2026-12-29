import { Link, router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Notice, PageHeader } from '@/components/admin';
import { CheckField, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useCan } from '@/lib/access';
import { formatDate } from '@/lib/money';

interface User {
    id: number;
    name: string;
    email: string;
    /** The ID of their role. */
    has: string;
    /** Whether you may change their account. */
    mine: boolean;
    /** The only stores they work on, or null for all. */
    store_ids: number[] | null;
    invited_at: string | null;
    /** Whether they need a code to sign in. */
    second_step: boolean;
}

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
    /** Whether everyone needs a code to sign in. */
    second_step_required: boolean;
    /** Whether you are an owner, because only they decide about that. */
    owner: boolean;
}

export default function Staff({ users, roles, only_logged, second_step_required, owner }: Props) {
    const { auth, errors, stores = [] } = usePage().props;
    const several = stores.length > 1;
    const can = useCan();

    return (
        <>
            <PageHeader title="Staff">
                <EditDialog title="Add staff" trigger={<Button>Add staff</Button>}>
                    {(close) => <StaffForm roles={roles} emails={!only_logged} close={close} />}
                </EditDialog>
            </PageHeader>
            {errors?.user && <Notice tone="danger">{errors.user}</Notice>}
            {only_logged && (
                <Notice tone="info">
                    Slate can't send emails yet, so you'll have to choose a password for each person you add.{' '}
                    {can('email.manage') ? (
                        <Link href="/admin/email">Set up email</Link>
                    ) : (
                        'Ask an owner to set up email,'
                    )}{' '}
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
                                {several && <TableHead>Stores</TableHead>}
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
                                        {user.second_step && (
                                            <Badge variant="secondary" className="ml-2">
                                                Second step on
                                            </Badge>
                                        )}
                                    </TableCell>
                                    <TableCell>{user.email}</TableCell>
                                    <TableCell>{roles.find(({ id }) => id === user.has)?.name}</TableCell>
                                    {several && (
                                        <TableCell>
                                            {user.store_ids && user.has !== 'owner'
                                                ? stores
                                                      .filter(({ id }) => user.store_ids?.includes(id))
                                                      .map(({ name }) => name)
                                                      .join(', ')
                                                : 'All'}
                                        </TableCell>
                                    )}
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
                                        {user.mine && user.second_step && user.id !== auth?.id && (
                                            <Confirm
                                                label="Turn off second step"
                                                question={`Let ${user.name} sign in with only a password? Do this when they've lost their phone and their backup codes. Make sure it's really them who's asking.`}
                                                method="post"
                                                href={`/admin/staff/${user.id}/second-step-resets`}
                                            />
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
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Second step for everyone</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent>
                    <SecondStepRule users={users} required={second_step_required} owner={owner} />
                </CardContent>
            </Card>
        </>
    );
}

function SecondStepRule({ users, required, owner }: { users: User[]; required: boolean; owner: boolean }) {
    const missing = users.filter(({ second_step }) => !second_step).map(({ name }) => name);
    const names = new Intl.ListFormat('en-US').format(missing);

    return (
        <div className="grid gap-4 text-sm">
            <p className="max-w-prose text-muted-foreground">
                {required
                    ? 'Everyone needs a code from an app or a text to sign in, on top of their password.'
                    : 'Ask everyone for a code from an app or a text when they sign in, so a stolen password isn’t enough to get in. Whoever doesn’t have a second step yet sets it up on the next page they open.'}
            </p>
            <p>
                {missing.length === 0
                    ? 'Everyone has their second step on.'
                    : required
                      ? `Not set up yet: ${names}. Until that's done, someone with a stolen password could set it up instead.`
                      : `Not set up yet: ${names}.`}
            </p>
            {owner ? (
                <EditDialog
                    title={required ? 'Let everyone choose for themselves?' : 'Ask everyone for a second step?'}
                    trigger={
                        <Button variant={required ? 'outline' : 'default'} className="w-fit">
                            {required ? 'Stop asking everyone' : 'Ask everyone'}
                        </Button>
                    }
                >
                    {(close) => <SecondStepRuleForm required={required} close={close} />}
                </EditDialog>
            ) : (
                <p className="text-muted-foreground">Only an owner can change this.</p>
            )}
        </div>
    );
}

function SecondStepRuleForm({ required, close }: { required: boolean; close: () => void }) {
    const form = useForm({ required: !required, current_password: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/staff/second-step', { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <p className="text-sm text-muted-foreground">
                {required
                    ? 'Whoever has a second step keeps it, but they can turn it off.'
                    : 'Colleagues without one have to set it up before they can go on working, so pick a quiet moment.'}
            </p>
            <TextField
                label="Your password"
                type="password"
                autoComplete="current-password"
                required
                value={form.data.current_password}
                error={form.errors.current_password}
                onChange={(password) => form.setData('current_password', password)}
            />
            <Button variant={required ? 'destructive' : 'default'} disabled={form.processing}>
                {required ? 'Stop asking everyone' : 'Ask everyone'}
            </Button>
        </form>
    );
}

interface StaffFormProps {
    user?: User;
    roles: Role[];
    emails: boolean;
    close: () => void;
}

function StaffForm({ user, roles, emails, close }: StaffFormProps) {
    const { stores = [] } = usePage().props;
    const offered = roles.filter(({ id, mine }) => mine || id === user?.has);
    const [typing, setTyping] = useState(!!user || !emails);
    const form = useForm({
        name: user?.name ?? '',
        email: user?.email ?? '',
        role: user?.has ?? (offered.find(({ id }) => id === 'fulfillment') ?? offered[0])?.id ?? '',
        password: '',
        store_ids: user?.store_ids ?? null,
    });
    const chosen = form.data.store_ids;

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
            {(stores.length > 1 || chosen) && form.data.role !== 'owner' && (
                <fieldset className="grid gap-3">
                    <legend className="mb-2 text-sm font-medium">Stores</legend>
                    <CheckField
                        label="All stores"
                        checked={!chosen}
                        onChange={(all) => form.setData('store_ids', all ? null : [])}
                    />
                    {chosen &&
                        stores.map(({ id, name }) => (
                            <CheckField
                                key={id}
                                label={name}
                                checked={chosen.includes(id)}
                                onChange={(on) =>
                                    form.setData(
                                        'store_ids',
                                        on ? [...chosen, id] : chosen.filter((other) => other !== id),
                                    )
                                }
                            />
                        ))}
                    {chosen && (
                        <p className="text-xs text-muted-foreground">
                            They'll only see orders and other work from these stores. Your stores share products, stock,
                            and customers, so they still see those if their role lets them. They can't use sync,
                            modules, staff, API keys, the system monitor, or updates, because those are about every
                            store.
                        </p>
                    )}
                    {form.errors.store_ids && (
                        <p role="alert" className="text-xs text-destructive">
                            {form.errors.store_ids}
                        </p>
                    )}
                </fieldset>
            )}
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
                        className="rounded underline underline-offset-4 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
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
