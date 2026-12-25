/** What a date and time field has, as a moment. */
export const toMoment = (typed: string) => (typed ? new Date(typed).toISOString() : null);

/** A moment for people, such as Fri, Jan 8, 2027, 6:00 PM. It is in their own time zone without another. */
export const when = (at: string, timeZone?: string) =>
    new Date(at).toLocaleString(undefined, {
        weekday: 'short',
        month: 'short',
        day: 'numeric',
        year: 'numeric',
        hour: 'numeric',
        minute: '2-digit',
        timeZone,
    });

/** From when until when something is, with the day of the end only when it is another. */
export function span(startsAt: string, endsAt: string | null, timeZone?: string) {
    if (!endsAt) {
        return when(startsAt, timeZone);
    }

    const day = (at: string) => new Date(at).toLocaleDateString(undefined, { timeZone });
    const until =
        day(startsAt) === day(endsAt)
            ? new Date(endsAt).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit', timeZone })
            : when(endsAt, timeZone);

    return `${when(startsAt, timeZone)} to ${until}`;
}

/** A date in the calendar of the admin. */
export interface CalendarDate {
    id: number;
    article_id: number;
    title: string;
    place: string;
    time_zone: string;
    starts_at: string;
    ends_at: string | null;
    admission: 'open' | 'tickets';
    canceled: boolean;
    over: boolean;
    /** Whether visitors can see the event. */
    public: boolean;
    taken: number;
    checked_in: number;
    /** Null without a limit. */
    left: number | null;
}

/** A date of an event as its visitors see it. */
export interface PublicDate {
    title: string;
    place: string;
    address: string;
    time_zone: string;
    starts_at: string;
    ends_at: string | null;
    canceled: boolean;
    over: boolean;
}
