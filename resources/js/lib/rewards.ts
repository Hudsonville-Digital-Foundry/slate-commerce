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
}

export interface PointsEntry {
    id: number;
    points: number;
    note: string;
    order_id: number | null;
    happened_at: string;
    user?: { name: string } | null;
}

export const formatPoints = (points: number) =>
    `${points.toLocaleString()} ${Math.abs(points) === 1 ? 'point' : 'points'}`;
