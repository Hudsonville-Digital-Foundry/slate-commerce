import { X } from 'lucide-react';

import { MoneyField } from '@/components/field';
import { Finder } from '@/components/lookups';
import { type Goods, goodsKey, kinds, type Limits, nameOf } from '@/lib/goods';
import { useMoney } from '@/lib/money';

interface Found {
    id: number;
    kind: Goods['kind'];
    goods_id: number;
    name: string;
}

interface GoodsFieldProps {
    goods: Goods[];
    error?: string;
    help: string;
    onChange: (goods: Goods[]) => void;
}

/** Picks products, tags, and collections. */
function GoodsField({ goods, error, help, onChange }: GoodsFieldProps) {
    const add = ({ kind, goods_id: id, name }: Found) => {
        const added: Goods = kind === 'tag' ? { kind, tag: name, name } : { kind, id, name };

        if (!goods.some((each) => goodsKey(each) === goodsKey(added))) {
            onChange([...goods, added]);
        }
    };

    return (
        <fieldset className="grid min-w-0 gap-2 text-sm">
            <legend className="mb-2 font-medium">What it’s for</legend>
            {goods.length > 0 && (
                <ul className="flex flex-wrap gap-2">
                    {goods.map((each) => (
                        <li
                            key={goodsKey(each)}
                            className="flex max-w-full items-center gap-1 rounded-md border bg-muted/50 py-1 pr-1 pl-2.5"
                        >
                            <span className="min-w-0 break-words">
                                <span className="text-muted-foreground">{kinds[each.kind]}</span> {nameOf(each)}
                            </span>
                            <button
                                type="button"
                                aria-label={`Remove ${nameOf(each)}`}
                                className="rounded p-1.5 outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
                                onClick={() => onChange(goods.filter((other) => other !== each))}
                            >
                                <X className="size-3.5" aria-hidden />
                            </button>
                        </li>
                    ))}
                </ul>
            )}
            <Finder<Found>
                path="/admin/lookups/goods"
                label="Product, tag, or collection"
                nothing="Nothing matches."
                onChoose={add}
                describe={({ kind, name }) => (
                    <>
                        <span className="min-w-0 break-words">{name}</span>
                        <span className="text-muted-foreground">{kinds[kind]}</span>
                    </>
                )}
            />
            {error ? (
                <p role="alert" className="text-destructive">
                    {error}
                </p>
            ) : (
                <p className="text-xs text-muted-foreground">{help}</p>
            )}
        </fieldset>
    );
}

interface LimitFieldsProps {
    limits: Limits;
    errors: Record<string, string | undefined>;
    /** Whether there is a point in a limit on what comes off in all. */
    capped: boolean;
    help?: string;
    onChange: (changed: Partial<Limits>) => void;
}

/** What a discount or a reward is good for. */
export function LimitFields({
    limits,
    errors,
    capped,
    help = 'Leave this empty if it’s good for everything you sell.',
    onChange,
}: LimitFieldsProps) {
    const { currency } = useMoney();

    return (
        <>
            <GoodsField
                goods={limits.applies_to}
                error={errors.applies_to}
                help={help}
                onChange={(goods) => onChange({ applies_to: goods })}
            />
            <MoneyField
                optional
                label="Highest price of an item"
                help="Items that cost more don’t count. Leave it empty for no limit."
                currency={currency}
                value={limits.highest_price || null}
                error={errors.highest_price}
                onChange={(price) => onChange({ highest_price: price ?? 0 })}
            />
            {capped && (
                <MoneyField
                    optional
                    label="Most it takes off"
                    help="Leave it empty for no limit."
                    currency={currency}
                    value={limits.most_off || null}
                    error={errors.most_off}
                    onChange={(amount) => onChange({ most_off: amount ?? 0 })}
                />
            )}
        </>
    );
}
