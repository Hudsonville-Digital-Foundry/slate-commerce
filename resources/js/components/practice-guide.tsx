import { usePage } from '@inertiajs/react';
import { ArrowRight, Check, GraduationCap, Pause } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import { Mark } from '@/components/mark';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { openDialog } from '@/lib/practice/find';
import { advance, closeLabel, comeBack, leave, nextLesson, rewind, start, useGuide } from '@/lib/practice/guide';
import { fromPractice, isPractice, lessonsPath } from '@/lib/practice/paths';
import { isOpen } from '@/lib/practice/sandbox';
import { cn } from '@/lib/utils';

interface Box {
    top: number;
    left: number;
    width: number;
    height: number;
}

const margin = 6;
/** How long a dialog may take to open or close before someone must have closed it. */
const patience = 700;

function around(targets: Element[]): Box | null {
    const boxes = targets.map((target) => target.getBoundingClientRect());

    if (boxes.length === 0) {
        return null;
    }

    const top = Math.min(...boxes.map((box) => box.top)) - margin;
    const left = Math.min(...boxes.map((box) => box.left)) - margin;

    return {
        top,
        left,
        width: Math.max(...boxes.map((box) => box.right)) + margin - left,
        height: Math.max(...boxes.map((box) => box.bottom)) + margin - top,
    };
}

const corners = ['right-4 bottom-4', 'left-4 bottom-4', 'right-4 top-16', 'left-4 top-16'] as const;

/** The first corner where the card doesn't cover what it points at. */
function cornerFor(target: Box | null, card: DOMRect | undefined) {
    if (!target || !card) {
        return 0;
    }

    const free = corners.findIndex((_, index) => {
        const left = index % 2 === 0 ? window.innerWidth - card.width - 16 : 16;
        const top = index < 2 ? window.innerHeight - card.height - 16 : 64;

        return (
            target.left > left + card.width ||
            target.left + target.width < left ||
            target.top > top + card.height ||
            target.top + target.height < top
        );
    });

    return Math.max(free, 0);
}

/** Leads someone through a lesson in the practice store, one step at a time. */
export function PracticeGuide() {
    const { url } = usePage();
    const guide = useGuide();
    const path = fromPractice(url).split('?')[0] ?? '';
    const card = useRef<HTMLElement>(null);
    const [box, setBox] = useState<Box | null>(null);
    const [corner, setCorner] = useState(0);
    const [astray, setAstray] = useState(false);

    const step = guide?.finished ? undefined : guide?.steps[guide.index];
    const expected = guide?.page ?? '';
    const world = guide?.world;

    // Pages change in ways that nothing tells about, such as a dialog that opens, so this keeps looking.
    useEffect(() => {
        if (!step || !world) {
            setBox(null);
            setAstray(false);

            return;
        }

        let inView = 0;
        let without = 0;
        let marked: Element[] = [];
        const began = Date.now();

        const look = () => {
            if (step.until?.({ world, path })) {
                advance(path);

                return;
            }

            const lost = path !== expected && Date.now() - began > patience;
            setAstray(lost);

            if (step.within === 'dialog' && !openDialog()) {
                without ||= Date.now();

                if (Date.now() - without > patience) {
                    rewind();

                    return;
                }
            } else {
                without = 0;
            }

            const found = lost ? [] : [step.at?.()].flat().filter((target) => target instanceof Element);
            marked.forEach((each) => !found.includes(each) && each.removeAttribute('data-guide-target'));
            found.forEach((each) => each.setAttribute('data-guide-target', ''));
            marked = found;

            const [first] = found;
            // A page that just opened may still jump to its top, and someone may scroll away later...
            if (first && inView < 3) {
                const { top, height } = first.getBoundingClientRect();
                if (top < 0 || top + Math.min(height, window.innerHeight / 2) > window.innerHeight) {
                    first.scrollIntoView({ block: 'center' });
                    inView = 0;
                } else {
                    inView++;
                }
            }

            const next = around(found);
            setBox((now) => (JSON.stringify(now) === JSON.stringify(next) ? now : next));
            setCorner(cornerFor(next, card.current?.getBoundingClientRect()));
        };

        look();
        const timer = setInterval(look, 120);

        return () => {
            clearInterval(timer);
            marked.forEach((each) => each.removeAttribute('data-guide-target'));
        };
    }, [step, world, path, expected]);

    if (!guide) {
        return null;
    }

    const { lesson, steps, index, notice } = guide;
    const text = typeof step?.text === 'function' ? step.text() : step?.text;

    return (
        <>
            {box && (
                <div
                    aria-hidden
                    className="pointer-events-none fixed z-[55] rounded-lg ring-4 ring-brand ring-offset-1 ring-offset-brand-strong transition-[top,left,width,height] duration-150 motion-safe:animate-pulse"
                    style={box}
                />
            )}
            <section
                ref={card}
                data-guide={lesson.id}
                data-step={guide.finished ? 'finished' : index}
                data-type={step?.type?.()}
                aria-label="Practice guide"
                className={cn(
                    'fixed z-[60] flex max-h-[60vh] w-88 max-w-[calc(100vw-2rem)] flex-col rounded-xl border border-brand-strong bg-popover text-popover-foreground shadow-lg',
                    corners[corner],
                )}
            >
                <header className="flex items-center gap-2 border-b px-4 py-2 text-xs text-muted-foreground">
                    <GraduationCap className="size-4 text-brand-strong" aria-hidden />
                    <span className="min-w-0 flex-1 truncate font-medium">{lesson.title}</span>
                    {step && (
                        <span className="tabular-nums">
                            {index + 1} of {steps.length}
                        </span>
                    )}
                </header>
                <div className="grid gap-2 overflow-y-auto px-4 py-3 text-sm" aria-live="polite">
                    {step ? (
                        <>
                            <h2 className="font-semibold">{astray ? 'You took another turn' : step.title}</h2>
                            <p>{astray ? 'Have a look around if you like. The lesson waits for you.' : text}</p>
                            {!astray && step.points && (
                                <ul className="grid gap-1.5">
                                    {step.points.map((point) => {
                                        const [name, ...about] = point.split(': ');

                                        return (
                                            <li key={point}>
                                                <span className="font-medium">{name}:</span> {about.join(': ')}
                                            </li>
                                        );
                                    })}
                                </ul>
                            )}
                            {notice && <p className="rounded-md bg-muted px-3 py-2 text-muted-foreground">{notice}</p>}
                        </>
                    ) : (
                        <Finished />
                    )}
                </div>
                {step && (
                    <footer className="flex items-center justify-between gap-2 border-t px-4 py-2.5">
                        <Button variant="ghost" size="sm" onClick={() => void leave()}>
                            <Pause aria-hidden />
                            Pause
                        </Button>
                        {astray ? (
                            <Button size="sm" onClick={comeBack}>
                                Take me back
                            </Button>
                        ) : (
                            !step.until && (
                                <Button size="sm" onClick={() => advance(path)}>
                                    {index + 1 < steps.length ? 'Next' : 'Finish'}
                                </Button>
                            )
                        )}
                    </footer>
                )}
            </section>
            <PracticeLabel open={guide.label} />
        </>
    );
}

