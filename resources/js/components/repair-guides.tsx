import { Link } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { duration, type Guide, type Lesson, titleOf } from '@/lib/guides';

/** What was written down after earlier repairs. */
export function Lessons({ lessons }: { lessons: Lesson[] }) {
    return (
        <ul className="grid gap-3 text-sm">
            {lessons.map((lesson) => (
                <li key={lesson.id} className="min-w-0">
                    <Link
                        href={`/admin/repairs/${lesson.id}`}
                        className="font-medium underline-offset-4 hover:underline"
                    >
                        {lesson.number}, {lesson.device}
                    </Link>
                    <p className="break-words whitespace-pre-line text-muted-foreground">
                        {lesson.findings || lesson.problem}
                    </p>
                </li>
            ))}
        </ul>
    );
}

interface Matches {
    guides: Guide[];
    lessons: Lesson[];
}

interface HelpProps {
    device: string;
    problem: string;
    /** The repair that is open, or 0 for a new one. */
    repairId: number;
    /** The guides that were used for it. */
    used: { id: number; title: string }[];
    /** Left out when the repair can't change anymore. */
    onUse?: (guide: Guide) => void;
}

/** The guides and earlier repairs that fit what staff write down. */
export function RepairHelp({ device, problem, repairId, used, onUse }: HelpProps) {
    const [{ guides, lessons }, setMatches] = useState<Matches>({ guides: [], lessons: [] });

    useEffect(() => {
        const request = new AbortController();
        const query = new URLSearchParams({ device, problem, repair: String(repairId) });

        // Someone is still typing...
        const timer = setTimeout(() => {
            fetch(`/admin/guides/matches?${query}`, {
                headers: { Accept: 'application/json' },
                signal: request.signal,
            })
                .then((response) => (response.ok ? (response.json() as Promise<Matches>) : null))
                .then((found) => found && setMatches(found))
                // Without help, the repair can still be written down...
                .catch(() => undefined);
        }, 400);

        return () => {
            clearTimeout(timer);
            request.abort();
        };
    }, [device, problem, repairId]);

    const others = guides.filter((guide) => !used.some(({ id }) => id === guide.id));

    if (used.length + others.length + lessons.length === 0) {
        return null;
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>What you know about this</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-5 text-sm">
                {used.length + others.length > 0 && (
                    <ul className="grid gap-3">
                        {used.map(({ id, title }) => (
                            <li key={id}>
                                <GuideLink id={id} title={title} />
                                <p className="text-muted-foreground">Used for this repair</p>
                            </li>
                        ))}
                        {others.map((guide) => (
                            <li key={guide.id} className="flex items-start justify-between gap-3">
                                <div className="min-w-0">
                                    <GuideLink id={guide.id} title={titleOf(guide)} />
                                    <p className="text-muted-foreground">
                                        {[
                                            guide.device,
                                            guide.labor_minutes > 0 && duration(guide.labor_minutes),
                                            guide.parts?.length === 1 && '1 part',
                                            (guide.parts?.length ?? 0) > 1 && `${guide.parts?.length} parts`,
                                        ]
                                            .filter(Boolean)
                                            .join(', ')}
                                    </p>
                                </div>
                                {onUse && (
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        aria-label={`Use ${titleOf(guide)}`}
                                        onClick={() => onUse(guide)}
                                    >
                                        Use
                                    </Button>
                                )}
                            </li>
                        ))}
                    </ul>
                )}
                {lessons.length > 0 && (
                    <div className="grid gap-3">
                        <h3 className="font-medium">From earlier repairs</h3>
                        <Lessons lessons={lessons} />
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

/** Opens next to the repair, which may not be saved yet. */
function GuideLink({ id, title }: { id: number; title: string }) {
    return (
        <a
            href={`/admin/guides/${id}`}
            target="_blank"
            rel="noreferrer"
            className="font-medium underline underline-offset-4"
        >
            {title}
        </a>
    );
}
