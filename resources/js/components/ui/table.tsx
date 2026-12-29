import * as React from 'react';
import { cn } from '@/lib/utils';

/**
 * On a phone, each row becomes an entry of a list, with the names of its columns next to what is in them.
 * resources/css/app.css has the looks. A table that only makes sense as a grid can scroll sideways instead.
 */
function Table({ className, scroll = false, ...props }: React.ComponentProps<'table'> & { scroll?: boolean }) {
    const table = React.useRef<HTMLTableElement>(null);

    React.useLayoutEffect(() => {
        if (table.current && !scroll) {
            nameCells(table.current);
        }
    });

    return (
        <div data-slot="table-container" className="relative w-full overflow-x-auto">
            <table
                ref={table}
                // Browsers forget that this is a table once its rows look like a list.
                role="table"
                data-slot="table"
                data-list={!scroll || undefined}
                className={cn('w-full caption-bottom text-sm', className)}
                {...props}
            />
        </div>
    );
}

/** Tells each cell which column it's in, because a phone doesn't show the row that says so. */
function nameCells(table: HTMLTableElement) {
    const heads = [...(table.tHead?.rows[0]?.cells ?? [])];

    for (const row of [...table.tBodies].flatMap((body) => [...body.rows])) {
        let titled = false;

        for (const [index, cell] of [...row.cells].entries()) {
            const part = partOf(cell, heads[index], titled);

            titled ||= part === 'title';
            cell.dataset.part = part;

            if (part === 'detail') {
                cell.dataset.label = heads[index]?.textContent ?? '';
            }
        }
    }
}

function partOf(cell: HTMLTableCellElement, head: HTMLTableCellElement | undefined, titled: boolean) {
    if (cell.colSpan > 1) {
        return 'wide';
    }
    if (head?.querySelector('.sr-only')) {
        return 'actions';
    }
    if (!titled && cell.firstElementChild?.matches('[role=checkbox]')) {
        return 'tick';
    }

    return titled || cell.dataset.phone === 'hidden' ? 'detail' : 'title';
}

function TableHeader({ className, ...props }: React.ComponentProps<'thead'>) {
    return <thead role="rowgroup" data-slot="table-header" className={cn('[&_tr]:border-b', className)} {...props} />;
}

function TableBody({ className, ...props }: React.ComponentProps<'tbody'>) {
    return (
        <tbody
            role="rowgroup"
            data-slot="table-body"
            className={cn('[&_tr:last-child]:border-0', className)}
            {...props}
        />
    );
}

function TableFooter({ className, ...props }: React.ComponentProps<'tfoot'>) {
    return (
        <tfoot
            role="rowgroup"
            data-slot="table-footer"
            className={cn('border-t bg-muted/50 font-medium [&>tr]:last:border-b-0', className)}
            {...props}
        />
    );
}

function TableRow({ className, ...props }: React.ComponentProps<'tr'>) {
    return (
        <tr
            role="row"
            data-slot="table-row"
            className={cn(
                'border-b transition-colors hover:bg-muted/50 has-aria-expanded:bg-muted/50 data-[state=selected]:bg-muted',
                className,
            )}
            {...props}
        />
    );
}

function TableHead({ className, ...props }: React.ComponentProps<'th'>) {
    return (
        <th
            role="columnheader"
            data-slot="table-head"
            className={cn(
                'h-10 px-3 text-left align-middle text-xs font-medium whitespace-nowrap text-muted-foreground [&:has([role=checkbox])]:pr-0 [&>[role=checkbox]]:translate-y-[2px]',
                className,
            )}
            {...props}
        />
    );
}

interface CellProps extends React.ComponentProps<'td'> {
    /** Where it goes on a phone: across from the title, on a line of its own, without its column's name, or nowhere. */
    phone?: 'corner' | 'line' | 'plain' | 'hidden';
}

function TableCell({ className, phone, ...props }: CellProps) {
    return (
        <td
            role="cell"
            data-phone={phone}
            data-slot="table-cell"
            className={cn(
                'px-3 py-2.5 align-middle whitespace-nowrap [&:has([role=checkbox])]:pr-0 [&>[role=checkbox]]:translate-y-[2px]',
                className,
            )}
            {...props}
        />
    );
}

function TableCaption({ className, ...props }: React.ComponentProps<'caption'>) {
    return (
        <caption data-slot="table-caption" className={cn('mt-4 text-sm text-muted-foreground', className)} {...props} />
    );
}

export { Table, TableHeader, TableBody, TableFooter, TableHead, TableRow, TableCell, TableCaption };
