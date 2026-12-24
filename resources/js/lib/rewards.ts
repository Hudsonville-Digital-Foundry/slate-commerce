export interface Reward {
    id: number;
    name: string;
    points: number;
    /** What it is worth in money, or 0 for something that staff hand over. */
    amount: number;
    active: boolean;
}

export interface Program {
    /** Thousandths of a point for each dollar. */
    rate_milli: number;
    starts_at: string;
    skipped_connections: number[];
    join_points: number;
    birthday_points: number;
    referrer_points: number;
    friend_points: number;
    /** How far back spending counts for a level, or 0 for ever. */
    level_months: number;
    time_zone: string;
}

export interface Level {
    id: number;
    name: string;
    spend: number;
    /** 1500 is one and a half times the points. */
    multiplier_milli: number;
}

export interface PointsEntry {
    id: number;
    points: number;
    note: string;
    order_id: number | null;
    happened_at: string;
    user?: { name: string } | null;
}

export const formatMultiplier = (milli: number) => `${(milli / 1000).toLocaleString()}×`;

const longDay = new Intl.DateTimeFormat(undefined, { month: 'long', day: 'numeric', timeZone: 'UTC' });

/** Writes out a birthday such as 12-31. */
export const formatBirthday = (birthday: string) => longDay.format(new Date(`2000-${birthday}T00:00:00Z`));

export const months = Array.from({ length: 12 }, (_, index): [string, string] => [
    String(index + 1).padStart(2, '0'),
    new Intl.DateTimeFormat(undefined, { month: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2000, index))),
]);

export const formatPoints = (points: number) =>
    `${points.toLocaleString()} ${Math.abs(points) === 1 ? 'point' : 'points'}`;
