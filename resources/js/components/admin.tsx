import { Head, Link, router, usePage } from '@inertiajs/react';
import { Check, ChevronLeft, Clock, Info, type LucideIcon, Search as SearchIcon, TriangleAlert } from 'lucide-react';
import { type FormEvent, type ReactNode, use, useEffect, useRef, useState } from 'react';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { type Permission, ReadOnly, useCan } from '@/lib/access';
import { useTabs } from '@/lib/menu';
import { cn } from '@/lib/utils';
import type { Paginated } from '@/types';

interface PageHeaderProps {
    title: string;
    description?: string;
    /** Where a detail page came from, such as the list of orders. */
    back?: { href: string; label: string };
    /** Says that the page is only about the store that is chosen in the menu, or about the one with this ID. */
    ofStore?: boolean | number;
    /** The buttons save a form that can be long, so on a phone they stay in reach. */
    saves?: boolean;
    children?: ReactNode;
}

export function PageHeader({ title, description, back, ofStore, saves, children }: PageHeaderProps) {
    const { store, stores = [] } = usePage().props;
    const bar = !use(ReadOnly) && saves;
    const about = typeof ofStore === 'number' ? stores.find(({ id }) => id === ofStore) : store;

    return (
        <header className="grid gap-2">
            <Head title={title} />
            {back && (
                <Link
                    href={back.href}
                    className="flex w-fit items-center gap-1 rounded text-sm max-md:-my-2 max-md:min-h-11 text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                >
                    <ChevronLeft className="size-4" aria-hidden />
                    {back.label}
                </Link>
            )}
            <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="min-w-0">
                    <h1 className="text-2xl font-semibold tracking-tight">
                        {title}
                        {ofStore && stores.length > 1 && (
                            <span className="font-normal text-muted-foreground"> for {about?.name}</span>
                        )}
                    </h1>
                    {description && <p className="mt-1 text-sm text-muted-foreground">{description}</p>}
                </div>
                {children && (
                    <div
                        data-save-bar={bar || undefined}
                        className={cn(
                            'flex flex-wrap items-center gap-2',
                            bar &&
                                'max-md:fixed max-md:inset-x-0 max-md:bottom-[calc(3.5rem+env(safe-area-inset-bottom))] max-md:z-20 max-md:h-16 max-md:flex-nowrap max-md:justify-end max-md:border-t max-md:bg-background max-md:px-4',
                        )}
                    >
                        {children}
                    </div>
                )}
            </div>
            {!back && <Tabs />}
        </header>
    );
}

/** The other pages of this part of the admin. lib/menu.ts lists them. */
function Tabs() {
    const area = useTabs();
    const nav = useRef<HTMLElement>(null);
    const current = area?.current;

    // The tab that is open may be past the edge of a phone...
    useEffect(() => {
        const tab = nav.current?.querySelector<HTMLElement>('[aria-current]');

        if (nav.current && tab) {
            nav.current.scrollLeft = tab.offsetLeft - (nav.current.clientWidth - tab.offsetWidth) / 2;
        }
    }, [current]);

    return (
        area && (
            <nav
                ref={nav}
                aria-label={area.name}
                className="relative mt-2 flex gap-4 overflow-x-auto border-b text-sm max-md:-mx-4 max-md:scrollbar-none max-md:px-4"
            >
                {area.tabs.map(({ to, label }) => (
                    <Link
                        key={to}
                        href={to}
                        aria-current={to === area.current ? 'page' : undefined}
                        className={cn(
                            'shrink-0 rounded-t border-b-2 border-transparent pb-2 max-md:py-3 text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset',
                            to === area.current && 'border-foreground font-medium text-foreground',
                        )}
                    >
                        {label}
                    </Link>
                ))}
            </nav>
        )
    );
}

const labels: Record<string, string> = {
    pending: 'Payment pending',
    authorized: 'Payment authorized',
    partially_paid: 'Partly paid',
    partially_refunded: 'Partly refunded',
    voided: 'Not charged',
    expired: 'Not paid in time',
    partial: 'Partly sent',
    unfulfilled: 'Not sent',
    fulfilled: 'Sent',
    queued: 'To be sent',
    planned: 'To be sent',
    estimated: 'Waiting for approval',
    working: 'Being repaired',
    ready: 'Ready to pick up',
    selling: 'For sale',
    ended: 'Past its end date',
    not_public: 'Not published',
};

export type Tone = 'good' | 'waiting' | 'bad' | 'quiet';

// Like Shopify, a state that needs someone's work stands out and a finished one is quiet.
const tones: Record<string, Tone> = {
    active: 'good',
    live: 'good',
    published: 'good',
    approved: 'good',
    on: 'good',
    paid: 'good',
    pending: 'waiting',
    waiting: 'waiting',
    partial: 'waiting',
    unfulfilled: 'waiting',
    authorized: 'waiting',
    partially_paid: 'waiting',
    partially_refunded: 'waiting',
    failed: 'bad',
    overdue: 'bad',
    sent: 'good',
    posted: 'good',
    scheduled: 'waiting',
    sending: 'waiting',
    queued: 'waiting',
    planned: 'waiting',
    received: 'waiting',
    ordered: 'waiting',
    working: 'waiting',
    waiting_for_parts: 'waiting',
    ready: 'good',
    selling: 'good',
    ended: 'waiting',
    needs_you: 'bad',
    needs_a_look: 'waiting',
    joining_the_queue: 'waiting',
    in_the_queue: 'waiting',
    printing: 'waiting',
    printed: 'good',
    not_done_yet: 'waiting',
    ready_to_pack: 'good',
};

