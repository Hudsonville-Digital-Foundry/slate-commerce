import { ArrowDownRight, ArrowRight, ArrowUpRight } from 'lucide-react';
import { type KeyboardEvent, type PointerEvent, useEffect, useRef, useState } from 'react';

import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { decimalsOf } from '@/lib/money';
import { type Answer, type Asked, type Chart, format, formatStep, seriesOf, ticksFor, type Value } from '@/lib/reports';
import { cn } from '@/lib/utils';

const strokes = ['stroke-chart', 'stroke-chart-2', 'stroke-chart-3', 'stroke-chart-4', 'stroke-chart-5'];
const fills = ['bg-chart', 'bg-chart-2', 'bg-chart-3', 'bg-chart-4', 'bg-chart-5'];
// So that the lines can be told apart without their colors...
const dashes = [undefined, '7 5', '1 5', '12 4 1 4', '3 5'];

/** A piece of a line, as the chart draws it. */
function LineSample({ line }: { line: number }) {
    return (
        <svg width={26} height={4} aria-hidden className="shrink-0">
            <path d="M1,2H25" className={cn(lineClass, strokes[line])} strokeWidth={2} strokeDasharray={dashes[line]} />
        </svg>
    );
}

/** Shows an answer, or says why there is none. */
export function AskedChart({ asked, chart, whole }: { asked: Asked; chart: Chart; whole?: boolean }) {
    const { answer, refused, loading } = asked;

    if (refused) {
        return <p className="py-6 text-sm text-muted-foreground">{refused}</p>;
    }
    if (!answer) {
        return (
            <p
                role="status"
                className={cn(
                    'grid place-items-center rounded-md bg-muted text-sm text-muted-foreground',
                    chart === 'number' ? 'h-16' : 'h-56',
                )}
            >
                Working it out
            </p>
        );
    }

    return (
        <div className={cn('transition-opacity', loading && 'opacity-60')}>
            <ReportChart {...{ answer, chart, whole }} />
        </div>
    );
}

export function ReportChart({ answer, chart, whole }: { answer: Answer; chart: Chart; whole?: boolean }) {
    if (chart === 'number') {
        return <Numbers answer={answer} />;
    }
    if (answer.rows.length === 0) {
        return <p className="py-6 text-sm text-muted-foreground">Nothing to show for this period.</p>;
    }
    if (chart === 'table') {
        return <ReportTable answer={answer} className={whole ? undefined : 'max-h-80'} />;
    }

    return chart === 'line' || answer.columns[0]?.step ? (
        <Plot answer={answer} bars={chart === 'bars'} />
    ) : (
        <Bars {...{ answer, whole }} />
    );
}

function Numbers({ answer }: { answer: Answer }) {
    const { columns, rows, before, currency } = answer;
    const compared = !!before?.length;

    return (
        <dl className="flex flex-wrap gap-x-10 gap-y-4">
            {columns.map((column, i) => (
                <div key={i} className="min-w-0">
                    {columns.length > 1 && <dt className="text-sm text-muted-foreground">{column.name}</dt>}
                    <dd
                        className={cn(
                            'font-semibold tracking-tight tabular-nums',
                            format(rows[0]?.[i], column, currency).length > 11 ? 'text-xl leading-9' : 'text-3xl',
                        )}
                    >
                        {format(rows[0]?.[i], column, currency)}
                    </dd>
                    {compared && (
                        <dd className="mt-1 text-xs text-muted-foreground">
                            <Change
                                now={rows[0]?.[i]}
                                then={before?.[0]?.[i]}
                                was={format(before?.[0]?.[i], column, currency)}
                            />
                        </dd>
                    )}
                </div>
            ))}
        </dl>
    );
}

function Change({ now, then, was }: { now?: Value; then?: Value; was: string }) {
    if (typeof now !== 'number' || typeof then !== 'number' || then <= 0) {
        return `${was} the period before`;
    }

    const percent = Math.round(((now - then) / then) * 100);
    const Icon = percent > 0 ? ArrowUpRight : percent < 0 ? ArrowDownRight : ArrowRight;

    return (
        <span className="flex items-center gap-1" title={`${was} the period before`}>
            <Icon className="size-3.5 shrink-0" aria-hidden />
            <span>
                <strong className="font-medium text-foreground">
                    {percent === 0
                        ? 'About the same'
                        : `${Math.abs(percent).toLocaleString()}% ${percent > 0 ? 'up' : 'down'}`}
                </strong>{' '}
                {percent === 0 ? 'as' : 'from'} {was}
            </span>
        </span>
    );
}

