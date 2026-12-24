import { usePage } from '@inertiajs/react';

// What phones can write in the cheaper alphabet of text messages. Those in
// the second line take two places.
const basic = /^[@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ !"#¤%&'()*+,\-./0-9:;<=>?¡A-ZÄÖÑÜ§¿a-zäöñüà^{}\\[~\]|€]*$/;
const double = /[\^{}\\[~\]|€]/g;

/** What Slate sends for a text that staff wrote. */
export function useComposed(body: string) {
    const { store } = usePage().props;

    return `${store.name}: ${body.replace(/\{first_name(?:\|[^{}]*)?\}/g, 'Samantha').trim()} Reply STOP to stop.`;
}

/** How long a text is, and how many parts the service charges for. */
export function countParts(text: string) {
    const cheap = basic.test(text);
    const length = text.length + (cheap ? (text.match(double)?.length ?? 0) : 0);
    const [one, more] = cheap ? [160, 153] : [70, 67];

    return { length, parts: length <= one ? 1 : Math.ceil(length / more), limited: !cheap };
}
