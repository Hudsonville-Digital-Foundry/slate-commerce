import { type Event, type EventDate, formatMoney } from '@slate-commerce/storefront';

/** When a date is, in the time zone of the event, such as Friday, January 8, 6:00 PM to 9:00 PM. */
export function formatDate({ time_zone }: Event, { starts_at, ends_at }: EventDate): string {
    const show = (at: string, options: Intl.DateTimeFormatOptions) =>
        new Date(at).toLocaleString('en-US', { ...options, timeZone: time_zone });
    const day: Intl.DateTimeFormatOptions = { weekday: 'long', month: 'long', day: 'numeric' };
    const time: Intl.DateTimeFormatOptions = { hour: 'numeric', minute: '2-digit' };
    const start = `${show(starts_at, day)}, ${show(starts_at, time)}`;

    if (!ends_at) {
        return start;
    }

    return show(starts_at, day) === show(ends_at, day)
        ? `${start} to ${show(ends_at, time)}`
        : `${start} to ${show(ends_at, day)}, ${show(ends_at, time)}`;
}

/** When a date is over. Slate counts three hours for one without an end. */
export const overAt = ({ starts_at, ends_at }: EventDate) =>
    ends_at ?? new Date(new Date(starts_at).getTime() + 3 * 60 * 60 * 1000).toISOString();

export const formatPrice = ({ price, currency }: Event) =>
    price === 0 ? 'Free' : formatMoney(price, currency, 'en-US');

export const repeats = { weekly: 'Every week', fortnightly: 'Every two weeks', monthly: 'Every month' };
