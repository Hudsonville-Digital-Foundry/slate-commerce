import { Head, Link, router } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useState } from 'react';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import type { Paginated } from '@/types';

export function PageHeader({ title, children }: { title: string; children?: ReactNode }) {
    return (
        <header className="flex flex-wrap items-center justify-between gap-3">
            <Head title={title} />
            <h1 className="text-xl font-semibold">{title}</h1>
            {children && <div className="flex flex-wrap gap-2">{children}</div>}
        </header>
    );
}

const labels: Record<string, string> = {
    pending: 'Payment pending',
    partially_refunded: 'Partly refunded',
    partial: 'Partly sent',
    unfulfilled: 'Not sent',
    fulfilled: 'Sent',
};

export function Status({ value }: { value: string }) {
    const quiet = ['draft', 'archived', 'canceled', 'refunded', 'fulfilled'].includes(value);
    const text = labels[value] ?? value.charAt(0).toUpperCase() + value.slice(1).replaceAll('_', ' ');

    return <Badge variant={quiet ? 'secondary' : 'outline'}>{text}</Badge>;
}

export function Pager({ page }: { page: Paginated<unknown> }) {
    if (page.last_page <= 1) {
        return null;
    }

    return (
        <nav aria-label="Pages" className="flex items-center justify-between text-sm text-muted-foreground">
            <span>
                Page {page.current_page} of {page.last_page}
            </span>
            <span className="flex gap-2">
                {page.prev_page_url && (
                    <Button asChild variant="outline" size="sm">
                        <Link href={page.prev_page_url}>Previous</Link>
                    </Button>
                )}
                {page.next_page_url && (
                    <Button asChild variant="outline" size="sm">
                        <Link href={page.next_page_url}>Next</Link>
                    </Button>
                )}
            </span>
        </nav>
    );
}

interface SearchProps {
    path: string;
    placeholder: string;
    filters: Record<string, string>;
    children?: ReactNode;
}

export function Search({ path, placeholder, filters, children }: SearchProps) {
    const submit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const data = Object.fromEntries([...new FormData(event.currentTarget)].filter(([, value]) => value !== ''));
        router.get(path, data as Record<string, string>, { preserveState: true });
    };

    return (
        <form onSubmit={submit} className="flex flex-wrap gap-2">
            <Input
                name="search"
                type="search"
                aria-label={placeholder}
                placeholder={placeholder}
                defaultValue={filters.search}
                className="w-64 bg-background"
            />
            {children}
            <Button variant="outline">Search</Button>
        </form>
    );
}

export function Empty({ children }: { children: ReactNode }) {
    return <p className="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">{children}</p>;
}

interface EditDialogProps {
    title: string;
    trigger: ReactNode;
    children: (close: () => void) => ReactNode;
}

export function EditDialog({ title, trigger, children }: EditDialogProps) {
    const [open, setOpen] = useState(false);

    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{trigger}</DialogTrigger>
            <DialogContent className="max-h-[90vh] overflow-y-auto" aria-describedby={undefined}>
                <DialogHeader>
                    <DialogTitle>{title}</DialogTitle>
                </DialogHeader>
                {children(() => setOpen(false))}
            </DialogContent>
        </Dialog>
    );
}

interface ConfirmProps {
    label: string;
    question: string;
    method?: 'delete' | 'post';
    href: string;
}

/** A button for something that can't be undone. */
export function Confirm({ label, question, method = 'delete', href }: ConfirmProps) {
    return (
        <EditDialog
            title={question}
            trigger={
                <Button type="button" variant="ghost" size="sm" className="text-destructive">
                    {label}
                </Button>
            }
        >
            {(close) => (
                <div className="flex justify-end gap-2">
                    <Button type="button" variant="outline" onClick={close}>
                        Keep it
                    </Button>
                    <Button
                        type="button"
                        variant="destructive"
                        onClick={() => router.visit(href, { method, preserveScroll: true, onFinish: close })}
                    >
                        {label}
                    </Button>
                </div>
            )}
        </EditDialog>
    );
}
