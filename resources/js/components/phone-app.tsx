import { router } from '@inertiajs/react';
import { Share, Smartphone, SquarePlus } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Notice } from '@/components/admin';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { install, keepWatch, useInstall } from '@/lib/install';

/** Puts the admin on the home screen. It's gone once it's there, and in browsers that can't. */
export function InstallButton() {
    const way = useInstall();
    const [explains, setExplains] = useState(false);

    if (!way) {
        return null;
    }

    return (
        <>
            <button
                type="button"
                className="flex items-center gap-2.5 rounded-md px-2 py-1.5 text-left text-sm text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring max-md:py-3 max-md:text-base"
                onClick={() => (way === 'ask' ? void install() : setExplains(true))}
            >
                <Smartphone className="size-4 max-md:size-5" aria-hidden />
                Install as an app
            </button>
            <Dialog open={explains} onOpenChange={setExplains}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Put Slate on your home screen</DialogTitle>
                        <DialogDescription>
                            It opens like any other app then, without the browser around it.
                        </DialogDescription>
                    </DialogHeader>
                    <ol className="grid list-decimal gap-3 pl-5 text-sm">
                        <li>
                            Tap <Share className="mx-0.5 inline size-4 align-text-bottom" aria-hidden />
                            <strong>Share</strong> in your browser. In Safari, it can be behind the button next to the
                            address.
                        </li>
                        <li>
                            Scroll down, and tap{' '}
                            <SquarePlus className="mx-0.5 inline size-4 align-text-bottom" aria-hidden />
                            <strong>Add to Home Screen</strong>.
                        </li>
                        <li>
                            Leave <strong>Open as Web App</strong> on if you see it, and tap <strong>Add</strong>.
                        </li>
                    </ol>
                    <p className="text-sm text-muted-foreground">
                        The first time you open it, you&apos;ll sign in once more.
                    </p>
                </DialogContent>
            </Dialog>
        </>
    );
}

/** Says that the page can't reach Slate, because a phone without a connection looks fine until something is saved. */
export function Offline() {
    const [lost, setLost] = useState(false);

    useEffect(() => {
        keepWatch();
        setLost(!navigator.onLine);

        const gone = () => setLost(true);
        const back = () => setLost(false);
        window.addEventListener('offline', gone);
        window.addEventListener('online', back);
        // Wi-Fi can be fine while the internet behind it is down...
        const stops = [router.on('networkError', gone), router.on('success', back)];

        return () => {
            window.removeEventListener('offline', gone);
            window.removeEventListener('online', back);
            stops.forEach((stop) => stop());
        };
    }, []);

    return (
        <div
            role="status"
            className="empty:hidden max-md:sticky max-md:top-[calc(env(safe-area-inset-top)+0.5rem)] max-md:z-20"
        >
            {lost && (
                <Notice>
                    You&apos;re not connected. You can read this page, but Slate can&apos;t save anything until your
                    internet is back.
                </Notice>
            )}
        </div>
    );
}
