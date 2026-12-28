import { mediaOf, type Medium, type Product, SlateError, srcset } from '@slate-commerce/storefront';

import { make, slate } from './browser';

const sizes = '(min-width: 46rem) 34rem, 100vw';

/** Gets the product that the address of the preview page is for, and says above it what shoppers see. */
export async function loadPreview(): Promise<Product | null> {
    const note = document.querySelector('#preview-note')!;
    const token = new URLSearchParams(location.search).get('slate_preview');

    try {
        if (!token) {
            throw new SlateError('There is nothing to preview.', 404);
        }

        // The link says which product it is, even when its handle has changed since...
        const product = await slate.products.get('preview', { preview: token });
        note.textContent = product.preview
            ? "This is a preview. Shoppers can't see this product, and you can't buy it from here."
            : 'This product is on sale now, so shoppers can see it too.';

        return product;
    } catch (error) {
        note.textContent =
            error instanceof SlateError && error.status === 404
                ? 'This preview link has expired. Open the product in Slate and choose Preview to get a new one.'
                : "We can't reach the store right now. Try again in a moment.";

        return null;
    }
}

/** Puts a product into the blank page, where the rest of the script then finds it like on any other page. */
export function fillIn(product: Product) {
    const detail = document.querySelector<HTMLElement>('.detail')!;
    const set = (selector: string, text = '') => {
        const element = detail.querySelector<HTMLElement>(selector)!;
        element.textContent = text;
        element.hidden = !text;
    };

    document.title = `Preview: ${product.title}`;
    set('.eyebrow', product.vendor);
    set('h1', product.title);
    set('#rarity', product.card?.rarity);

    const prose = detail.querySelector<HTMLElement>('.prose')!;
    prose.innerHTML = product.description_html;
    prose.hidden = !product.description_html;
    prose.before(...contents(product));

    const gallery = detail.querySelector('.gallery')!;
    const media = mediaOf(product);
    gallery.classList.toggle('whole', !!product.card);

    if (media.length > 0) {
        gallery.replaceChildren(...media.map(slide));
    }
    if (media.length > 1) {
        const thumbs = make('div', 'thumbs');
        thumbs.append(...media.map(thumb));
        gallery.append(thumbs);
    }

    document.querySelector<HTMLElement>('#preview')!.hidden = false;
}

// These make what Gallery.astro and ProductDetail.astro do, so change them together...

function picture({ url, sources }: NonNullable<Medium['image']>, wide: string, alt = '') {
    const image = make('img');
    image.sizes = wide;
    image.srcset = srcset({ sources }) ?? '';
    image.src = url;
    image.alt = alt;

    return image;
}

function slide({ alt, image, video, embed }: Medium, index: number): HTMLElement {
    let element: HTMLElement;

    if (video) {
        const player = make('video', 'picture');
        player.controls = true;
        player.playsInline = true;
        player.muted = player.loop = video.loops;
        player.preload = 'none';
        player.poster = image?.sources.at(-1)?.url ?? image?.url ?? '';
        player.setAttribute('aria-label', alt || 'Video');
        player.append(
            ...video.sources.map(({ url, type }, i) => {
                const source = make('source');
                source.src = url;
                source.type = type;

                if (i < video.sources.length - 1) {
                    source.media = '(max-width: 46rem)';
                }

                return source;
            }),
        );
        player.dataset.slateSlide = '';

        if (video.loops) {
            player.dataset.slateLoops = '';
        }
        element = player;
    } else if (embed) {
        const cover = make('button', 'picture film');
        cover.type = 'button';
        cover.dataset.slateSlide = '';
        cover.dataset.slateEmbed = embed.url;
        cover.setAttribute('aria-label', alt ? `Play video: ${alt}` : 'Play video');

        if (image) {
            cover.append(picture(image, sizes));
        }
        element = cover;
    } else {
        const shown = picture(image!, sizes, image!.alt);
        shown.className = 'picture';
        shown.width = shown.height = 900;
        shown.dataset.slateSlide = image!.url;
        element = shown;
    }

    element.hidden = index > 0;

    return element;
}

function thumb({ image, video, embed }: Medium, index: number) {
    const button = make('button', video || embed ? 'film' : '');
    button.type = 'button';
    button.dataset.slateThumb = '';
    button.setAttribute('aria-pressed', String(index === 0));
    button.setAttribute('aria-label', `Show ${video || embed ? 'video' : 'picture'} ${index + 1}`);

    const small = image ? picture(image, '4.5rem') : make('span');
    small.className = 'picture';
    button.append(small);

    return button;
}

/** What's inside each variant that is a bundle. */
function contents({ variants }: Product) {
    return variants
        .filter(({ bundle }) => bundle.length > 0)
        .map(({ id, bundle }) => {
            const section = make('section', 'contents');
            section.dataset.variant = String(id);
            const list = make('ul');
            list.append(
                ...bundle.map(({ quantity, title, variant_title: variant, handle }) => {
                    const item = make('li', '', `${quantity} × `);
                    const link = make('a', '', title);

                    if (handle) {
                        link.href = `/products/${handle}`;
                    }
                    item.append(handle ? link : title, variant ? `, ${variant}` : '');

                    return item;
                }),
            );
            section.append(make('h2', '', "What's inside"), list);

            return section;
        });
}