/** Bars from left to right, for groups that have a name. */
function Bars({ answer, whole }: { answer: Answer; whole?: boolean }) {
    const { columns, rows, currency, cut } = answer;
    const [group, figure] = [columns[0]!, columns[1]!];
    const amount = (row: Value[]) => (typeof row[1] === 'number' ? row[1] : 0);
    const highest = Math.max(1, ...rows.map(amount));

    return (
        <div className="grid gap-2">
            <ul className={cn('grid gap-2.5', !whole && 'max-h-[27rem] overflow-y-auto pr-1')}>
                {rows.map((row, i) => (
                    <li
                        key={i}
                        className="grid gap-1"
                        title={columns
                            .slice(1)
                            .map((column, j) => `${column.name}: ${format(row[j + 1], column, currency)}`)
                            .join('\n')}
                    >
                        <span className="flex items-baseline justify-between gap-3 text-sm">
                            <span className="min-w-0 truncate">{format(row[0], group, currency)}</span>
                            <span className="shrink-0 font-medium tabular-nums">
                                {format(row[1], figure, currency)}
                            </span>
                        </span>
                        <span aria-hidden className="block h-2 overflow-hidden rounded-r bg-muted">
                            <span
                                className="block h-full rounded-r bg-chart"
                                style={{ width: `${(Math.max(0, amount(row)) / highest) * 100}%` }}
                            />
                        </span>
                    </li>
                ))}
            </ul>
            <p className="text-xs text-muted-foreground">
                {figure.name}
                {cut && `, the first ${rows.length}`}
            </p>
        </div>
    );
}

const height = 220;
const edge = { top: 10, right: 12, bottom: 24, left: 56 };

