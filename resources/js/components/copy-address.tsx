import { Check, Copy } from 'lucide-react';
import { useRef, useState } from 'react';

import { Button } from '@/components/ui/button';

/** An address of this store that has to be pasted into another system. */
export function CopyAddress({ label, address }: { label?: string; address: string }) {
    const text = useRef<HTMLElement>(null);
    const [copied, setCopied] = useState('');

    const copy = async () => {
        try {
            await navigator.clipboard.writeText(address);
            setCopied(address);
        } catch {
            // Browsers only let a page with https copy, so leave it selected...
            if (text.current) {
                getSelection()?.selectAllChildren(text.current);
            }
        }
    };

    const done = copied === address;

    return (
        <div className="grid gap-1.5 text-sm">
            {label && <span className="font-medium">{label}</span>}
            <div className="flex items-start gap-2">
                <code ref={text} className="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 break-all">
                    {address}
                </code>
                <Button type="button" variant="outline" aria-label={`Copy ${label ?? 'the address'}`} onClick={copy}>
                    {done ? <Check aria-hidden /> : <Copy aria-hidden />}
                    {done ? 'Copied' : 'Copy'}
                </Button>
                <span role="status" className="sr-only">
                    {done && 'Copied'}
                </span>
            </div>
        </div>
    );
}
