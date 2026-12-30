import { useHttp } from '@inertiajs/react';
import {
    ArrowDown,
    ArrowUp,
    Copy,
    GripVertical,
    type LucideIcon,
    Monitor,
    Plus,
    Redo2,
    Smartphone,
    Trash2,
    Undo2,
} from 'lucide-react';
import {
    type KeyboardEvent,
    type PointerEvent as ReactPointerEvent,
    type ReactNode,
    useEffect,
    useRef,
    useState,
} from 'react';

import { type Around as Surroundings, PartFields, partIcons } from '@/components/email-parts';
import { Button } from '@/components/ui/button';
import { type BlockKind, blockNames } from '@/lib/campaigns';
import {
    around,
    begin,
    type Box,
    type Drop,
    dropAt,
    duplicate,
    find,
    insert,
    morph,
    move,
    type Part,
    type Place,
    placeOf,
    remove,
    update,
    type Zone,
} from '@/lib/email-designer';
import { cn } from '@/lib/utils';

interface DesignerProps extends Surroundings {
    subject: string;
    previewText: string;
    parts: Part[];
    onChange: (parts: Part[]) => void;
    /** Where a new button leads until staff choose. */
    site: string;
    error?: string;
    /** More buttons above the email. */
    children?: ReactNode;
}

const kinds = Object.keys(blockNames) as BlockKind[];

/** What someone drags: a part of the email, or a new one of a kind. */
interface Dragged {
    kind: BlockKind;
    id: string | null;
    x: number;
    y: number;
    drop: Drop | null;
}

/**
 * Makes an email by dragging. It shows the email as the server writes it, so that it looks like what
 * people get, and lays what staff can press and drag on top.
 */
