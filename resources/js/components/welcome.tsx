import { router, usePage } from '@inertiajs/react';
import { ArrowRight, GraduationCap } from 'lucide-react';
import { type ReactNode, useState } from 'react';

import { Mark } from '@/components/mark';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { Notes } from '@/components/whats-new';
import { useCan } from '@/lib/access';
import { nextLesson, remember, start } from '@/lib/practice/guide';
import { type Lesson, lessonsFor } from '@/lib/practice/lessons';
import type { Release } from '@/lib/whats-new';

/** Fills the screen when someone is new, or when Slate changed since they last looked. */
export function Welcome() {
    const page = usePage();
    const { news, tour, auth, store, desks = [] } = page.props;
    const can = useCan();
    const [answered, setAnswered] = useState('');

    if (!news || !tour || !auth || tour.later) {
        return null;
    }

    const { version, releases } = news;
    const lessons = lessonsFor({ can, desks });
    const next = nextLesson(page, tour);
    const shows = (tour.welcome || releases.length > 0) && answered !== version;

    const answer = (action: 'skip' | 'dismiss') => {
        setAnswered(version);
        // The server asks again on the next page if it didn't hear this...
        remember(action === 'skip' ? { action } : { action, version })
            .then((now) => {
                router.replaceProp('tour', now);

                if (action === 'dismiss') {
                    router.replaceProp('news', { version, releases: [] });
                }
            })
            .catch(() => undefined);
    };

    return (
        <Dialog open={shows} onOpenChange={(open) => !open && answer('skip')}>
            <DialogContent
                sheet={false}
                showCloseButton={false}
                className="h-dvh max-w-none grid-rows-[auto_minmax(0,1fr)] gap-0 overflow-hidden rounded-none border-0 p-0 sm:h-[calc(100dvh-3rem)] sm:w-[calc(100vw-3rem)] sm:max-w-none sm:rounded-2xl sm:border lg:grid-cols-[minmax(18rem,2fr)_3fr] lg:grid-rows-1"
                onOpenAutoFocus={(event) => {
                    event.preventDefault();
                    (event.currentTarget as HTMLElement).focus();
                }}
            >
                <div className="flex flex-col justify-center gap-3 bg-[#34474f] px-6 py-5 text-white sm:px-10 lg:gap-6 lg:py-10">
                    <Mark className="size-10 rounded-xl ring-1 ring-white/25 lg:size-20" />
                    <DialogTitle className="text-2xl leading-tight font-semibold tracking-tight text-balance lg:text-4xl">
                        {tour.welcome ? `Welcome, ${firstName(auth.name)}` : "Here's what's new in Slate"}
                    </DialogTitle>
                    <DialogDescription className="text-sm text-white/85 lg:text-lg">
                        {tour.welcome
                            ? `This is where ${store.name} keeps its orders, its stock, and everything else. Take the tour, and you'll practice the work in a make-believe store, where you can't break anything.`
                            : releases.length > 1
                              ? `${releases.length} updates came out since you last looked. The newest is at the top.`
                              : 'Slate has been updated since you last looked.'}
                    </DialogDescription>
                </div>
                <div className="grid min-h-0 grid-rows-[minmax(0,1fr)_auto]">
                    <div
                        role="region"
                        aria-label={tour.welcome ? 'What you will practice' : 'What changed'}
                        tabIndex={0}
                        className="overflow-y-auto px-6 py-6 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset sm:px-10 lg:py-10"
                    >
                        {tour.welcome ? <Plan lessons={lessons} /> : <News releases={releases} />}
                    </div>
                    <footer className="flex flex-wrap items-center gap-2 border-t px-6 py-4 sm:px-10">
                        {next && (
                            <Button size="lg" className="max-sm:px-3" onClick={() => start(next.id, page, version)}>
                                <GraduationCap className="max-sm:hidden" aria-hidden />
                                {tour.done.length > 0 || tour.current ? 'Go on with the tour' : 'Start the tour'}
                                <ArrowRight className="max-sm:hidden" aria-hidden />
                            </Button>
                        )}
                        <Button size="lg" className="max-sm:px-3" variant="outline" onClick={() => answer('skip')}>
                            Skip for now
                        </Button>
                        <Button
                            size="lg"
                            className="max-sm:px-3"
                            variant={next ? 'ghost' : 'default'}
                            onClick={() => answer('dismiss')}
                        >
                            {next ? 'Dismiss' : 'Got it'}
                        </Button>
                        <p className="w-full text-xs text-muted-foreground">
                            {next
                                ? "Skip it, and we'll ask again the next time you sign in. Either way, the tour stays at the bottom of the menu."
                                : "You can read this again under What's new, at the bottom of the menu."}
                        </p>
                    </footer>
                </div>
            </DialogContent>
        </Dialog>
    );
}

const firstName = (name: string) => name.trim().split(/\s+/)[0] ?? '';

function Plan({ lessons }: { lessons: Lesson[] }) {
    const minutes = lessons.reduce((sum, lesson) => sum + lesson.minutes, 0);

    return (
        <Section
            title="What you'll practice"
            about={`We picked these for your role. All together they take about ${minutes} minutes, and you can stop whenever you like.`}
        >
            <ol className="grid gap-3 xl:grid-cols-2">
                {lessons.map(({ id, title, about, minutes: long }, index) => (
                    <li key={id} className="flex gap-3 rounded-xl border bg-card p-4 text-sm">
                        <span
                            aria-hidden
                            className="grid size-7 shrink-0 place-items-center rounded-full bg-accent text-xs font-semibold"
                        >
                            {index + 1}
                        </span>
                        <div>
                            <h3 className="font-medium">{title}</h3>
                            <p className="text-muted-foreground">{about}</p>
                            <p className="mt-1 text-xs text-muted-foreground">About {long} minutes</p>
                        </div>
                    </li>
                ))}
            </ol>
        </Section>
    );
}

function News({ releases }: { releases: Release[] }) {
    return (
        <div className="grid max-w-2xl gap-8">
            {releases.map((release) => (
                <Section key={release.version} title={`Version ${release.version.slice(1)}`}>
                    <Notes release={release} heading="h3" />
                </Section>
            ))}
        </div>
    );
}

function Section({ title, about, children }: { title: string; about?: string; children: ReactNode }) {
    return (
        <section className="grid gap-4">
            <div>
                <h2 className="text-lg font-semibold">{title}</h2>
                {about && <p className="text-sm text-muted-foreground">{about}</p>}
            </div>
            {children}
        </section>
    );
}
