import { Head } from '@inertiajs/react';

import { Mark } from '@/components/mark';
import { Button } from '@/components/ui/button';

interface Props {
    error: { status: number; message: string };
}

const friendly: Record<number, string> = {
    403: "You don't have access to that",
    404: "We can't find that page",
    419: 'This page sat open too long. Go back and try again',
    500: 'Something went wrong on our side',
};

export default function Error({ error }: Props) {
    const message =
        friendly[error.status] ?? (error.message === 'Service Unavailable' ? 'Back in a moment' : error.message);

    return (
        <main className="grid min-h-screen place-items-center p-6">
            <Head title={message} />
            <div className="grid max-w-sm justify-items-center gap-4 text-center">
                <Mark className="size-10" />
                <div>
                    <p className="text-sm font-medium text-muted-foreground tabular-nums">Error {error.status}</p>
                    <h1 className="mt-1 text-xl font-semibold tracking-tight">{message}</h1>
                </div>
                <div className="flex flex-wrap justify-center gap-2">
                    <Button variant="outline" onClick={() => history.back()}>
                        Go back
                    </Button>
                    <Button asChild>
                        <a href="/">Go to the start</a>
                    </Button>
                </div>
            </div>
        </main>
    );
}