function Finished() {
    const guide = useGuide();

    if (!guide) {
        return null;
    }

    const { from, done, lesson } = guide;
    const next = nextLesson(from, { done, current: '' });

    return (
        <>
            <h2 className="flex items-center gap-2 font-semibold">
                <span className="grid size-5 place-items-center rounded-full bg-brand-strong text-background">
                    <Check className="size-3.5" aria-hidden />
                </span>
                {next ? 'You did it' : 'You did them all'}
            </h2>
            <p>
                {next
                    ? `That was "${lesson.title}." Next up is "${next.title}," which takes about ${next.minutes} minutes.`
                    : "That's the whole tour. You can take any lesson again from the menu, whenever you want to practice."}
            </p>
            <div className="mt-1 flex flex-wrap gap-2">
                {next && (
                    <Button size="sm" onClick={() => start(next.id, from)}>
                        Next lesson <ArrowRight aria-hidden />
                    </Button>
                )}
                <Button size="sm" variant={next ? 'outline' : 'default'} onClick={() => void leave()}>
                    {next ? 'Stop for now' : 'Go to your store'}
                </Button>
            </div>
        </>
    );
}

/** A label that no carrier would take, for someone to "print." */
function PracticeLabel({ open }: { open: boolean }) {
    return (
        <Dialog open={open} onOpenChange={(now) => !now && closeLabel()}>
            <DialogContent className="sm:max-w-sm">
                <DialogHeader>
                    <DialogTitle>Your label</DialogTitle>
                    <DialogDescription>In the real store, this opens as a file to print.</DialogDescription>
                </DialogHeader>
                <div className="grid gap-4 rounded-md border-2 border-dashed border-input p-4 text-sm">
                    <div className="flex items-center justify-between border-b pb-3">
                        <Mark />
                        <span className="text-lg font-bold tracking-widest">PRACTICE</span>
                    </div>
                    <address className="whitespace-pre-line not-italic">
                        {'Robin Vale\n410 Cherry St SE\nGrand Rapids, MI 49503'}
                    </address>
                    <div
                        aria-hidden
                        className="h-14 bg-[repeating-linear-gradient(90deg,currentColor_0_2px,transparent_2px_5px,currentColor_5px_9px,transparent_9px_11px)]"
                    />
                    <p className="text-center font-mono text-xs">9400 1000 0000 1042</p>
                </div>
                <Button onClick={closeLabel}>It&apos;s on the box</Button>
            </DialogContent>
        </Dialog>
    );
}

/** Says, on every page of the practice store, that it isn't the real one. */
export function PracticeBar() {
    return (
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-lg border border-brand-strong bg-accent px-4 py-2.5 text-sm">
            <p>
                <span className="font-semibold">You&apos;re practicing.</span> None of this is real, and nothing you do
                here changes your store.
            </p>
            <Button variant="outline" size="sm" onClick={() => void leave()}>
                Back to your store
            </Button>
        </div>
    );
}

/**
 * Keeps the real store and the practice store apart when someone goes back or
 * forward, or loads the page again. The browser remembers old pages, and a page
 * of one must never talk to the other.
 */
export function useOneStoreAtATime() {
    const { url, component } = usePage();

    useEffect(() => {
        const lessons = component === 'Admin/Practice';

        if (isPractice(url) && !isOpen() && !(lessons && url === lessonsPath)) {
            window.location.replace(lessonsPath);
        } else if (isOpen() && (lessons || !isPractice(url))) {
            window.location.reload();
        }
    }, [url, component]);
}