export function EmailDesigner({
    subject,
    previewText,
    parts,
    onChange,
    site,
    error,
    children,
    ...surroundings
}: DesignerProps) {
    const history = useHistory(parts, onChange);
    const [selected, setSelected] = useState<string | null>(null);
    const [adding, setAdding] = useState(false);
    const [phone, setPhone] = useState(false);
    const [said, setSaid] = useState('');
    const canvas = useRef<HTMLDivElement>(null);
    const panel = useRef<HTMLElement>(null);
    const { frame, layout, problem } = useEmail({ subject, previewText, parts });
    const part = find(parts, selected);
    const place = part && placeOf(parts, part.id);

    const select = (id: string | null) => {
        setSelected(id);
        setAdding(false);
    };

    const shown = !!selected && !!layout.boxes[selected];

    // The settings cover the bottom of a small screen, so the part has to be above them...
    useEffect(() => {
        const box = selected ? layout.boxes[selected] : undefined;

        if (box && canvas.current && window.innerWidth < 1280) {
            const top = canvas.current.getBoundingClientRect().top + box.top;

            if (top < 80 || top + Math.min(box.height, 160) > window.innerHeight * 0.45) {
                window.scrollBy({ top: top - 120, behavior: 'smooth' });
            }
        }
        // Only when another part is selected, or a new one shows up, and not while someone types in it.
        // oxlint-disable-next-line react-hooks/exhaustive-deps
    }, [selected, shown]);

    const add = (kind: BlockKind, to?: Place) => {
        const now = history.latest();
        const near = to ? around(now, to)[to.index - 1] : (find(now, selected) ?? now.at(-1));
        const added = begin(kind, site, near);
        const after = selected ? placeOf(now, selected) : undefined;
        const fallback: Place = { parent: null, column: 0, index: now.length };
        let next = to ?? (after ? { ...after, index: after.index + 1 } : fallback);

        // Columns don't go in columns, but below them.
        if (kind === 'columns' && next.parent !== null) {
            next = { parent: null, column: 0, index: (placeOf(now, next.parent)?.index ?? now.length) + 1 };
        }

        history.apply((all) => insert(all, added, next));
        select(added.id);
        setSaid(`${blockNames[kind]} added.`);
        // The button that was pressed makes way for the settings of the new part.
        requestAnimationFrame(() => panel.current?.focus({ preventScroll: true }));
    };

    const shift = (id: string, by: -1 | 1) => {
        const from = placeOf(history.latest(), id);

        if (!from) {
            return;
        }

        const count = around(history.latest(), from).length;
        const index = from.index + by;

        if (index >= 0 && index < count) {
            history.apply((all) => move(all, id, { ...from, index: by > 0 ? index + 1 : index }));
            setSaid(`Moved to ${index + 1} of ${count}.`);
        }
    };

    const drop = (id: string) => {
        history.apply((all) => remove(all, id));
        select(null);
        setSaid('Removed. You can undo that.');
    };

    const copy = (id: string) => {
        const [next, made] = duplicate(history.latest(), id);
        history.apply(() => next);
        select(made);
        setSaid('Copied.');
    };

    const { dragged, start, wasDragged } = useDrag({
        canvas,
        zones: () => zonesOf(history.latest(), layout),
        onDrop: (kind, id, to) => {
            if (id) {
                history.apply((all) => move(all, id, to));
                select(id);
            } else {
                add(kind, to);
            }
        },
    });

    const onKey = (event: KeyboardEvent) => {
        const typing = (event.target as Element).closest('input, textarea, select, [contenteditable]');

        if (!typing && (event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'z') {
            event.preventDefault();
            (event.shiftKey ? history.redo : history.undo)();
        }
    };

    const onPartKey = (event: KeyboardEvent, id: string) => {
        if (event.key === 'Delete' || event.key === 'Backspace') {
            event.preventDefault();
            drop(id);
        } else if (event.altKey && (event.key === 'ArrowUp' || event.key === 'ArrowDown')) {
            event.preventDefault();
            shift(id, event.key === 'ArrowUp' ? -1 : 1);
        } else if (event.key === 'Escape') {
            select(null);
        }
    };

    const open = !!part || adding;

    return (
        // The keys work wherever the focus is in here, and there are buttons that do the same.
        // oxlint-disable-next-line jsx-a11y/no-static-element-interactions
        <section
            aria-label="Email"
            className={cn('grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]', open && 'max-xl:pb-[50dvh]')}
            onKeyDown={onKey}
        >
            <div className="grid min-w-0 gap-3">
                <div className="flex flex-wrap items-center gap-2">
                    <Button type="button" className="xl:hidden" onClick={() => (setSelected(null), setAdding(true))}>
                        <Plus aria-hidden />
                        Add
                    </Button>
                    <Tool icon={Undo2} label="Undo" disabled={!history.canUndo} run={history.undo} />
                    <Tool icon={Redo2} label="Redo" disabled={!history.canRedo} run={history.redo} />
                    <span className="flex-1" />
                    <Button
                        type="button"
                        variant="outline"
                        className="max-sm:hidden"
                        aria-pressed={phone}
                        onClick={() => setPhone(!phone)}
                    >
                        {phone ? <Monitor aria-hidden /> : <Smartphone aria-hidden />}
                        {phone ? 'See it on a computer' : 'See it on a phone'}
                    </Button>
                    {children}
                </div>
                {(error || problem) && (
                    <p role="alert" className="text-sm text-destructive">
                        {error || problem}
                    </p>
                )}
                {/* oxlint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions */}
                <div
                    className="overflow-clip rounded-xl border bg-muted max-sm:-mx-4 max-sm:rounded-none max-sm:border-x-0"
                    onClick={() => !wasDragged() && select(null)}
                >
                    <div
                        ref={canvas}
                        className={cn('relative mx-auto', phone && 'max-w-[390px]')}
                        style={{ height: layout.height || 480 }}
                    >
                        <iframe
                            ref={frame}
                            title="The email"
                            tabIndex={-1}
                            srcDoc="<!DOCTYPE html><html><head></head><body></body></html>"
                            sandbox="allow-same-origin"
                            className="pointer-events-none absolute inset-0 size-full"
                        />
                        {inOrder(parts).map((each) => {
                            const box = layout.boxes[each.id];

                            return (
                                box && (
                                    <PartBox
                                        key={each.id}
                                        part={each}
                                        box={box}
                                        selected={each.id === selected}
                                        faded={each.id === dragged?.id}
                                        onSelect={() => !wasDragged() && select(each.id)}
                                        onGrab={(event) => start(event, each.kind, each.id)}
                                        onKey={(event) => onPartKey(event, each.id)}
                                    />
                                )
                            );
                        })}
                        {part && place && layout.boxes[part.id] && !dragged && (
                            <Tools
                                box={layout.boxes[part.id]!}
                                side={layout.side}
                                name={blockNames[part.kind].toLowerCase()}
                                first={place.index === 0}
                                last={place.index === around(parts, place).length - 1}
                                onGrab={(event) => start(event, part.kind, part.id)}
                                onMove={(by) => shift(part.id, by)}
                                onCopy={() => copy(part.id)}
                                onRemove={() => drop(part.id)}
                            />
                        )}
                        {dragged?.drop && (
                            <div
                                aria-hidden
                                className="pointer-events-none absolute z-20 h-1 -translate-y-1/2 rounded-full bg-ring"
                                style={dragged.drop.line}
                            />
                        )}
                    </div>
                </div>
            </div>
            <aside
                ref={panel}
                tabIndex={-1}
                aria-label="Parts"
                className={cn(
                    'outline-none rounded-xl border bg-card p-5 xl:sticky xl:top-6 xl:max-h-[calc(100dvh-3rem)] xl:overflow-y-auto',
                    'max-xl:fixed max-xl:inset-x-0 max-xl:bottom-(--bars) max-xl:z-20 max-xl:max-h-[50dvh] max-xl:overflow-y-auto max-xl:overscroll-contain max-xl:rounded-b-none max-xl:border-x-0 max-xl:shadow-2xl md:max-xl:left-60',
                    !open && 'max-xl:hidden',
                )}
            >
                {part && place ? (
                    <>
                        <PanelTitle title={blockNames[part.kind]} close="Done" onClose={() => select(null)} />
                        <PartFields
                            key={part.id}
                            {...surroundings}
                            part={part}
                            nested={place.parent !== null}
                            round={history.round}
                            onChange={(values) =>
                                history.apply(
                                    (all) => update(all, part.id, values),
                                    `${part.id} ${Object.keys(values).join()}`,
                                )
                            }
                        />
                        {part.columns?.map((column, i) => (
                            <SideParts
                                // The sides have no names, and stay in their places.
                                // oxlint-disable-next-line react/no-array-index-key
                                key={i}
                                side={i === 0 ? 'left' : 'right'}
                                onAdd={(kind) => add(kind, { parent: part.id, column: i, index: column.length })}
                            />
                        ))}
                    </>
                ) : (
                    <>
                        <PanelTitle
                            title="Add to your email"
                            close={adding ? 'Close' : ''}
                            onClose={() => setAdding(false)}
                        />
                        <ul className="grid grid-cols-3 gap-2 sm:max-xl:grid-cols-5">
                            {kinds.map((kind) => {
                                const Icon = partIcons[kind];

                                return (
                                    <li key={kind}>
                                        <button
                                            type="button"
                                            className="grid size-full cursor-grab content-center justify-items-center gap-2 rounded-lg border bg-background px-1 py-3 text-center text-xs leading-tight font-medium outline-none hover:border-ring hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
                                            onPointerDown={(event) =>
                                                event.pointerType === 'mouse' && start(event, kind, null)
                                            }
                                            onClick={() => !wasDragged() && add(kind)}
                                        >
                                            <Icon className="size-5 text-brand-strong" aria-hidden />
                                            {blockNames[kind]}
                                        </button>
                                    </li>
                                );
                            })}
                        </ul>
                        <p className="mt-4 text-sm text-muted-foreground max-xl:hidden">
                            Drag one into your email, or select it to add it at the end. Select anything in the email to
                            change it.
                        </p>
                    </>
                )}
            </aside>
            {dragged && <Ghost dragged={dragged} />}
            <p aria-live="polite" className="sr-only">
                {said}
            </p>
        </section>
    );
}

const inOrder = (parts: Part[]) => parts.flatMap((part) => [part, ...(part.columns ?? []).flat()]);

/** Puts a part in a column without dragging. */
function SideParts({ side, onAdd }: { side: 'left' | 'right'; onAdd: (kind: BlockKind) => void }) {
    return (
        <fieldset className="mt-5">
            <legend className="mb-2 text-sm font-medium">Add to the {side} side</legend>
            <div className="grid grid-cols-4 gap-2">
                {kinds
                    .filter((kind) => kind !== 'columns')
                    .map((kind) => {
                        const Icon = partIcons[kind];

                        return (
                            <button
                                key={kind}
                                type="button"
                                aria-label={blockNames[kind]}
                                title={blockNames[kind]}
                                className="grid h-(--control) place-items-center rounded-lg border bg-background outline-none hover:border-ring hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
                                onClick={() => onAdd(kind)}
                            >
                                <Icon className="size-4 text-brand-strong" aria-hidden />
                            </button>
                        );
                    })}
            </div>
        </fieldset>
    );
}

function PanelTitle({ title, close, onClose }: { title: string; close: string; onClose: () => void }) {
    return (
        <div className="mb-4 flex min-h-8 items-center justify-between gap-2">
            <h2 className="font-semibold">{title}</h2>
            {close && (
                <Button type="button" variant="outline" size="sm" onClick={onClose}>
                    {close}
                </Button>
            )}
        </div>
    );
}

interface PartBoxProps {
    part: Part;
    box: Box;
    selected: boolean;
    faded: boolean;
    onSelect: () => void;
    onGrab: (event: ReactPointerEvent) => void;
    onKey: (event: KeyboardEvent) => void;
}

/** What someone presses to select a part, right on top of it. */
function PartBox({ part, box, selected, faded, onSelect, onGrab, onKey }: PartBoxProps) {
    const says = part.kind === 'text' && part.html ? part.html.replace(/<[^>]*>/g, ' ') : part.text;

    return (
        <button
            type="button"
            aria-label={`${blockNames[part.kind]}${says ? `: ${says.trim().slice(0, 60)}` : ''}`}
            aria-pressed={selected}
            aria-keyshortcuts="Delete Alt+ArrowUp Alt+ArrowDown"
            className={cn(
                'absolute cursor-grab rounded-xs outline-2 -outline-offset-2 outline-transparent hover:outline-ring/50 focus-visible:outline-ring',
                selected && 'outline-ring hover:outline-ring',
                faded && 'bg-background/60',
            )}
            style={box}
            onPointerDown={(event) => event.pointerType === 'mouse' && onGrab(event)}
            onClick={(event) => {
                event.stopPropagation();
                onSelect();
            }}
            onKeyDown={onKey}
        />
    );
}

interface ToolsProps {
    box: Box;
    side: number | null;
    name: string;
    first: boolean;
    last: boolean;
    onGrab: (event: ReactPointerEvent) => void;
    onMove: (by: -1 | 1) => void;
    onCopy: () => void;
    onRemove: () => void;
}

/** The buttons next to the part that is selected, or above it on a small screen. */
function Tools({ box, side, name, first, last, onGrab, onMove, onCopy, onRemove }: ToolsProps) {
    return (
        // oxlint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions
        <div
            className={cn(
                'absolute z-20 flex bg-primary text-primary-foreground',
                side === null ? '-translate-x-full -translate-y-full rounded-t-md' : 'flex-col rounded-md',
            )}
            style={
                side === null
                    ? { left: Math.max(box.left + box.width, 200), top: Math.max(box.top, 36) }
                    : { left: side, top: box.top }
            }
            onClick={(event) => event.stopPropagation()}
        >
            {/* The arrows do the same for people who can't drag. */}
            <span
                aria-hidden
                title="Drag to move"
                className="grid size-9 cursor-grab touch-none place-items-center"
                onPointerDown={onGrab}
            >
                <GripVertical className="size-4" />
            </span>
            {(
                [
                    [ArrowUp, `Move ${name} up`, () => onMove(-1), first],
                    [ArrowDown, `Move ${name} down`, () => onMove(1), last],
                    [Copy, `Copy ${name}`, onCopy, false],
                    [Trash2, `Remove ${name}`, onRemove, false],
                ] as [LucideIcon, string, () => void, boolean][]
            ).map(([Icon, label, run, disabled]) => (
                <button
                    key={label}
                    type="button"
                    aria-label={label}
                    title={label}
                    disabled={disabled}
                    className="grid size-9 place-items-center rounded-md outline-none hover:bg-primary-foreground/15 focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40"
                    onClick={run}
                >
                    <Icon className="size-4" aria-hidden />
                </button>
            ))}
        </div>
    );
}

function Tool({
    icon: Icon,
    label,
    disabled,
    run,
}: {
    icon: LucideIcon;
    label: string;
    disabled: boolean;
    run: () => void;
}) {
    return (
        <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label={label}
            title={label}
            disabled={disabled}
            onClick={run}
        >
            <Icon aria-hidden />
        </Button>
    );
}

function Ghost({ dragged: { kind, x, y } }: { dragged: Dragged }) {
    const Icon = partIcons[kind];

    return (
        <div
            aria-hidden
            className="pointer-events-none fixed z-50 flex items-center gap-2 rounded-lg border bg-popover px-3 py-2 text-sm font-medium shadow-lg"
            style={{ left: x + 12, top: y + 12 }}
        >
            <Icon className="size-4 text-brand-strong" />
            {blockNames[kind]}
        </div>
    );
}

/** The parts, with what they were before. Typing in one field counts as one change. */
function useHistory(parts: Part[], onChange: (parts: Part[]) => void) {
    const latest = useRef(parts);
    const past = useRef<Part[][]>([]);
    const future = useRef<Part[][]>([]);
    const typing = useRef({ key: '', at: 0 });
    const [round, setRound] = useState(0);
    const [can, setCan] = useState({ undo: false, redo: false });

    const show = (next: Part[]) => {
        latest.current = next;
        setCan({ undo: past.current.length > 0, redo: future.current.length > 0 });
        onChange(next);
    };

    const step = (from: Part[][], to: Part[][]) => {
        const next = from.pop();

        if (next) {
            to.push(latest.current);
            typing.current.key = '';
            setRound((now) => now + 1);
            show(next);
        }
    };

    return {
        round,
        canUndo: can.undo,
        canRedo: can.redo,
        latest: () => latest.current,
        apply: (change: (parts: Part[]) => Part[], key = '') => {
            const next = change(latest.current);

            if (next === latest.current) {
                return;
            }

            const now = Date.now();
            if (key === '' || key !== typing.current.key || now - typing.current.at > 1500) {
                past.current = [...past.current.slice(-99), latest.current];
            }

            typing.current = { key, at: now };
            future.current = [];
            show(next);
        },
        undo: () => step(past.current, future.current),
        redo: () => step(future.current, past.current),
    };
}

interface Layout {
    height: number;
    /** Where the email ends on the right, when there's room for the tools next to it. */
    side: number | null;
    boxes: Record<string, Box>;
    /** The columns by their name, such as abc:0. */
    columns: Record<string, Box>;
    /** Where the first part goes. */
    empty: Box | null;
}

const isAddress = /^(https?:\/\/[^/\s]+|\/(?!\/))/;

/** An address that someone is still typing would keep the server from showing the email. */
const readable = (parts: Part[]): Part[] =>
    parts.map((part) => ({
        ...part,
        url: isAddress.test(part.url.trim()) ? part.url : '',
        ...(part.columns ? { columns: part.columns.map(readable) } : {}),
    }));

/** Keeps the email in the frame like the parts, and measures where each of them is. */
function useEmail({ subject, previewText, parts }: { subject: string; previewText: string; parts: Part[] }) {
    const frame = useRef<HTMLIFrameElement>(null);
    const [layout, setLayout] = useState<Layout>({ height: 0, side: null, boxes: {}, columns: {}, empty: null });
    const [problem, setProblem] = useState('');
    const http = useHttp<Record<string, never>, { html: string }>({});
    const asked = useRef(0);
    const body = JSON.stringify({ subject, preview_text: previewText, blocks: readable(parts) });

    const measure = () => {
        const page = frame.current?.contentDocument;

        if (!page?.body) {
            return;
        }

        const boxOf = (element: Element): Box => {
            const { left, top, width, height } = element.getBoundingClientRect();

            return { left, top, width, height };
        };
        const all = (name: string): Record<string, Box> =>
            Object.fromEntries(
                [...page.querySelectorAll(`[data-${name}]`)].map((each) => [
                    each.getAttribute(`data-${name}`),
                    boxOf(each),
                ]),
            );
        const empty = page.querySelector('[data-empty]');
        const boxes = all('block');
        const edge = Math.max(0, ...Object.values(boxes).map(({ left, width }) => left + width));
        const width = page.documentElement.clientWidth;
        const around = frame.current?.parentElement?.parentElement?.clientWidth ?? width;
        const next: Layout = {
            height: Math.ceil(page.body.getBoundingClientRect().height),
            side: (around + width) / 2 - edge >= 48 ? edge + 6 : null,
            boxes,
            columns: all('column'),
            empty: empty && boxOf(empty),
        };

        setLayout((now) => (JSON.stringify(now) === JSON.stringify(next) ? now : next));
    };

    const show = (html: string) => {
        const page = frame.current?.contentDocument;

        if (page?.documentElement) {
            morph(page.documentElement, new DOMParser().parseFromString(html, 'text/html').documentElement);
            measure();
        }
    };

    const load = useRef(() => {});
    load.current = () => {
        const number = ++asked.current;
        http.transform(() => JSON.parse(body) as Record<string, never>);
        void http.post('/admin/marketing/previews', {
            onSuccess: ({ html }) => {
                // A slower answer to an earlier question comes too late.
                if (number === asked.current) {
                    setProblem('');
                    show(html);
                }
            },
            onError: (errors) => setProblem(Object.values(errors).join(' ')),
        });
    };

    useEffect(() => {
        const timer = setTimeout(() => load.current(), 120);

        return () => clearTimeout(timer);
    }, [body]);

    // Pictures and fonts arrive later, and the frame changes with the window. Events of the frame's own
    // page don't reach us in every browser, so look at it a few times a second.
    const look = useRef(measure);
    look.current = measure;
    useEffect(() => {
        const timer = setInterval(() => look.current(), 250);

        return () => clearInterval(timer);
    }, []);

    return { frame, layout, problem };
}

function zonesOf(parts: Part[], { boxes, columns, empty }: Layout): Zone[] {
    const known = (each: Part[]) => each.flatMap(({ id }) => boxes[id] ?? []);
    const own = known(parts);
    const first = own[0];
    const last = own.at(-1);
    const whole =
        first && last
            ? { left: first.left, top: first.top, width: first.width, height: last.top + last.height - first.top }
            : empty;

    return [
        ...(whole ? [{ parent: null, column: 0, box: whole, parts: own }] : []),
        ...parts.flatMap((part) =>
            (part.columns ?? []).flatMap((nested, column) => {
                const box = columns[`${part.id}:${column}`];

                return box ? [{ parent: part.id, column, box, parts: known(nested) }] : [];
            }),
        ),
    ];
}

interface DragOptions {
    canvas: { current: HTMLElement | null };
    zones: () => Zone[];
    onDrop: (kind: BlockKind, id: string | null, to: Place) => void;
}

/** Follows the mouse or a finger from where it grabs something to where it lets go. */
function useDrag(options: DragOptions) {
    const [dragged, setDragged] = useState<Dragged | null>(null);
    const last = useRef(options);
    last.current = options;
    const ended = useRef(0);
    const stop = useRef(() => {});

    useEffect(() => () => stop.current(), []);

    const start = (down: ReactPointerEvent, kind: BlockKind, id: string | null) => {
        if (down.button !== 0) {
            return;
        }

        const from = { x: down.clientX, y: down.clientY };
        const at = { ...from };
        let moving = false;
        let drop: Drop | null = null;
        let frame = 0;

        const look = () => {
            const box = last.current.canvas.current?.getBoundingClientRect();
            drop = box ? dropAt(last.current.zones(), kind, at.x - box.left, at.y - box.top) : null;
            setDragged({ kind, id, ...at, drop });
        };

        // Scrolls when the pointer is near the top or the bottom.
        const scroll = () => {
            const near = 90;
            const by = at.y < near ? at.y - near : Math.max(0, at.y - (window.innerHeight - near));

            if (by !== 0) {
                window.scrollBy(0, by / 5);
                look();
            }
            frame = requestAnimationFrame(scroll);
        };

        const onMove = (event: PointerEvent) => {
            if (event.pointerId !== down.pointerId) {
                return;
            }

            at.x = event.clientX;
            at.y = event.clientY;

            if (!moving && Math.hypot(at.x - from.x, at.y - from.y) > 5) {
                moving = true;
                document.body.style.cursor = 'grabbing';
                document.body.style.userSelect = 'none';
                frame = requestAnimationFrame(scroll);
            }
            if (moving) {
                look();
            }
        };

        const end = (dropped: boolean) => {
            stop.current();

            if (moving) {
                ended.current = Date.now();
                if (dropped && drop) {
                    last.current.onDrop(kind, id, drop.place);
                }
            }
        };

        const onUp = (event: PointerEvent) => event.pointerId === down.pointerId && end(true);
        const onCancel = () => end(false);
        const onKey = (event: globalThis.KeyboardEvent) => event.key === 'Escape' && end(false);

        stop.current();
        stop.current = () => {
            window.removeEventListener('pointermove', onMove);
            window.removeEventListener('pointerup', onUp);
            window.removeEventListener('pointercancel', onCancel);
            window.removeEventListener('keydown', onKey);
            cancelAnimationFrame(frame);
            document.body.style.cursor = '';
            document.body.style.userSelect = '';
            stop.current = () => {};
            setDragged(null);
        };

        window.addEventListener('pointermove', onMove);
        window.addEventListener('pointerup', onUp);
        window.addEventListener('pointercancel', onCancel);
        window.addEventListener('keydown', onKey);
    };

    // Letting go also counts as a click on what is there.
    return { dragged, start, wasDragged: () => Date.now() - ended.current < 100 };
}
