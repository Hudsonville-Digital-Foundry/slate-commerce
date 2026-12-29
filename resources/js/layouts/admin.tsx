import { Link, router, usePage } from '@inertiajs/react';
import { CircleCheck, ExternalLink, GraduationCap, LogOut, Menu, Sparkles, X } from 'lucide-react';
import { type ReactNode, useEffect, useState } from 'react';

import { Notice } from '@/components/admin';
import { Select } from '@/components/field';
import { InstallButton, Offline } from '@/components/phone-app';
import { Mark } from '@/components/mark';
import { PracticeBar, PracticeGuide, useOneStoreAtATime } from '@/components/practice-guide';
import { Button } from '@/components/ui/button';
import { Dialog, DialogClose, DialogContent, DialogTitle, DialogTrigger } from '@/components/ui/dialog';
import { Welcome } from '@/components/welcome';
import { whatsNewPath } from '@/components/whats-new';
import { isReadOnly, type Permission, ReadOnly, useCan } from '@/lib/access';
import { forget } from '@/lib/check-in';
import { barAreas, entryOf, groups, locate } from '@/lib/menu';
import { nextLesson } from '@/lib/practice/guide';
import { fromPractice, isPractice, lessonsPath } from '@/lib/practice/paths';
import type { RealPage } from '@/lib/practice/sandbox';
import { cn } from '@/lib/utils';

// These parts of the admin are about one store at a time.
const perStore: Permission[] = [
    'discounts.view',
    'marketing.view',
    'website.manage',
    'settings.manage',
    'site.publish',
    'wholesale.view',
    'rewards.manage',
];

const pathOf = (url: string) => (fromPractice(url).split('?')[0] ?? '').replace(/(.)\/$/, '$1');

export function AdminLayout({ children }: { children: ReactNode }) {
    const page = usePage();
    const { props, url, flash, component } = page;
    const can = useCan();
    const path = pathOf(url);
    const practicing = isPractice(url) && component !== 'Admin/Practice';
    const readOnly = isReadOnly(path, can);
    const [dismissed, setDismissed] = useState<unknown>(null);

    useOneStoreAtATime();

    // Another tab may have changed the store since, and this page's forms are
    // still about the one that it shows.
    const managed = props.store.id;
    useEffect(
        () =>
            router.on('before', ({ detail: { visit } }) => {
                if (visit.method === 'get') {
                    return;
                }
                if (readOnly && visit.url.pathname !== '/admin/logout') {
                    return false;
                }
                visit.headers['X-Store'] = String(managed);
            }),
        [managed, readOnly],
    );

    return (
        <div className="min-h-screen md:grid md:grid-cols-[240px_1fr]">
            <a
                href="#content"
                className="sr-only z-50 rounded-md bg-primary px-3 py-2 text-sm text-primary-foreground focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
            >
                Skip to the page
            </a>
            <aside className="sticky top-0 z-20 hidden h-screen flex-col border-r bg-background md:flex">
                <div className="flex items-center gap-2.5 px-4 py-4">
                    <Mark />
                    <p className="min-w-0 flex-1 truncate font-semibold tracking-tight">{props.store.name}</p>
                </div>
                <div id="admin-menu" className="flex flex-1 flex-col overflow-y-auto px-3 pb-3">
                    <MenuContent />
                </div>
            </aside>
            <PhoneHeader />
            <main
                id="content"
                className="mx-auto w-full max-w-6xl min-w-0 space-y-6 p-4 pb-[calc(var(--bars)+2rem)] md:p-8 md:pb-16"
            >
                <Offline />
                {practicing && <PracticeBar />}
                {flash.success && dismissed !== flash && (
                    <Flash message={flash.success} secret={flash.secret} dismiss={() => setDismissed(flash)} />
                )}
                {props.paused && path !== '/admin/pause' && (
                    <Notice>
                        This copy of your store is paused. It doesn't sync, send emails or texts, publish posts, or take
                        payments.{' '}
                        {can('system.manage') ? (
                            <Link href="/admin/pause">Switch everything on</Link>
                        ) : (
                            'The owner can switch everything on.'
                        )}
                    </Notice>
                )}
                {readOnly && (
                    <Notice tone="info">You can look around here, but your role can&apos;t change anything.</Notice>
                )}
                <ReadOnly value={readOnly}>
                    <div className={cn('space-y-6', readOnly && 'read-only')}>{children}</div>
                </ReadOnly>
            </main>
            <PhoneBar />
            {practicing ? <PracticeGuide /> : !path.startsWith('/admin/setup') && <Welcome />}
        </div>
    );
}

