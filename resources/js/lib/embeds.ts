/** The address that plays a video of YouTube or Vimeo inside a page, or null for any other address. */
export function playerOf(address: string): string | null {
    let url: URL;

    try {
        url = new URL(address.trim());
    } catch {
        return null;
    }

    const host = url.hostname.replace(/^(www|m)\./, '');
    const parts = url.pathname.split('/').filter(Boolean);

    if (host === 'youtu.be' || host === 'youtube.com' || host === 'youtube-nocookie.com') {
        const id = host === 'youtu.be' ? parts[0] : parts[0] === 'watch' ? url.searchParams.get('v') : parts[1];

        return id && /^[\w-]{11}$/.test(id) ? `https://www.youtube-nocookie.com/embed/${id}` : null;
    }

    if (host === 'vimeo.com' || host === 'player.vimeo.com') {
        const at = parts.findIndex((part) => /^\d+$/.test(part));
        const key = url.searchParams.get('h') ?? parts[at + 1] ?? '';

        if (at < 0) {
            return null;
        }

        return `https://player.vimeo.com/video/${parts[at]}${/^[0-9a-f]+$/.test(key) ? `?h=${key}` : ''}`;
    }

    return null;
}
