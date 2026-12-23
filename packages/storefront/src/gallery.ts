import type { Image } from './client.js';
import { srcset } from './image.js';

export interface Gallery {
    /** Shows the slide with this place in the gallery, from 0. */
    show(index: number): void;
    /**
     * Shows an image of the product, such as a variant's own. The page can be older
     * than the image, so the gallery gets a slide for one that it doesn't have.
     */
    showImage(image: Image): void;
}

/**
 * Brings a product's gallery to life. The page has all of its slides, with every
 * one but the first hidden:
 *
 * - `data-slate-slide` marks a slide. An image has its `url` as the value.
 * - `data-slate-loops` marks a video that plays by itself. It has `controls`, for
 *   shoppers whose browser doesn't let it.
 * - `data-slate-embed` marks a button with a cover, and has the player's address
 *   as the value. Nothing loads from YouTube or Vimeo until it is clicked.
 * - `data-slate-thumb` marks the buttons that choose a slide, in the same order.
 */
export function createGallery(root: ParentNode): Gallery {
    const slides = [...root.querySelectorAll<HTMLElement>('[data-slate-slide]')];
    const thumbs = [...root.querySelectorAll<HTMLElement>('[data-slate-thumb]')];

    const show = (index: number) => {
        if (!slides[index]) {
            return;
        }

        slides.forEach((slide, i) => {
            const shown = i === index;
            slide.hidden = !shown;
            thumbs[i]?.setAttribute('aria-pressed', String(shown));

            if (slide instanceof HTMLVideoElement) {
                if (!shown) {
                    slide.pause();
                } else if ('slateLoops' in slide.dataset) {
                    loop(slide);
                }
            }

            // The only way to stop a player on another website is to take it away...
            if (slide.nextElementSibling instanceof HTMLIFrameElement) {
                slide.nextElementSibling.remove();
            }
        });
    };

    slides.forEach((slide) => {
        const player = slide.dataset.slateEmbed;

        if (player) {
            slide.addEventListener('click', () => play(slide, player));
        } else if ('slateLoops' in slide.dataset) {
            slide.addEventListener('click', () => {
                const video = slide as HTMLVideoElement;

                if (!video.controls) {
                    void (video.paused ? video.play() : video.pause());
                }
            });
        }
    });
    thumbs.forEach((thumb, index) => thumb.addEventListener('click', () => show(index)));
    show(
        Math.max(
            0,
            slides.findIndex((slide) => !slide.hidden),
        ),
    );

    const showImage = (image: Image) => {
        const index = slides.findIndex((slide) => slide.dataset.slateSlide === image.url);

        show(index >= 0 ? index : add(image));
    };

    const add = (image: Image) => {
        const other = slides.find((slide) => slide instanceof HTMLImageElement);

        if (!other) {
            return -1;
        }

        const slide = other.cloneNode() as HTMLImageElement;
        slide.dataset.slateSlide = image.url;
        slide.srcset = srcset(image) ?? '';
        slide.src = image.url;
        slide.alt = image.alt;
        other.after(slide);

        return slides.push(slide) - 1;
    };

    return { show, showImage };
}

function loop(video: HTMLVideoElement) {
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) {
        return;
    }

    video.muted = true;
    video.play().then(
        () => {
            video.controls = false;
        },
        // Browsers can refuse this, such as to save power. The controls are still there...
        () => undefined,
    );
}

function play(cover: HTMLElement, address: string) {
    const player = document.createElement('iframe');
    player.src = address;
    player.title = cover.getAttribute('aria-label') ?? '';
    player.className = cover.className;
    player.allow = 'autoplay; encrypted-media; fullscreen; picture-in-picture';
    player.allowFullscreen = true;
    // YouTube doesn't play when it isn't told which site it is on...
    player.referrerPolicy = 'strict-origin-when-cross-origin';
    cover.after(player);
    cover.hidden = true;
    player.focus();
}
