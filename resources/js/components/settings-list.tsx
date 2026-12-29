import type { ReactNode } from 'react';

import { Confirm, EditDialog } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

type FormSlot = (close: () => void) => ReactNode;

/** A list of settings, such as delivery rates, that open in a dialog. */
export function Section({
    title,
    help,
    top,
    add,
    children,
}: {
    title: string;
    help: string;
    /** Goes above the list. */
    top?: ReactNode;
    add: FormSlot;
    children: ReactNode[];
}) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{title}</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">{help}</p>
            </CardHeader>
            <CardContent className="grid gap-4">
                {top}
                {children.length > 0 && <ul className="divide-y text-sm">{children}</ul>}
                <EditDialog
                    title={`Add to ${title.toLowerCase()}`}
                    trigger={
                        <Button variant="outline" size="sm" className="w-fit">
                            Add
                        </Button>
                    }
                >
                    {add}
                </EditDialog>
            </CardContent>
        </Card>
    );
}

interface RowProps {
    path: string;
    name: string;
    detail: (string | false | null)[];
    edit: FormSlot;
}

export function Row({ path, name, detail, edit }: RowProps) {
    return (
        <li className="flex items-center justify-between gap-4 py-2">
            <div>
                <p className="font-medium">{name}</p>
                <p className="text-muted-foreground">{detail.filter(Boolean).join(', ')}</p>
            </div>
            <div className="flex">
                <EditDialog
                    title={name}
                    trigger={
                        <Button variant="ghost" size="sm">
                            Edit
                        </Button>
                    }
                >
                    {edit}
                </EditDialog>
                <Confirm label="Delete" question={`Delete ${name}?`} href={path} />
            </div>
        </li>
    );
}
