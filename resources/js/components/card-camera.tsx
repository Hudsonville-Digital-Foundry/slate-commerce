import { Camera } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import { CheckField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { type Picture, pictureOf, Watcher } from '@/lib/scans';

const every = 150;
// The frame that a card should fill, as part of the picture...
const fill = 0.92;
const ratio = 5 / 7;
const look = { width: 20, height: 28 };

function frameOf(width: number, height: number) {
    const tall = Math.min(height * fill, (width * fill) / ratio);
    const wide = tall * ratio;

    return { x: (width - wide) / 2, y: (height - tall) / 2, width: wide, height: tall };
}

/** Shows what the camera sees, and takes a photo of each card. */
export function CardCamera({ onPhoto }: { onPhoto: (picture: Picture) => void }) {
    const video = useRef<HTMLVideoElement>(null);
    const callback = useRef(onPhoto);
    const watcher = useRef(new Watcher());
    const [size, setSize] = useState<{ width: number; height: number } | null>(null);
    const [automatic, setAutomatic] = useState(true);
    const [problem, setProblem] = useState('');
    const [attempt, setAttempt] = useState(0);
    const [flash, setFlash] = useState(0);

    useEffect(() => {
        callback.current = onPhoto;
    });

    useEffect(() => {
        let stopped = false;
        let stream: MediaStream | undefined;

        const start = async () => {
            if (!navigator.mediaDevices) {
                setProblem('The camera only works at an address that starts with https.');

                return;
            }

            stream = await navigator.mediaDevices.getUserMedia({
                video: { facingMode: 'environment', width: { ideal: 1920 }, height: { ideal: 1080 } },
            });
            const screen = video.current;

            if (stopped || !screen) {
                stream.getTracks().forEach((track) => track.stop());

                return;
            }

            screen.srcObject = stream;
            await screen.play();
        };

        start().catch((error: Error) => {
            if (!stopped) {
                setProblem(
                    error.name === 'NotAllowedError'
                        ? "This page isn't allowed to use the camera. Allow it in your browser's settings, or choose photos instead."
                        : "The camera didn't start. Check that no other app is using it, or choose photos instead.",
                );
            }
        });

        return () => {
            stopped = true;
            stream?.getTracks().forEach((track) => track.stop());
        };
    }, [attempt]);

    const see = (): Uint8Array | null => {
        const screen = video.current;
        if (!screen || screen.videoWidth === 0) {
            return null;
        }

        const canvas = document.createElement('canvas');
        canvas.width = look.width;
        canvas.height = look.height;
        const context = canvas.getContext('2d', { willReadFrequently: true })!;
        const from = frameOf(screen.videoWidth, screen.videoHeight);
        context.drawImage(screen, from.x, from.y, from.width, from.height, 0, 0, look.width, look.height);
        const { data } = context.getImageData(0, 0, look.width, look.height);

        return Uint8Array.from({ length: look.width * look.height }, (_, i) =>
            Math.round(((data[i * 4] ?? 0) + (data[i * 4 + 1] ?? 0) + (data[i * 4 + 2] ?? 0)) / 3),
        );
    };

    const take = () => {
        const screen = video.current;
        if (!screen || screen.videoWidth === 0) {
            return;
        }

        // A little around the frame, for a card that isn't quite inside...
        const frame = frameOf(screen.videoWidth, screen.videoHeight);
        const x = Math.max(0, frame.x - frame.width * 0.08);
        const y = Math.max(0, frame.y - frame.height * 0.08);

        setFlash((count) => count + 1);
        void pictureOf(screen, {
            x,
            y,
            width: screen.videoWidth - 2 * x,
            height: screen.videoHeight - 2 * y,
        }).then((picture) => callback.current(picture));
    };
    const taking = useRef(take);
    useEffect(() => {
        taking.current = take;
    });

    useEffect(() => {
        if (!automatic || problem) {
            return;
        }

        watcher.current = new Watcher();
        const timer = setInterval(() => {
            const view = see();
            if (view && watcher.current.look(view)) {
                taking.current();
            }
        }, every);

        return () => clearInterval(timer);
    }, [automatic, problem]);

    if (problem) {
        return (
            <div className="grid justify-items-start gap-3 rounded-xl border bg-card p-4 text-sm">
                <p role="alert">{problem}</p>
                <Button
                    variant="outline"
                    size="sm"
                    onClick={() => {
                        setProblem('');
                        setAttempt(attempt + 1);
                    }}
                >
                    Try the camera again
                </Button>
            </div>
        );
    }

    const frame = size && frameOf(size.width, size.height);

    return (
        <div className="grid gap-3">
            <div className="relative overflow-hidden rounded-xl bg-black">
                <video
                    ref={video}
                    muted
                    playsInline
                    aria-label="Camera"
                    className="max-h-[70vh] w-full object-contain"
                    onResize={({ currentTarget }) =>
                        setSize({ width: currentTarget.videoWidth, height: currentTarget.videoHeight })
                    }
                    onLoadedMetadata={({ currentTarget }) =>
                        setSize({ width: currentTarget.videoWidth, height: currentTarget.videoHeight })
                    }
                />
                {size && frame && (
                    <svg
                        aria-hidden
                        viewBox={`0 0 ${size.width} ${size.height}`}
                        className="pointer-events-none absolute inset-0 size-full"
                    >
                        <rect
                            key={flash}
                            {...frame}
                            rx={frame.width * 0.045}
                            className={flash > 0 ? 'animate-[pulse_0.4s_ease-out_1]' : undefined}
                            fill="none"
                            stroke="white"
                            strokeOpacity={0.85}
                            strokeWidth={size.width / 250}
                        />
                    </svg>
                )}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3">
                <CheckField
                    label="Take photos by itself"
                    help="Start with an empty table, then lay down one card after another."
                    checked={automatic}
                    onChange={setAutomatic}
                />
                <Button
                    type="button"
                    onClick={() => {
                        const view = see();
                        if (view) {
                            watcher.current.keep(view);
                        }
                        take();
                    }}
                >
                    <Camera /> Take photo
                </Button>
            </div>
        </div>
    );
}
