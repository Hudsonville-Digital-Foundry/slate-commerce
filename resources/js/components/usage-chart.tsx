import { type KeyboardEvent, type PointerEvent, useState } from 'react';

export interface UsagePoint {
    at: string;
    /** The share that was used, from 0 to 1. */
    value: number | null;
}

interface Props {
    label: string;
    points: UsagePoint[];
    /** The end of the time axis, and how many seconds before it the axis starts. */
    until: string;
    reach: number;
    /** The seconds that each point covers. A longer gap breaks the line. */
    step: number;
}

const width = 320;
const height = 96;

const percent = (value: number) => `${Math.round(value * 100)}%`;

/** A line of how much was used over time, always on a scale from 0 to 100%. */
export function UsageChart({ label, points, until, reach, step }: Props) {
    const [active, setActive] = useState<number | null>(null);
    const end = new Date(until).getTime();
    const start = end - reach * 1000;

    const marks = points.flatMap(({ at, value }) => {
        const time = new Date(at).getTime();

        return value === null
            ? []
            : [
                  {
                      time,
                      value,
                      x: Math.max(0, ((time - start) / (end - start)) * width),
                      y: height - Math.min(value, 1) * height,
                  },
              ];
    });

    const lines: (typeof marks)[] = [];
    for (const [i, mark] of marks.entries()) {
        const before = marks[i - 1];

        if (before && mark.time - before.time <= step * 1500) {
            lines.at(-1)?.push(mark);
        } else {
            lines.push([mark]);
        }
    }

    const shown = active === null ? undefined : marks[Math.min(active, marks.length - 1)];

    const format = (time: number) =>
        new Date(time).toLocaleString(undefined, {
            ...(reach > 86400 && { weekday: 'short' }),
            hour: 'numeric',
            minute: '2-digit',
        });

    const follow = (event: PointerEvent<HTMLDivElement>) => {
        const box = event.currentTarget.getBoundingClientRect();
        const x = ((event.clientX - box.left) / box.width) * width;
        let nearest = 0;

        for (const [i, mark] of marks.entries()) {
            if (Math.abs(mark.x - x) < Math.abs((marks[nearest]?.x ?? 0) - x)) {
                nearest = i;
            }
        }

        setActive(nearest);
    };

    const move = (event: KeyboardEvent) => {
        const by = { ArrowLeft: -1, ArrowRight: 1 }[event.key];

        if (by) {
            event.preventDefault();
            setActive(Math.max(0, Math.min(marks.length - 1, (active ?? marks.length - 1) + by)));
        }
    };

    if (marks.length === 0) {
        return <p className="grid h-24 place-items-center text-sm text-muted-foreground">No measurements yet</p>;
    }

    const peak = Math.max(...marks.map(({ value }) => value));

    return (
        <div>
            <div className="flex gap-2">
                <div
                    role="slider"
                    tabIndex={0}
                    aria-label={`${label}, at most ${percent(peak)}. Use the arrow keys to read each moment.`}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={Math.round((shown ?? marks.at(-1))!.value * 100)}
                    aria-valuetext={`${percent((shown ?? marks.at(-1))!.value)} at ${format((shown ?? marks.at(-1))!.time)}`}
                    className="relative h-24 min-w-0 flex-1 touch-pan-y rounded-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                    onPointerMove={follow}
                    onPointerLeave={() => setActive(null)}
                    onKeyDown={move}
                    onFocus={() => setActive(marks.length - 1)}
                    onBlur={() => setActive(null)}
                >
                    <svg
                        viewBox={`0 0 ${width} ${height}`}
                        preserveAspectRatio="none"
                        className="size-full overflow-visible"
                        aria-hidden
                    >
                        {[0, 0.5, 1].map((share) => (
                            <line
                                key={share}
                                x1={0}
                                x2={width}
                                y1={share * height}
                                y2={share * height}
                                className="stroke-border"
                                vectorEffect="non-scaling-stroke"
                            />
                        ))}
                        {lines.map((line) => {
                            const path = line.map(({ x, y }) => `${x},${y}`).join(' L');
                            const [first, last] = [line[0]!, line.at(-1)!];

                            return (
                                <g key={first.time}>
                                    <path
                                        d={`M${first.x},${height} L${path} L${last.x},${height}Z`}
                                        className="fill-chart/10"
                                    />
                                    <path
                                        // A line of one point would not show, so it becomes a dot...
                                        d={line.length > 1 ? `M${path}` : `M${path} h0.01`}
                                        className="fill-none stroke-chart"
                                        strokeWidth={line.length > 1 ? 2 : 6}
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                        vectorEffect="non-scaling-stroke"
                                    />
                                </g>
                            );
                        })}
                    </svg>
                    {shown && (
                        <>
                            <span
                                aria-hidden
                                className="pointer-events-none absolute inset-y-0 w-px bg-muted-foreground/50"
                                style={{ left: `${(shown.x / width) * 100}%` }}
                            />
                            <span
                                aria-hidden
                                className="pointer-events-none absolute size-2.5 -translate-1/2 rounded-full border-2 border-card bg-chart"
                                style={{ left: `${(shown.x / width) * 100}%`, top: `${(shown.y / height) * 100}%` }}
                            />
                            <span
                                aria-hidden
                                className="pointer-events-none absolute -top-2 z-10 rounded-md border bg-popover px-2 py-1 text-xs whitespace-nowrap text-popover-foreground shadow-sm"
                                style={{
                                    left: `${(shown.x / width) * 100}%`,
                                    transform: `translate(-${(shown.x / width) * 100}%, -100%)`,
                                }}
                            >
                                <strong className="font-semibold tabular-nums">{percent(shown.value)}</strong>{' '}
                                <span className="text-muted-foreground">{format(shown.time)}</span>
                            </span>
                        </>
                    )}
                </div>
                <div
                    aria-hidden
                    className="-my-2 flex w-8 flex-col justify-between text-xs text-muted-foreground tabular-nums"
                >
                    <span>100%</span>
                    <span>50%</span>
                    <span>0%</span>
                </div>
            </div>
            <div aria-hidden className="mt-2 flex justify-between pr-10 text-xs text-muted-foreground">
                <span>{format(start)}</span>
                <span>Now</span>
            </div>
        </div>
    );
}
