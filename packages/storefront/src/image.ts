import type { Image, Medium, Product } from './client.js';

/**
 * The sizes of an image for an img's srcset, or undefined when it has only one.
 * Say with the sizes attribute how wide the image is on the page.
 */
export function srcset(image: Partial<Pick<Image, 'sources'>>): string | undefined {
    // Versions of Slate from before it resized images don't send any...
    return image.sources?.map(({ url, width }) => `${url} ${width}w`).join(', ') || undefined;
}

/** A product's images and videos, in the order that the store's staff chose. */
export function mediaOf(product: Pick<Product, 'images'> & Partial<Pick<Product, 'media'>>): Medium[] {
    // Versions of Slate from before it had videos only send images...
    return product.media ?? product.images.map((image) => ({ alt: image.alt, image, video: null, embed: null }));
}
