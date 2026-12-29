import { Link, router, usePage } from '@inertiajs/react';
import { Check } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { isOpen, setupPath, type SetupStep, words } from '@/lib/setup';
import { cn } from '@/lib/utils';

/** What the store still needs before it can open. It stays at the top of Home until nothing is left. */
export function Readiness({ steps, sells }: { steps: SetupStep[]; sells: boolean }) {
    const { store, stores = [] } = usePage().props;
    const name = stores.length > 1 ? store.name : 'your store';
    const left = steps.filter(isOpen).length;
    const done = steps.length - left;

    if (left === 0) {
        return null;
    }

    const next = steps.find((step) => isOpen(step) && step.mine);

    return (
        <Card id="readiness" className="border-brand-strong/50 shadow-md">
            <CardHeader className="max-sm:has-data-[slot=card-action]:grid-cols-1">
                <CardTitle className="text-lg">
                    <h2>{sells ? `Finish setting up ${name}` : `Get ${name} ready to open`}</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    {done} of {steps.length} done.{' '}
                    {left === 1 ? 'One more to go.' : 'You can do these in any order, and stop whenever you like.'}
                </p>
                {next && (
                    <CardAction className="max-sm:col-start-1 max-sm:row-span-1 max-sm:row-start-auto max-sm:justify-self-start">
                        <Button asChild>
                            <Link href={setupPath}>
                                {done === 0 ? 'Walk me through it' : 'Pick up where I left off'}
                            </Link>
                        </Button>
                    </CardAction>
                )}
                <SetupProgress done={done} total={steps.length} />
            </CardHeader>
            <CardContent>
                <ol className="grid gap-1">
                    {steps.map((step, index) => (
                        <Item key={step.id} step={step} number={index + 1} next={step === next} />
                    ))}
                </ol>
            </CardContent>
        </Card>
    );
}

function Item({ step, number, next }: { step: SetupStep; number: number; next: boolean }) {
    const { title, about } = words[step.id];
    const open = isOpen(step);

    return (
        <li className={cn('flex items-center gap-3 rounded-lg px-3 py-2 max-sm:px-2', next && 'bg-accent/60')}>
            <StepMark open={open} number={number} />
            <div className="min-w-0 flex-1 text-sm">
                <p className={cn('font-medium', !open && 'text-muted-foreground')}>
                    {title}
                    {!open && <span className="sr-only">, done</span>}
                </p>
                {next && <p className="mt-0.5 text-muted-foreground">{about}</p>}
            </div>
            {open && step.mine && (
                <Button asChild size="sm" variant="outline">
                    <Link href={`${setupPath}/${step.id}`} aria-label={`Open: ${title}`}>
                        Open
                    </Link>
                </Button>
            )}
            {open && !step.mine && <span className="text-sm text-muted-foreground">An owner does this</span>}
            {!step.done && step.waived && step.mine && (
                <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    aria-label={`Put back on the list: ${title}`}
                    onClick={() => router.delete(`${setupPath}/${step.id}/waiver`, { preserveScroll: true })}
                >
                    Put back
                </Button>
            )}
        </li>
    );
}

export function StepMark({ open, number }: { open: boolean; number: number }) {
    return (
        <span
            className={cn(
                'grid size-6 shrink-0 place-items-center rounded-full border text-xs font-medium',
                open ? 'border-input text-muted-foreground' : 'border-transparent bg-brand-strong text-background',
            )}
        >
            {open ? number : <Check className="size-3.5" aria-hidden />}
        </span>
    );
}

export function SetupProgress({ done, total }: { done: number; total: number }) {
    return (
        <div
            role="progressbar"
            aria-label="Setup progress"
            aria-valuemin={0}
            aria-valuemax={total}
            aria-valuenow={done}
            className="col-span-full mt-1 h-1.5 overflow-hidden rounded-full bg-muted"
        >
            <div
                className="h-full rounded-full bg-brand-strong transition-[width]"
                style={{ width: `${(done / total) * 100}%` }}
            />
        </div>
    );
}
