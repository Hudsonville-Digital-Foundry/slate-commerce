import { router } from '@inertiajs/react';
import { useSyncExternalStore } from 'react';

import { type Lesson, lessons, lessonsFor, type Step } from '@/lib/practice/lessons';
import * as sandbox from '@/lib/practice/sandbox';
import { newWorld, type World } from '@/lib/practice/store';

/** How far someone is in the tour, as tour/tour.go has it. */
export interface Tour {
    /** Nobody welcomed them yet. */
    welcome: boolean;
    /** They skipped the welcome or the news until they sign in again. */
    later: boolean;
    done: string[];
    current: string;
}

type Saying =
    | { action: 'skip' }
    | { action: 'dismiss'; version?: string }
    | { action: 'start'; lesson: string; version?: string }
    | { action: 'finish'; lesson: string };

let saving: Promise<unknown> = Promise.resolve();

/** Lets the server know how far someone is, one thing at a time, so that nothing it hears gets lost. */
export function remember(saying: Saying): Promise<Tour> {
    const answer = saving.then(() => sandbox.sendForReal<Tour>({ method: 'put', url: '/admin/tour', data: saying }));
    saving = answer.catch(() => undefined);

    return answer;
}

interface Guide {
    lesson: Lesson;
    steps: Step[];
    index: number;
    /** The page that the step is about. */
    page: string;
    finished: boolean;
    done: string[];
    /** A word about something that practice doesn't have. */
    notice: string;
    /** Whether the pretend label is on the screen. */
    label: boolean;
    world: World;
    from: sandbox.RealPage;
}

let guide: Guide | null = null;
const listeners = new Set<() => void>();

function set(change: Partial<Guide> | null) {
    guide = change && guide ? { ...guide, ...change } : null;
    listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
    listeners.add(listener);

    return () => void listeners.delete(listener);
}

export const useGuide = () =>
    useSyncExternalStore(
        subscribe,
        () => guide,
        () => null,
    );

// Where someone stopped, with their practice store as they left it. Only this
// browser has it. Elsewhere, the lesson starts from the top.
interface Bookmark {
    lesson: string;
    index: number;
    /** How many steps the lesson had, which an update may change. */
    of: number;
    page: string;
    world: World;
}

const bookmarkKey = (from: sandbox.RealPage) => `slate:practice:${from.props.auth?.id}`;

function readBookmark(from: sandbox.RealPage, lesson: string, of: number): Bookmark | null {
    try {
        const saved = JSON.parse(localStorage.getItem(bookmarkKey(from)) ?? 'null') as Bookmark | null;

        return saved?.lesson === lesson && saved.of === of ? saved : null;
    } catch {
        return null;
    }
}

function saveBookmark() {
    if (!guide) {
        return;
    }

    const { from, lesson, steps, index, page, world } = guide;
    try {
        localStorage.setItem(
            bookmarkKey(from),
            JSON.stringify({ lesson: lesson.id, index, of: steps.length, page, world } satisfies Bookmark),
        );
    } catch {
        // Without room for it, the lesson starts from the top next time...
    }
}

const whoIs = (from: sandbox.RealPage) => ({
    can: (...permissions: string[]) =>
        permissions.every((permission) => (from.props.auth?.can as string[] | undefined)?.includes(permission)),
    desks: from.props.desks ?? [],
});

/** The lesson to go on with, or null when someone did them all. */
export function nextLesson(from: sandbox.RealPage, { done, current }: Pick<Tour, 'done' | 'current'>) {
    const theirs = lessonsFor(whoIs(from));

    return theirs.find(({ id }) => id === current) ?? theirs.find(({ id }) => !done.includes(id)) ?? null;
}

/** Opens the practice store for a lesson, where someone stopped before if they did. */
export function start(id: string, from: sandbox.RealPage, version?: string) {
    const lesson = lessons.find((each) => each.id === id);
    const { auth, store, tour } = from.props;

    if (!lesson || !auth) {
        return;
    }

    const steps = lesson.steps(whoIs(from));
    const saved = readBookmark(from, id, steps.length);
    const world = saved?.world ?? newWorld({ id: auth.id, name: auth.name, email: auth.email }, store.currency);
    const page = saved?.page ?? steps[0]!.page;

    sandbox.close();
    void remember({ action: 'start', lesson: id, version }).catch(() => undefined);
    sandbox.open({
        from,
        world,
        onMissing: () => set({ notice: "That part isn't in the practice store. You'll find it in the real one." }),
        onLeave: (path) =>
            /^\/admin\/orders\/\d+\/labels\/\d+$/.test(path)
                ? set({ label: true })
                : set({ notice: 'That link leaves the practice store, so it does nothing for now.' }),
    });

    guide = {
        lesson,
        steps,
        index: saved?.index ?? 0,
        page,
        finished: false,
        done: guide?.done ?? tour?.done ?? [],
        notice: '',
        label: false,
        world,
        from,
    };
    set({});
    router.visit(page);
}

/** Goes to the next step, or ends the lesson after the last one. */
export function advance(path: string) {
    if (!guide || guide.finished) {
        return;
    }

    const next = guide.steps[guide.index + 1];

    if (!next) {
        const { lesson, done, from } = guide;
        set({ finished: true, notice: '', done: [...new Set([...done, lesson.id])] });
        localStorage.removeItem(bookmarkKey(from));
        void remember({ action: 'finish', lesson: lesson.id }).catch(() => undefined);

        return;
    }

    set({
        index: guide.index + 1,
        page: next.page || (guide.steps[guide.index]!.page ? path : guide.page),
        notice: '',
    });

    if (!next.within) {
        saveBookmark();
    }
}

/** Goes back to the last step that someone can start from. */
export function rewind() {
    if (!guide) {
        return;
    }

    let index = guide.index;
    while (index > 0 && guide.steps[index]!.within) {
        index--;
    }
    set({ index, page: guide.steps[index]!.page || guide.page });
}

/** Leads back to the page that the step is about. */
export function comeBack() {
    rewind();

    if (guide) {
        set({ notice: '' });
        router.visit(guide.page);
    }
}

export const closeLabel = () => set({ label: false });

/** Goes back to the real store. Loading the page again leaves nothing of the practice store behind. */
export async function leave(to = '/admin') {
    // Loading a page cuts off what is still on its way to the server, such as a lesson that just ended...
    await Promise.race([saving, new Promise((resolve) => setTimeout(resolve, 2000))]);
    window.location.assign(to);
}
