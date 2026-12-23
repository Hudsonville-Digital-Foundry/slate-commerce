export interface Gallery {
    /** Shows the slide with this place in the gallery, from 0. */
    show(index: number): void;
    /** Shows the slide of an image, such as a variant's own, by the image's `url`. */
    showImage(url: string): void;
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

    return {
        show,
        showImage: (url) => show(slides.findIndex((slide) => slide.dataset.slateSlide === url)),
    };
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
