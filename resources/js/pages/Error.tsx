import { Head } from '@inertiajs/react';

interface Props {
    error: { status: number; message: string };
}

export default function Error({ error }: Props) {
    return (
        <main className="flex min-h-screen items-center justify-center gap-4 px-6 text-muted-foreground">
            <Head title={error.message} />
            <span className="border-r pr-4 text-lg font-medium text-foreground">{error.status}</span>
            <p className="text-sm">{error.message}</p>
        </main>
    );
}