/** A chart over time, with lines or with columns. */
function Plot({ answer, bars }: { answer: Answer; bars: boolean }) {
    const box = useRef<HTMLDivElement>(null);
    const [width, setWidth] = useState(600);
    const [active, setActive] = useState<number | null>(null);

    useEffect(() => {
        const observer = new ResizeObserver(([entry]) => entry && setWidth(Math.max(240, entry.contentRect.width)));
        observer.observe(box.current!);

        return () => observer.disconnect();
    }, []);

    const { currency, columns } = answer;
    const step = columns[0]!.step ?? 'day';
    const all = seriesOf(answer);
    const names = all.names;
    const series = bars ? all.series.slice(0, 1) : all.series;
    const figure = series[0]!.column;

    // The period before only fits when there is one line...
    const at = columns.indexOf(figure);
    const before =
        series.length === 1 && answer.before?.length
            ? names.map((_, i) => {
                  const value = answer.before?.[i]?.[at];

                  return typeof value === 'number' ? value : null;
              })
            : null;

    const values = [...series.flatMap((line) => line.values), ...(before ?? [])].filter((value) => value !== null);
    const ticks = ticksFor(values, figure.kind === 'money' ? 10 ** decimalsOf(currency) : 1);
    const [lowest, highest] = [ticks[0]!, ticks.at(-1)!];
    const inside = width - edge.left - edge.right;
    const slot = inside / names.length;
    const x = (i: number) =>
        edge.left + (bars ? (i + 0.5) * slot : names.length > 1 ? (i / (names.length - 1)) * inside : inside / 2);
    const y = (value: number) =>
        edge.top + (1 - (value - lowest) / (highest - lowest)) * (height - edge.top - edge.bottom);

    const follow = (event: PointerEvent<HTMLDivElement>) => {
        const left = event.clientX - event.currentTarget.getBoundingClientRect().left - edge.left;
        const i = bars ? Math.floor(left / slot) : Math.round((left / inside) * (names.length - 1));
        setActive(Math.max(0, Math.min(names.length - 1, i)));
    };
    const move = (event: KeyboardEvent) => {
        const by = { ArrowLeft: -1, ArrowRight: 1 }[event.key];

        if (by) {
            event.preventDefault();
            setActive(Math.max(0, Math.min(names.length - 1, (active ?? names.length - 1) + by)));
        }
    };

    const shown = active === null ? null : Math.min(active, names.length - 1);
    const read = shown ?? names.length - 1;
    const spoken = [
        formatStep(names[read]!, step),
        ...series.map(({ name, values, column }) => `${name}: ${format(values[read], column, currency)}`),
    ].join(', ');
    const every = Math.max(
        1,
        Math.ceil(names.length / Math.max(2, Math.floor(inside / (step === 'weekday' ? 40 : 80)))),
    );

    return (
        <div className="grid gap-2">
            {(series.length > 1 || before) && (
                <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
                    {series.map(({ name }, i) => (
                        <li key={name} className="flex items-center gap-1.5">
                            <LineSample line={i} />
                            {name}
                        </li>
                    ))}
                    {before && (
                        <li className="flex items-center gap-1.5">
                            <span
                                aria-hidden
                                className="h-0 w-3.5 border-t-2 border-dashed border-muted-foreground/60"
                            />
                            The period before
                        </li>
                    )}
                </ul>
            )}
            <div
                ref={box}
                role="slider"
                tabIndex={0}
                aria-label={`${series.map(({ name }) => name).join(', ')}. Use the arrow keys to read each point.`}
                aria-valuemin={0}
                aria-valuemax={names.length - 1}
                aria-valuenow={read}
                aria-valuetext={spoken}
                className="relative touch-pan-y rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
                style={{ height }}
                onPointerMove={follow}
                onPointerLeave={() => setActive(null)}
                onKeyDown={move}
                onBlur={() => setActive(null)}
            >
                <svg width={width} height={height} aria-hidden className="absolute inset-0 text-muted-foreground">
                    {ticks.map((tick) => (
                        <g key={tick}>
                            <line
                                x1={edge.left}
                                x2={width - edge.right}
                                y1={y(tick)}
                                y2={y(tick)}
                                className="stroke-border"
                            />
                            <text
                                x={edge.left - 8}
                                y={y(tick)}
                                dy="0.32em"
                                textAnchor="end"
                                className="fill-current text-[11px] tabular-nums"
                            >
                                {format(tick, figure, currency, true)}
                            </text>
                        </g>
                    ))}
                    {names.map(
                        (name, i) =>
                            (names.length - 1 - i) % every === 0 && (
                                <text
                                    key={name}
                                    x={x(i)}
                                    y={height - 6}
                                    textAnchor={!bars && i === names.length - 1 && names.length > 1 ? 'end' : 'middle'}
                                    className="fill-current text-[11px]"
                                >
                                    {formatStep(name, step, true)}
                                </text>
                            ),
                    )}
                    {before && (
                        <path
                            d={trace(before, x, y)}
                            className={cn(lineClass, 'stroke-muted-foreground/60')}
                            strokeDasharray="5 4"
                            strokeWidth={1.5}
                        />
                    )}
                    {bars
                        ? series[0]!.values.map((value, i) =>
                              value ? (
                                  <path
                                      key={names[i]}
                                      d={column(x(i), y(0), y(value), Math.max(1, Math.min(24, slot - 2)))}
                                      className={cn('fill-chart', shown !== null && shown !== i && 'opacity-60')}
                                  />
                              ) : null,
                          )
                        : series.map(({ name, values }, i) => (
                              <path
                                  key={name}
                                  d={trace(values, x, y)}
                                  className={cn(lineClass, strokes[i])}
                                  strokeWidth={2}
                                  strokeDasharray={dashes[i]}
                              />
                          ))}
                </svg>
                {shown !== null && (
                    <>
                        {!bars && (
                            <span
                                aria-hidden
                                className="pointer-events-none absolute w-px bg-muted-foreground/50"
                                style={{ left: x(shown), top: edge.top, bottom: edge.bottom }}
                            />
                        )}
                        {!bars &&
                            series.map(
                                ({ name, values }, i) =>
                                    typeof values[shown] === 'number' && (
                                        <span
                                            key={name}
                                            aria-hidden
                                            className={cn(
                                                'pointer-events-none absolute size-2.5 -translate-1/2 rounded-full border-2 border-card',
                                                fills[i],
                                            )}
                                            style={{ left: x(shown), top: y(values[shown]) }}
                                        />
                                    ),
                            )}
                        <div
                            aria-hidden
                            className="pointer-events-none absolute top-0 z-10 grid gap-1 rounded-md border bg-popover px-2.5 py-1.5 text-xs whitespace-nowrap text-popover-foreground shadow-sm"
                            style={x(shown) > width / 2 ? { right: width - x(shown) + 10 } : { left: x(shown) + 10 }}
                        >
                            <span className="text-muted-foreground">{formatStep(names[shown]!, step)}</span>
                            {series.map(({ name, values, column }, i) => (
                                <span key={name} className="flex items-center gap-1.5">
                                    <LineSample line={i} />
                                    <strong className="font-semibold tabular-nums">
                                        {format(values[shown], column, currency)}
                                    </strong>
                                    {name}
                                </span>
                            ))}
                            {before && (
                                <span className="flex items-center gap-1.5 text-muted-foreground">
                                    <span className="w-3 border-t-2 border-dashed border-muted-foreground/60" />
                                    <span className="tabular-nums">{format(before[shown], figure, currency)}</span> the
                                    period before
                                </span>
                            )}
                        </div>
                    </>
                )}
            </div>
        </div>
    );
}

