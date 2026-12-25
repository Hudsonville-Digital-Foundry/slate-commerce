import { Star } from 'lucide-react';

import { cn } from '@/lib/utils';

const all = [1, 2, 3, 4, 5];

export function Stars({ rating }: { rating: number }) {
    return (
        <span role="img" aria-label={`${rating} of 5 stars`} className="inline-flex gap-0.5">
            {all.map((star) => (
                <Star
                    key={star}
                    aria-hidden
                    className={cn('size-4', star <= rating ? 'fill-brand-strong text-brand-strong' : 'text-border')}
                />
            ))}
        </span>
    );
}

interface StarFieldProps {
    name: string;
    value: number;
    error?: string;
    onChange: (rating: number) => void;
}

/** Five stars to choose from, which are radio buttons for the keyboard and for screen readers. */
export function StarField({ name, value, error, onChange }: StarFieldProps) {
    return (
        <fieldset className="grid gap-1.5">
            <legend className="mb-1.5 text-sm font-medium">Your rating</legend>
            <div className="flex w-fit">
                {all.map((star) => (
                    <label
                        key={star}
                        className="cursor-pointer rounded p-1 has-focus-visible:ring-[3px] has-focus-visible:ring-ring/50"
                    >
                        <input
                            type="radio"
                            name={name}
                            value={star}
                            checked={star === value}
                            onChange={() => onChange(star)}
                            className="sr-only"
                        />
                        <span className="sr-only">{star === 1 ? '1 star' : `${star} stars`}</span>
                        <Star
                            aria-hidden
                            className={cn(
                                'size-7 transition-colors',
                                star <= value ? 'fill-brand-strong text-brand-strong' : 'text-muted-foreground',
                            )}
                        />
                    </label>
                ))}
            </div>
            {error && (
                <p role="alert" className="text-xs text-destructive">
                    {error}
                </p>
            )}
        </fieldset>
    );
}