// Each tone has its own shape and its own lightness, because many people can't tell green from red or amber.
const looks: Record<Tone, { className: string; Icon?: LucideIcon }> = {
    good: { className: 'bg-success-soft text-success', Icon: Check },
    waiting: { className: 'bg-warning-soft text-warning', Icon: Clock },
    bad: { className: 'bg-destructive text-background', Icon: TriangleAlert },
    quiet: { className: 'bg-secondary text-muted-foreground' },
};

export const toneOf = (status: string): Tone => tones[status] ?? 'quiet';

export function ToneIcon({ tone, className }: { tone: Tone; className?: string }) {
    const { Icon } = looks[tone];

    return Icon && <Icon className={className} aria-hidden />;
}

/** A label whose tone people can see without telling its color. */
export function ToneBadge({ tone, children }: { tone: Tone; children: ReactNode }) {
    return (
        <Badge variant="secondary" className={looks[tone].className}>
            <ToneIcon tone={tone} />
            {children}
        </Badge>
    );
}

export function Status({ value }: { value: string }) {
    const text = labels[value] ?? value.charAt(0).toUpperCase() + value.slice(1).replaceAll('_', ' ');

    return <ToneBadge tone={toneOf(value)}>{text}</ToneBadge>;
}

interface NoticeProps {
    tone?: 'info' | 'warning' | 'danger';
    children: ReactNode;
}

/** A line above a page's content about something that needs a person. */
export function Notice({ tone = 'warning', children }: NoticeProps) {
    const Icon = tone === 'info' ? Info : TriangleAlert;

    return (
        <p
            className={cn(
                'flex items-start gap-3 rounded-lg border px-4 py-3 text-sm [&_a]:font-medium [&_a]:underline [&_a]:underline-offset-4',
                tone === 'info' && 'bg-card',
                tone === 'warning' && 'border-warning/25 bg-warning-soft',
                tone === 'danger' && 'border-destructive/25 bg-danger-soft',
            )}
        >
            <Icon
                aria-hidden
                className={cn(
                    'mt-0.5 size-4 shrink-0',
                    tone === 'info' && 'text-muted-foreground',
                    tone === 'warning' && 'text-warning',
                    tone === 'danger' && 'text-destructive',
                )}
            />
            <span className="min-w-0">{children}</span>
        </p>
    );
}

export function Pager({ page }: { page: Paginated<unknown> }) {
    if (page.last_page <= 1) {
        return null;
    }

    return (
        <nav aria-label="Pages" className="flex items-center justify-between text-sm text-muted-foreground">
            <span>
                Page {page.current_page} of {page.last_page}, {page.total} in all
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
    filters: { search: string };
    children?: ReactNode;
}

export function Search({ path, placeholder, filters, children }: SearchProps) {
    const submit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const data = Object.fromEntries([...new FormData(event.currentTarget)].filter(([, value]) => value !== ''));
        router.get(path, data as Record<string, string>, { preserveState: true });
    };

    return (
        <form
            role="search"
            onSubmit={submit}
            className="flex flex-wrap gap-2 max-sm:[&>select]:order-1 max-sm:[&>select]:w-[calc(50%-0.25rem)]"
        >
            <div className="relative min-w-0 max-sm:grow max-sm:basis-[calc(100%-7rem)] sm:w-72">
                <SearchIcon
                    aria-hidden
                    className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
                />
                <Input
                    name="search"
                    type="search"
                    aria-label={placeholder}
                    placeholder={placeholder}
                    defaultValue={filters.search}
                    className="bg-background pl-8"
                />
            </div>
            {children}
            <Button variant="outline">Search</Button>
        </form>
    );
}

interface EmptyProps {
    icon?: LucideIcon;
    title?: string;
    /** A button or link that fixes the emptiness. */
    action?: ReactNode;
    children?: ReactNode;
}

export function Empty({ icon: Icon, title, action, children }: EmptyProps) {
    return (
        <div className="grid justify-items-center gap-2 rounded-lg border border-dashed px-6 py-10 text-center">
            {Icon && (
                <span className="mb-1 grid size-10 place-items-center rounded-full bg-accent">
                    <Icon className="size-5 text-brand-strong" aria-hidden />
                </span>
            )}
            {title && <p className="font-medium">{title}</p>}
            {children && <p className="max-w-md text-sm text-muted-foreground">{children}</p>}
            {action && <div className="mt-2 flex flex-wrap justify-center gap-2">{action}</div>}
        </div>
    );
}

/** A part of a page that people without a permission can look at but not change. */
export function ChangedWith({ permission, children }: { permission: Permission; children: ReactNode }) {
    const allowed = useCan()(permission);
    const readOnly = use(ReadOnly) || !allowed;

    return (
        <ReadOnly value={readOnly}>
            <div className={cn('contents', readOnly && 'read-only')}>{children}</div>
        </ReadOnly>
    );
}

interface EditDialogProps {
    title: string;
    trigger: ReactNode;
    children: (close: () => void) => ReactNode;
}

export function EditDialog({ title, trigger, children }: EditDialogProps) {
    const [open, setOpen] = useState(false);

    if (use(ReadOnly)) {
        return null;
    }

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
    const [refused, setRefused] = useState('');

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
                <div className="flex flex-wrap justify-end gap-2">
                    {refused && (
                        <p role="alert" className="w-full text-sm text-destructive">
                            {refused}
                        </p>
                    )}
                    <Button type="button" variant="outline" onClick={close}>
                        Keep it
                    </Button>
                    <Button
                        type="button"
                        variant="destructive"
                        onClick={() =>
                            router.visit(href, {
                                method,
                                preserveScroll: true,
                                onSuccess: close,
                                onError: (errors) => setRefused(Object.values(errors).join(' ')),
                            })
                        }
                    >
                        {label}
                    </Button>
                </div>
            )}
        </EditDialog>
    );
}