/** Everything in the menu, for the column on a computer and for the whole screen of a phone. */
function MenuContent() {
    const page = usePage();
    const { props, url, component } = page;
    const can = useCan();
    const path = pathOf(url);
    const here = locate(url)?.area;

    return (
        <>
            {perStore.some((permission) => can(permission)) && <StoreSwitcher />}
            <nav aria-label="Admin" className="flex-1">
                {groups.map(({ name, areas }) => {
                    const entries = areas.flatMap((area) => {
                        const entry = entryOf(area, can, props.desks);

                        return entry ? [{ ...entry, icon: area.icon, active: area === here }] : [];
                    });

                    if (entries.length === 0) {
                        return null;
                    }

                    return (
                        <div key={name} className="mt-4 first:mt-2">
                            <p className="px-2 pb-1 text-xs font-medium text-muted-foreground">{name}</p>
                            <ul className="grid gap-0.5">
                                {entries.map(({ to, label, icon: Icon, active }) => {
                                    return (
                                        <li key={to}>
                                            <Link
                                                href={to}
                                                aria-current={active ? 'page' : undefined}
                                                className={cn(
                                                    'relative flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm max-md:py-3 max-md:text-base text-muted-foreground transition-colors outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring',
                                                    active &&
                                                        'bg-accent font-medium text-foreground before:absolute before:inset-y-1.5 before:-left-3 max-md:before:-left-4 before:w-1 before:rounded-r before:bg-brand-strong hover:bg-accent',
                                                )}
                                            >
                                                <Icon className="size-4 max-md:size-5" aria-hidden />
                                                {label}
                                            </Link>
                                        </li>
                                    );
                                })}
                            </ul>
                        </div>
                    );
                })}
            </nav>
            <a
                href={props.store.url}
                target="_blank"
                rel="noreferrer"
                className="mt-4 flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm max-md:py-3 max-md:text-base text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
                <ExternalLink className="size-4 max-md:size-5" aria-hidden />
                View your store
            </a>
            <Link
                href={lessonsPath}
                aria-current={component === 'Admin/Practice' ? 'page' : undefined}
                className="flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm max-md:py-3 max-md:text-base text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-foreground"
            >
                <GraduationCap className="size-4 max-md:size-5" aria-hidden />
                {tourLabel(page)}
            </Link>
            <InstallButton />
            <Link
                href={whatsNewPath}
                aria-current={path === whatsNewPath ? 'page' : undefined}
                className="flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm max-md:py-3 max-md:text-base text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-foreground"
            >
                <Sparkles className="size-4 max-md:size-5" aria-hidden />
                What&rsquo;s new
            </Link>
            <div className="mt-2 flex items-center gap-1 border-t pt-2">
                <Link
                    href="/admin/account"
                    aria-current={path === '/admin/account' ? 'page' : undefined}
                    title={`Your account, ${props.auth?.email}`}
                    className="flex min-w-0 flex-1 items-center gap-2.5 rounded-md px-2 py-1.5 outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:bg-accent"
                >
                    <Initials name={props.auth?.name ?? ''} />
                    <div className="min-w-0 flex-1 text-sm leading-tight">
                        <p className="truncate font-medium">{props.auth?.name}</p>
                        <p className="text-xs text-muted-foreground">{props.auth?.role}</p>
                    </div>
                </Link>
                <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Sign out"
                    title="Sign out"
                    onClick={() => {
                        forget();
                        router.post('/admin/logout');
                    }}
                >
                    <LogOut />
                </Button>
            </div>
        </>
    );
}

/** The tour stays in the menu, also for someone who dismissed it or finished it. */
function tourLabel(page: RealPage) {
    const { done, current } = page.props.tour ?? { done: [] as string[], current: '' };

    if (!nextLesson(page, { done, current })) {
        return 'Tour and practice';
    }

    return done.length > 0 || current ? 'Go on with the tour' : 'Take the tour';
}

function PhoneHeader() {
    const { props } = usePage();

    return (
        <div className="flex items-center gap-2.5 border-b bg-background px-4 py-2 md:hidden">
            <Mark />
            <p className="min-w-0 flex-1 truncate font-semibold tracking-tight">{props.store.name}</p>
            <Link
                href="/admin/account"
                className="grid size-11 shrink-0 place-items-center rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
                <span className="sr-only">Your account</span>
                <Initials name={props.auth?.name ?? ''} />
            </Link>
        </div>
    );
}

