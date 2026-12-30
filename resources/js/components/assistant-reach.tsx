import { useId } from 'react';

const choices = [
    [false, 'Look things up', 'It can read what you can see, and that’s it.'],
    [
        true,
        'Look things up and make changes',
        'It can also do what you can do, such as change a price or refund an order.',
    ],
] as const;

/** What someone lets an AI assistant do. */
export function AssistantReach({
    canChange,
    onChange,
}: {
    canChange: boolean;
    onChange: (canChange: boolean) => void;
}) {
    const name = useId();

    return (
        <fieldset className="grid gap-2">
            <legend className="mb-2 text-sm font-medium">What may it do?</legend>
            {choices.map(([value, label, help]) => (
                <label
                    key={label}
                    className="flex cursor-pointer items-start gap-3 rounded-md border p-3 text-sm has-checked:border-ring has-focus-visible:ring-2 has-focus-visible:ring-ring"
                >
                    <input
                        type="radio"
                        name={name}
                        className="mt-0.5 size-4 shrink-0 accent-primary outline-none"
                        checked={canChange === value}
                        onChange={() => onChange(value)}
                    />
                    <span>
                        <span className="font-medium">{label}</span>
                        <span className="mt-0.5 block text-muted-foreground">{help}</span>
                    </span>
                </label>
            ))}
        </fieldset>
    );
}
