import { usePage } from '@inertiajs/react';
import { Check } from 'lucide-react';

import { PageHeader } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { nextLesson, start } from '@/lib/practice/guide';
import { lessonsFor } from '@/lib/practice/lessons';
import { cn } from '@/lib/utils';

export default function Practice() {
    const page = usePage();
    const { tour, desks = [] } = page.props;
    const can = useCan();
    const { done, current } = tour ?? { done: [] as string[], current: '' };
    const next = nextLesson(page, { done, current });

    return (
        <>
            <PageHeader
                title="Tour and practice"
                description="Learn your way around in a make-believe store. Its orders and customers aren't real, so you can't break anything."
            />
            <Card className="max-w-3xl">
                <CardContent>
                    <ol className="grid gap-1">
                        {lessonsFor({ can, desks }).map(({ id, title, about, minutes }, index) => {
                            const finished = done.includes(id);

                            return (
                                <li
                                    key={id}
                                    className={cn(
                                        'flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg px-3 py-2.5',
                                        id === next?.id && 'bg-accent/60',
                                    )}
                                >
                                    <span
                                        className={cn(
                                            'grid size-6 shrink-0 place-items-center rounded-full border text-xs font-medium',
                                            finished
                                                ? 'border-transparent bg-brand-strong text-background'
                                                : 'border-input text-muted-foreground',
                                        )}
                                    >
                                        {finished ? <Check className="size-3.5" aria-hidden /> : index + 1}
                                    </span>
                                    <div className="min-w-0 flex-1 basis-56 text-sm">
                                        <h2 className="font-medium">
                                            {title}
                                            {finished && <span className="sr-only"> (done)</span>}
                                        </h2>
                                        <p className="text-muted-foreground">
                                            {about} About {minutes} minutes.
                                        </p>
                                    </div>
                                    <Button
                                        size="sm"
                                        variant={id === next?.id ? 'default' : 'outline'}
                                        aria-label={`${labelOf(finished, id === current)}: ${title}`}
                                        onClick={() => start(id, page)}
                                    >
                                        {labelOf(finished, id === current)}
                                    </Button>
                                </li>
                            );
                        })}
                    </ol>
                </CardContent>
            </Card>
        </>
    );
}

function labelOf(finished: boolean, current: boolean) {
    if (current) {
        return 'Go on';
    }

    return finished ? 'Do it again' : 'Start';
}
