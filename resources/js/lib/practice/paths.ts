// The practice store shows the pages of the admin at addresses of its own, so
// that loading one again never opens something real.
export const lessonsPath = '/admin/practice';
const home = `${lessonsPath}/home`;

export function isPractice(url: string) {
    return url.startsWith(`${lessonsPath}/`);
}

/** Where the practice store shows a page of the admin. */
export function toPractice(path: string) {
    const [, page = '', query = ''] = /^\/admin(\/[^?]*)?(\?.*)?$/.exec(path) ?? [];

    return (page.length > 1 ? lessonsPath + page : home) + query;
}

/** The page of the admin that an address of the practice store stands for. Other addresses stay the same. */
export function fromPractice(url: string) {
    if (!isPractice(url)) {
        return url;
    }

    return url.startsWith(home) ? url.replace(home, '/admin') : url.replace(lessonsPath, '/admin');
}
