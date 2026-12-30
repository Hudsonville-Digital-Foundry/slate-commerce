import type { BundleContent, Property } from '@/types';

/** What a shopper asked for on a line, such as a name to engrave. */
export function Properties({ of: properties }: { of: Property[] }) {
    return properties.map((property, index) => (
        <p key={index} className="break-words text-muted-foreground">
            {property.name}: {property.value}
        </p>
    ));
}

/** Which of the units on a line aren't in stock, and take longer. */
export function Made({ of: made, quantity }: { of?: number; quantity: number }) {
    if (!made) {
        return null;
    }

    return (
        <p className="text-muted-foreground">
            {made >= quantity ? 'Made to order' : `${quantity - made} in stock, ${made} made to order`}
        </p>
    );
}

/** What is in a bundle on a line. The numbers are for one bundle. */
export function Contents({ of: contents, quantity }: { of?: BundleContent[]; quantity: number }) {
    if (!contents?.length) {
        return null;
    }

    return (
        <div className="text-muted-foreground">
            {quantity > 1 && <p>In each one:</p>}
            <ul>
                {contents.map((item) => (
                    <li key={item.variant_id} className="break-words">
                        {item.quantity} × {[item.title, item.variant_title].filter(Boolean).join(', ')}
                    </li>
                ))}
            </ul>
        </div>
    );
}
