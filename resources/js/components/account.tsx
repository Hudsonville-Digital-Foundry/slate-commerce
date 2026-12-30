import { type FormEvent, type ReactNode, useState } from 'react';

import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { account, explain, type Task, useAccount } from '@/lib/account';

/** Does something at the press of a button, and keeps what went wrong. */
export function useAttempt() {
    const [busy, setBusy] = useState(false);
    const [message, setMessage] = useState<{ text: string; wrong: boolean } | null>(null);

    const attempt = async (work: () => Promise<unknown>, done = '') => {
        setBusy(true);
        setMessage(null);

        try {
            await work();
            setMessage(done ? { text: done, wrong: false } : null);
        } catch (error) {
            setMessage({ text: explain(error), wrong: true });
        }

        setBusy(false);
    };

    const says = message && (
        <p role={message.wrong ? 'alert' : 'status'} className={message.wrong ? 'text-destructive' : 'text-success'}>
            {message.text}
        </p>
    );

    return { busy, attempt, says };
}

export function SignIn() {
    const { canText } = useAccount();
    const [email, setEmail] = useState('');
    const [code, setCode] = useState('');
    const [sent, setSent] = useState('');
    const [texted, setTexted] = useState(false);
    const { busy, attempt, says } = useAttempt();

    const ask = (byText: boolean) =>
        attempt(async () => {
            await account.requestCode(email.trim(), { byText });
            setTexted(byText);
            setSent(
                byText
                    ? "If you've added a phone number to your account, we've texted you a new code. If not, it's in your email. It works for 15 minutes."
                    : `We sent a code to ${email.trim()}. It works for 15 minutes.`,
            );
        });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        void (sent ? attempt(() => account.signIn(code)) : ask(false));
    };

    return (
        <main className="mx-auto grid max-w-sm gap-6 px-4 py-16 text-sm">
            <div className="grid gap-2">
                <h1 className="text-2xl font-semibold tracking-tight">Sign in</h1>
                <p className="text-muted-foreground">
                    {sent ||
                        "Enter your email address and we'll send you a code. There's no password to remember, and it works the same when you're new here."}
                </p>
            </div>
            <form onSubmit={submit} className="grid gap-4">
                {sent ? (
                    <TextField
                        key="code"
                        label="Code"
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        autoFocus
                        required
                        maxLength={20}
                        value={code}
                        onChange={setCode}
                    />
                ) : (
                    <TextField
                        key="email"
                        label="Email"
                        type="email"
                        autoComplete="email"
                        required
                        maxLength={255}
                        value={email}
                        onChange={setEmail}
                    />
                )}
                {says}
                <Button disabled={busy}>{sent ? 'Sign in' : 'Send me a code'}</Button>
                {sent && (
                    <div className="grid justify-items-start gap-2">
                        {canText && !texted && (
                            <LinkButton disabled={busy} onClick={() => ask(true)}>
                                Text me a code instead
                            </LinkButton>
                        )}
                        <LinkButton
                            onClick={() => {
                                setSent('');
                                setCode('');
                            }}
                        >
                            Use another email address, or get a new code
                        </LinkButton>
                    </div>
                )}
            </form>
        </main>
    );
}

interface LinkButtonProps {
    disabled?: boolean;
    label?: string;
    onClick: () => void;
    children: ReactNode;
}

/** A button that looks like a link, for what matters less. */
export function LinkButton({ disabled, label, onClick, children }: LinkButtonProps) {
    return (
        <button
            type="button"
            disabled={disabled}
            aria-label={label}
            onClick={onClick}
            className="rounded text-left underline underline-offset-4 outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
        >
            {children}
        </button>
    );
}

export function Tasks({ tasks }: { tasks: Task[] }) {
    if (tasks.length === 0) {
        return null;
    }

    return (
        <section
            aria-label="Waiting for you"
            className="grid gap-3 rounded-xl border bg-accent p-5 text-accent-foreground"
        >
            {tasks.map(({ text, action, url }) => (
                <div key={url} className="flex flex-wrap items-center justify-between gap-3">
                    <p className="min-w-0 flex-1 basis-60 break-words">{text}</p>
                    <Button asChild size="sm">
                        <a href={url}>{action}</a>
                    </Button>
                </div>
            ))}
        </section>
    );
}

interface RowProps {
    title: string;
    /** The page with everything about it, if there is one. */
    href?: string;
    about?: ReactNode;
    /** What stands on the right, such as the price. */
    value?: ReactNode;
    state?: ReactNode;
    children?: ReactNode;
}

export function Row({ title, href, about, value, state, children }: RowProps) {
    return (
        <li className="grid gap-3 py-4 first:pt-0 last:pb-0">
            <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-1">
                <div className="min-w-0 flex-1 basis-52">
                    {href ? (
                        <a href={href} className="font-medium break-words underline underline-offset-4">
                            {title}
                        </a>
                    ) : (
                        <p className="font-medium break-words">{title}</p>
                    )}
                    {about && <div className="break-words text-muted-foreground">{about}</div>}
                </div>
                <div className="sm:text-right">
                    {value && <p className="font-medium tabular-nums">{value}</p>}
                    {state && <p className="text-muted-foreground">{state}</p>}
                </div>
            </div>
            {children}
        </li>
    );
}

interface HistoryListProps<T> {
    history: { rows: T[]; page: unknown; failed: boolean; more: (() => Promise<void>) | null };
    empty: string;
    children: (row: T) => ReactNode;
}

export function HistoryList<T>({ history: { rows, page, failed, more }, empty, children }: HistoryListProps<T>) {
    const { busy, attempt, says } = useAttempt();

    if (failed) {
        return <p role="alert">We couldn't load this. Reload the page to try again.</p>;
    }

    if (!page) {
        return <p className="text-muted-foreground">Loading…</p>;
    }

    return (
        <div className="grid gap-4">
            {rows.length > 0 ? <ul className="divide-y">{rows.map(children)}</ul> : <p>{empty}</p>}
            {says}
            {more && (
                <Button variant="outline" className="w-fit" disabled={busy} onClick={() => attempt(more)}>
                    Show older ones
                </Button>
            )}
        </div>
    );
}
