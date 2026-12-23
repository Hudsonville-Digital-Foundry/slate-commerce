import type { Property } from '@/types';

/** What a shopper asked for on a line, such as a name to engrave. */
export function Properties({ of: properties }: { of: Property[] }) {
    return properties.map((property, index) => (
        <p key={index} className="break-words text-muted-foreground">
            {property.name}: {property.value}
        </p>
    ));
}
