/** A day for people, such as May 3, 2026. */
export const formatDay = (at: string) => new Date(at).toLocaleDateString('en-US', { dateStyle: 'long' });