const lineClass = 'fill-none [stroke-linecap:round] [stroke-linejoin:round]';

function trace(values: (number | null)[], x: (i: number) => number, y: (value: number) => number): string {
    let pen = 'M';

    return values
        .map((value, i) => {
            if (value === null) {
                pen = 'M';

                return '';
            }

            const alone = pen === 'M' && typeof values[i + 1] !== 'number';
            const point = `${pen}${x(i).toFixed(1)},${y(value).toFixed(1)}${alone ? 'h0.01' : ''}`;
            pen = 'L';

            return point;
        })
        .join('');
}

/** A column with round corners where the value is. */
function column(center: number, base: number, end: number, wide: number): string {
    const [left, right] = [center - wide / 2, center + wide / 2];
    const down = end > base;
    const round = Math.min(4, wide / 2, Math.abs(end - base));
    const near = down ? end - round : end + round;

    return `M${left},${base}V${near}Q${left},${end} ${left + round},${end}H${right - round}Q${right},${end} ${right},${near}V${base}Z`;
}

const numeric = ['number', 'money', 'percent'];

export function ReportTable({ answer, className }: { answer: Answer; className?: string }) {
    const { columns, rows, currency, cut } = answer;
    const grouped = columns.some(({ group }) => group);
    const total = (i: number) => rows.reduce((sum, row) => sum + (typeof row[i] === 'number' ? row[i] : 0), 0);

    return (
        <div className="grid gap-2">
            <div className={cn('overflow-auto', className)}>
                <Table scroll>
                    <TableHeader>
                        <TableRow>
                            {columns.map((column, i) => (
                                <TableHead key={i} className={cn(numeric.includes(column.kind) && 'text-right')}>
                                    {column.name}
                                </TableHead>
                            ))}
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {rows.map((row, i) => (
                            <TableRow key={i}>
                                {columns.map((column, j) => (
                                    <TableCell
                                        key={j}
                                        className={cn(
                                            'max-w-80 truncate',
                                            numeric.includes(column.kind) && 'text-right tabular-nums',
                                            column.group && row[j] === null && 'text-muted-foreground',
                                        )}
                                        title={typeof row[j] === 'string' && !column.step ? row[j] : undefined}
                                    >
                                        {format(row[j], column, currency)}
                                    </TableCell>
                                ))}
                            </TableRow>
                        ))}
                    </TableBody>
                    {grouped && !cut && rows.length > 1 && columns.some(({ adds }) => adds) && (
                        <TableFooter>
                            <TableRow>
                                {columns.map((column, i) => (
                                    <TableCell
                                        key={i}
                                        className={cn(numeric.includes(column.kind) && 'text-right tabular-nums')}
                                    >
                                        {i === 0 ? 'Total' : column.adds ? format(total(i), column, currency) : ''}
                                    </TableCell>
                                ))}
                            </TableRow>
                        </TableFooter>
                    )}
                </Table>
            </div>
            {cut && (
                <p className="text-xs text-muted-foreground">
                    These are the first {rows.length.toLocaleString()}. Download the report to get all of them.
                </p>
            )}
        </div>
    );
}
