export interface PaymentOption {
    id: string;
    label: string;
}

interface PaymentChoiceProps {
    payments: PaymentOption[];
    value: string;
    onChange: (id: string) => void;
}

/** Lets someone choose how to pay when there is more than one way. */
export function PaymentChoice({ payments, value, onChange }: PaymentChoiceProps) {
    if (payments.length < 2) {
        return null;
    }

    return (
        <fieldset className="grid gap-2">
            <legend className="mb-3 text-base font-semibold">Payment</legend>
            {payments.map((payment) => (
                <label
                    key={payment.id}
                    className="flex cursor-pointer items-center gap-3 rounded-md border p-3 hover:bg-muted/50 has-checked:border-brand-strong has-checked:bg-accent/50 has-focus-visible:ring-[3px] has-focus-visible:ring-ring/50"
                >
                    <input
                        type="radio"
                        name="provider"
                        checked={payment.id === value}
                        onChange={() => onChange(payment.id)}
                        className="accent-brand-strong outline-none"
                    />
                    {payment.label}
                </label>
            ))}
        </fieldset>
    );
}
