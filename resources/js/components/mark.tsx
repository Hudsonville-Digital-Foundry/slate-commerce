import { cn } from '@/lib/utils';

/** Slate's logo: three layers of slate. */
export function Mark({ className }: { className?: string }) {
    return (
        <svg viewBox="0 0 32 32" aria-hidden className={cn('size-7 shrink-0', className)}>
            <rect width="32" height="32" rx="7" fill="#34474f" />
            <path d="M13 9.5h12M7 22.5h12" stroke="#fff" strokeWidth="4" strokeLinecap="round" />
            <path d="M10 16h12" stroke="#c8d96f" strokeWidth="4" strokeLinecap="round" />
        </svg>
    );
}

export function PoweredBy({ className }: { className?: string }) {
    return (
        <p className={cn('flex items-center justify-center gap-1.5 text-xs text-muted-foreground', className)}>
            <Mark className="size-4" />
            Runs on Slate
        </p>
    );
}