/** The bar within reach of a thumb. Its last button opens the menu over the whole screen. */
function PhoneBar() {
    const { url, props } = usePage();
    const can = useCan();
    const [open, setOpen] = useState(false);
    const here = locate(url)?.area;
    const elsewhere = !here || !barAreas(can, props.desks).includes(here);

    useEffect(() => setOpen(false), [url]);

    // A phone that turns on its side may have room for the menu next to the page...
    useEffect(() => {
        const wide = window.matchMedia('(width >= 48rem)');
        const close = () => setOpen(false);
        wide.addEventListener('change', close);

        return () => wide.removeEventListener('change', close);
    }, []);

    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <div className="fixed inset-x-0 bottom-0 z-30 md:hidden">
                <BarContent>
                    <DialogTrigger id="menu-button" className={barItem(elsewhere)}>
                        <Menu className="size-5" aria-hidden />
                        Menu
                    </DialogTrigger>
                </BarContent>
            </div>
            <DialogContent
                id="admin-menu"
                aria-describedby={undefined}
                sheet={false}
                showCloseButton={false}
                className="inset-0 flex h-dvh max-h-none w-full max-w-none translate-0 flex-col gap-0 overflow-hidden rounded-none border-0 p-0 md:hidden"
            >
                <DialogTitle className="sr-only">Menu</DialogTitle>
                <div
                    className="flex flex-1 flex-col overflow-y-auto overscroll-contain px-4 pt-[calc(env(safe-area-inset-top)+0.75rem)] pb-4"
                    // A link to the page that is open already changes no address...
                    onClick={(event) => (event.target as Element).closest('a') && setOpen(false)}
                >
                    <MenuContent />
                </div>
                <BarContent>
                    <DialogClose className={barItem(false)}>
                        <X className="size-5" aria-hidden />
                        Close
                    </DialogClose>
                </BarContent>
            </DialogContent>
        </Dialog>
    );
}

const barItem = (active: boolean) =>
    cn(
        'relative flex min-w-0 flex-1 flex-col items-center justify-center gap-1 text-xs text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset',
        active &&
            'font-medium text-foreground before:absolute before:top-0 before:h-0.5 before:w-10 before:rounded-b before:bg-brand-strong',
    );

function BarContent({ children }: { children: ReactNode }) {
    const { props, url } = usePage();
    const can = useCan();
    const here = locate(url)?.area;

    return (
        <nav
            aria-label="Shortcuts"
            className="flex h-[calc(3.5rem+env(safe-area-inset-bottom))] shrink-0 touch-manipulation border-t bg-background pb-[env(safe-area-inset-bottom)]"
        >
            {barAreas(can, props.desks).map((area) => {
                const { to, label } = entryOf(area, can, props.desks)!;

                return (
                    <Link
                        key={to}
                        href={to}
                        aria-current={area === here ? 'page' : undefined}
                        className={barItem(area === here)}
                    >
                        <area.icon className="size-5" aria-hidden />
                        <span className="max-w-full truncate px-1">{label}</span>
                    </Link>
                );
            })}
            {children}
        </nav>
    );
}

/** Chooses the store whose settings, discounts and pages the admin shows. */
function StoreSwitcher() {
    const { props, url } = usePage();
    const { store, stores = [] } = props;

    if (stores.length < 2) {
        return null;
    }

    // What a deeper page shows may belong to the store that is left...
    const section = locate(url)?.tab.to ?? '/admin';

    return (
        <Select
            aria-label="Store you're working on"
            className="mt-3 mb-3 w-full shrink-0 md:mt-0.5"
            value={String(store.id)}
            options={stores.map(({ id, name }) => [String(id), name])}
            onChange={(event) => router.get(section, { store: event.target.value })}
        />
    );
}

function Flash({ message, secret, dismiss }: { message: string; secret?: string; dismiss: () => void }) {
    return (
        <div
            role="status"
            className="flex items-start gap-3 rounded-lg border bg-card px-4 py-3 text-sm shadow-sm max-md:sticky max-md:top-[calc(env(safe-area-inset-top)+0.5rem)] max-md:z-20"
        >
            <CircleCheck className="mt-0.5 size-4 shrink-0 text-brand-strong" aria-hidden />
            <div className="min-w-0 flex-1">
                {message}
                {secret && (
                    <code className="mt-2 block rounded bg-muted p-2 font-mono text-sm break-all">{secret}</code>
                )}
            </div>
            {!secret && (
                <button
                    type="button"
                    aria-label="Dismiss"
                    className="rounded text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                    onClick={dismiss}
                >
                    <X className="size-4" aria-hidden />
                </button>
            )}
        </div>
    );
}

function Initials({ name }: { name: string }) {
    const words = name.trim().split(/\s+/);

    return (
        <span
            aria-hidden
            className="grid size-8 shrink-0 place-items-center rounded-full bg-accent text-xs font-semibold uppercase"
        >
            {words[0]?.[0]}
            {words.length > 1 && words.at(-1)?.[0]}
        </span>
    );
}
