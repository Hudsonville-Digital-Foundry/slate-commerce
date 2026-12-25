import { type Review, SlateError } from '@slate-commerce/storefront';

import { element, say, value } from './dom.js';
import type { Shop } from './shared.js';

export function showReviews(root: HTMLElement, { slate, account, accountUrl, date, messages, explain }: Shop) {
    const handle = root.dataset.slateReviews!;
    const list = root.querySelector('.slate-reviews__list')!;
    const more = root.querySelector<HTMLButtonElement>('[data-slate-more]')!;
    const write = root.querySelector<HTMLButtonElement>('[data-slate-write]')!;
    const form = root.querySelector('form')!;
    const message = root.querySelector('.slate-message')!;
    let page = 0;

    const item = (review: Review) => {
        const label = messages.stars.replace('%s', String(review.rating));
        const stars = element('span', { className: 'slate-stars' });
        stars.setAttribute('role', 'img');
        stars.setAttribute('aria-label', label);
        stars.style.setProperty('--slate-rating', String(review.rating));

        const facts = [review.name, date(review.reviewed_at), review.verified ? messages.verified : ''];
        const row = element('li', {}, [stars]);

        if (review.title) {
            row.append(element('strong', { textContent: review.title }));
        }
        if (review.body) {
            row.append(element('p', { className: 'slate-reviews__text', textContent: review.body }));
        }

        row.append(element('p', { className: 'slate-quiet', textContent: facts.filter(Boolean).join(' · ') }));

        if (review.reply) {
            row.append(
                element('div', { className: 'slate-reviews__reply' }, [
                    element('strong', { textContent: messages.reply }),
                    element('p', { className: 'slate-reviews__text', textContent: review.reply }),
                ]),
            );
        }

        return row;
    };

    const load = async () => {
        const { data, meta } = await slate.reviews.list(handle, { page: page + 1 });
        page = meta.page;
        list[page === 1 ? 'replaceChildren' : 'append'](...data.map(item));
        more.hidden = page >= meta.last_page;
        root.querySelector<HTMLElement>('[data-slate-none]')!.hidden = meta.total > 0;
    };

    const open = (shown: boolean) => {
        form.hidden = !shown;
        write.hidden = shown;
    };

    const signIn = () => {
        const back = new URL(location.href);
        back.searchParams.set('slate_review', '1');
        back.hash = root.id;

        const address = new URL(accountUrl);
        address.searchParams.set('slate_next', back.pathname + back.search + back.hash);
        location.href = address.href;
    };

    const start = async () => {
        write.disabled = true;

        try {
            await account.load();

            if (account.getState().account) {
                say(message, '');
                open(true);
            } else {
                signIn();
            }
        } catch (error) {
            say(message, explain(error), true);
        }

        write.disabled = false;
    };

    more.addEventListener('click', () => load().catch((error) => say(message, explain(error), true)));
    write.addEventListener('click', start);
    write.hidden = false;
    form.querySelector('[data-slate-cancel]')!.addEventListener('click', () => open(false));
    form.addEventListener('submit', async (event) => {
        event.preventDefault();
        const button = form.querySelector<HTMLButtonElement>('[type=submit]')!;
        button.disabled = true;

        try {
            await slate.reviews.submit(handle, {
                rating: Number(value(form, 'rating')),
                title: value(form, 'title'),
                body: value(form, 'body'),
                name: value(form, 'name'),
            });
            form.reset();
            open(false);
            say(message, messages.reviewSent);
        } catch (error) {
            if (error instanceof SlateError && error.status === 401) {
                signIn();
            }

            say(message, explain(error), true);
        }

        button.disabled = false;
    });

    // The page has the reviews from when it was cached...
    load().catch(() => undefined);

    if (new URLSearchParams(location.search).has('slate_review')) {
        void start();
    }
}
