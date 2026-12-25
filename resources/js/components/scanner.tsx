import jsQR from 'jsqr';
import { useEffect, useRef, useState } from 'react';

import { Button } from '@/components/ui/button';

interface Detector {
    detect: (source: HTMLCanvasElement) => Promise<{ rawValue: string }[]>;
}

type DetectorClass = {
    new (options: { formats: string[] }): Detector;
    getSupportedFormats: () => Promise<string[]>;
};

const widest = 720;
const pause = 120;

/** Phones that can read codes themselves do it faster. iPhones can't. */
async function reader(): Promise<(canvas: HTMLCanvasElement) => Promise<string | undefined>> {
    const Native = (window as { BarcodeDetector?: DetectorClass }).BarcodeDetector;

    if (Native && (await Native.getSupportedFormats()).includes('qr_code')) {
        const detector = new Native({ formats: ['qr_code'] });

        return async (canvas) => (await detector.detect(canvas))[0]?.rawValue;
    }

    return async (canvas) => {
        const image = canvas
            .getContext('2d', { willReadFrequently: true })!
            .getImageData(0, 0, canvas.width, canvas.height);

        return jsQR(image.data, image.width, image.height, { inversionAttempts: 'dontInvert' })?.data;
    };
}

/** Shows what the camera sees, and calls back with each code that comes into view. */
export function Scanner({ onCode }: { onCode: (code: string) => void }) {
    const video = useRef<HTMLVideoElement>(null);
    const callback = useRef(onCode);
    const [problem, setProblem] = useState('');
    const [attempt, setAttempt] = useState(0);

    useEffect(() => {
        callback.current = onCode;
    });

    useEffect(() => {
        let stopped = false;
        let stream: MediaStream | undefined;
        let timer: ReturnType<typeof setTimeout>;

        const start = async () => {
            if (!navigator.mediaDevices) {
                setProblem('The camera only works at an address that starts with https.');

                return;
            }

            stream = await navigator.mediaDevices.getUserMedia({
                video: { facingMode: 'environment', width: { ideal: 1280 } },
            });
            const screen = video.current;

            if (stopped || !screen) {
                stream.getTracks().forEach((track) => track.stop());

                return;
            }

            screen.srcObject = stream;
            await screen.play();

            const read = await reader();
            const canvas = document.createElement('canvas');
            let last = '';
            let seen = 0;

            const look = async () => {
                if (stopped) {
                    return;
                }

                if (screen.videoWidth > 0) {
                    const scale = Math.min(1, widest / Math.max(screen.videoWidth, screen.videoHeight));
                    canvas.width = Math.round(screen.videoWidth * scale);
                    canvas.height = Math.round(screen.videoHeight * scale);
                    canvas
                        .getContext('2d', { willReadFrequently: true })!
                        .drawImage(screen, 0, 0, canvas.width, canvas.height);

                    const code = await read(canvas).catch(() => undefined);

                    // A code that stays in view counts once...
                    if (code && (code !== last || Date.now() - seen > 3000)) {
                        callback.current(code);
                    }
                    if (code) {
                        last = code;
                        seen = Date.now();
                    }
                }

                timer = setTimeout(() => void look(), pause);
            };
            await look();
        };

        start().catch((error: Error) => {
            if (!stopped) {
                setProblem(
                    error.name === 'NotAllowedError'
                        ? "This page isn't allowed to use the camera. Allow it in your browser's settings, or find people by name below."
                        : "The camera didn't start. You can find people by name below.",
                );
            }
        });

        return () => {
            stopped = true;
            clearTimeout(timer);
            stream?.getTracks().forEach((track) => track.stop());
        };
    }, [attempt]);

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

    return (
        <div className="relative overflow-hidden rounded-xl bg-black">
            <video ref={video} muted playsInline aria-label="Camera" className="aspect-square w-full object-cover" />
            <div
                aria-hidden
                className="pointer-events-none absolute inset-[18%] rounded-2xl border-2 border-white/80"
            />
        </div>
    );
}
