import {
    createCart,
    createClient,
    findVariant,
    srcset,
    formatMoney,
    type Product,
    SlateError,
} from '@slate-commerce/storefront';

interface Settings {
    url: string;
    cartUrl: string;
    shopUrl: string;
    /** A product's address, with SLATE-HANDLE where its handle goes. */
    itemUrl: string;
    messages: Record<
        | 'add'
        | 'soldOut'
        | 'notAvailable'
        | 'added'
        | 'viewCart'
        | 'empty'
        | 'shop'
        | 'remove'
        | 'quantity'
        | 'discount'
        | 'discountCode'
        | 'apply'
        | 'subtotal'
        | 'atCheckout'
        | 'checkOut'
        | 'unreachable',
        string
    >;
}

type ShownProduct = Pick<Product, 'handle' | 'currency' | 'options' | 'variants'>;

declare global {
    interface Window {
        slateCommerce?: Settings;
    }
}

if (window.slateCommerce) {
    start(window.slateCommerce);
}

function start({ url, cartUrl, shopUrl, itemUrl, messages }: Settings) {
    const slate = createClient({ url });
    const cart = createCart(slate);
    const locale = document.documentElement.lang || undefined;
    const money = (amount: number, currency: string) => formatMoney(amount, currency, locale);
    const explain = (error: unknown) => (error instanceof SlateError ? error.message : messages.unreachable);
    // A change that fails is shown from the cart's state...
    const ignore = () => undefined;

    function buy(form: HTMLFormElement) {
        let product = JSON.parse(form.dataset.slateProduct!) as ShownProduct;
        const button = form.querySelector('button')!;
        const price = form.querySelector('[data-slate-price]')!;
        const compare = form.querySelector<HTMLElement>('[data-slate-compare]')!;
        const message = form.querySelector('.slate-message')!;
        const quantity = form.querySelector<HTMLInputElement>('[name=slate-quantity]')!;
        const selects = [...form.querySelectorAll('select')];
        let sending = false;

        const chosen = () =>
            findVariant(product as Product, Object.fromEntries(selects.map((select) => [select.name, select.value])));

        const show = () => {
            const variant = chosen();
            button.disabled = sending || !variant?.available;
            button.textContent = !variant ? messages.notAvailable : variant.available ? messages.add : messages.soldOut;

            if (variant) {
                const before = variant.compare_at_price ?? 0;
                price.textContent = money(variant.price, product.currency);
                compare.hidden = before <= variant.price;
                compare.textContent = compare.hidden ? '' : money(before, product.currency);
            }
        };

        const showOwnPicture = () => {
            const image = chosen()?.image;
            const gallery = form.closest('.slate-product')?.querySelector('[data-slate-gallery]');

            if (image && gallery) {
                showPicture(gallery, image.url, srcset(image) ?? '', image.alt);
            }
        };

        const asked = Number(new URLSearchParams(location.search).get('variant'));
        const wanted = product.variants.find((variant) => variant.id === asked);
        wanted?.option_values.forEach((value, index) => {
            selects[index]!.value = value;
        });

        form.addEventListener('change', (event) => {
            message.replaceChildren();
            show();

            // Changing the quantity shouldn't take away a picture that someone picked...
            if (event.target instanceof HTMLSelectElement) {
                showOwnPicture();
            }
        });
        form.addEventListener('submit', async (event) => {
            event.preventDefault();
            const variant = chosen();

            if (!variant || sending) {
                return;
            }

            sending = true;
            show();

            try {
                await cart.add(variant.id, quantity.valueAsNumber || 1);
                message.replaceChildren(`${messages.added} `, link(cartUrl, messages.viewCart));
            } catch (error) {
                message.textContent = explain(error);
            }

            sending = false;
            show();
        });
        show();

        if (wanted) {
            showOwnPicture();
        }

        // The page can come from a cache, so prices and stock come from Slate now...
        slate.products.get(product.handle).then((latest) => {
            product = latest;
            show();
        }, ignore);
    }

    function showPicture(gallery: Element, url: string, sources: string, alt: string) {
        const picture = gallery.querySelector('img');

        if (!picture) {
            return;
        }

        picture.srcset = sources;
        picture.src = url;
        picture.alt = alt;
        gallery.querySelectorAll('button').forEach((button) => {
            button.setAttribute('aria-pressed', String(button.querySelector('img')!.src === picture.src));
        });
    }

    function showGallery(gallery: Element) {
        gallery.querySelectorAll('button').forEach((button) => {
            button.addEventListener('click', () => {
                const small = button.querySelector('img')!;
                showPicture(gallery, small.src, small.srcset, small.alt);
            });
        });
    }

    function showCart(root: HTMLElement) {
        const { cart: current, busy, error } = cart.getState();

        if (busy) {
            root.setAttribute('aria-busy', 'true');

            return;
        }

        // The cart is drawn again after a change, so whoever uses a keyboard keeps their place...
        const focused = root.contains(document.activeElement)
            ? document.activeElement?.getAttribute('data-slate-focus')
            : null;

        root.removeAttribute('aria-busy');
        root.replaceChildren();

        if (error) {
            root.append(alert(explain(error)));
        }

        if (!current || current.lines.length === 0) {
            root.append(paragraph(`${messages.empty} `, link(shopUrl, messages.shop)));

            return;
        }

        const { currency } = current;

        for (const line of current.lines) {
            const picture = line.image_url
                ? element('img', { className: 'slate-image', src: line.image_url, alt: '' })
                : element('span', { className: 'slate-image' });
            const quantity = element('input', { type: 'number', min: '0', max: '1000', value: String(line.quantity) });
            const remove = element('button', {
                type: 'button',
                className: 'slate-remove',
                textContent: messages.remove,
            });

            quantity.setAttribute('aria-label', `${messages.quantity}: ${line.title} ${line.variant_title}`.trim());
            quantity.dataset.slateFocus = `quantity-${line.variant_id}`;
            quantity.addEventListener('change', () => {
                if (quantity.value !== '' && quantity.checkValidity()) {
                    cart.setQuantity(line.variant_id, quantity.valueAsNumber).catch(ignore);
                } else {
                    quantity.value = String(line.quantity);
                }
            });
            remove.setAttribute('aria-label', `${messages.remove}: ${line.title} ${line.variant_title}`.trim());
            remove.addEventListener('click', () => {
                cart.remove(line.variant_id).catch(ignore);
            });

            const address = new URL(itemUrl.replace('SLATE-HANDLE', encodeURIComponent(line.handle)));
            address.searchParams.set('variant', String(line.variant_id));

            root.append(
                element('div', { className: 'slate-line' }, [
                    picture,
                    element('div', {}, [
                        link(address.href, line.title),
                        element('div', { textContent: line.variant_title }),
                        remove,
                    ]),
                    element('div', {}, [
                        quantity,
                        element('span', { textContent: money(line.price * line.quantity, currency) }),
                    ]),
                ]),
            );
        }

        current.problems.forEach((problem) => root.append(alert(problem.message)));

        const code = element('input', { type: 'text', value: current.discount_code, autocomplete: 'off' });
        const form = element('form', { className: 'slate-code' }, [
            element('label', {}, [`${messages.discountCode} `, code]),
            element('button', { type: 'submit', className: 'button wp-element-button', textContent: messages.apply }),
        ]);
        code.dataset.slateFocus = 'code';
        form.addEventListener('submit', (event) => {
            event.preventDefault();
            cart.setDiscount(code.value.trim()).catch(ignore);
        });

        const totals = element('div', { className: 'slate-totals' });

        if (current.discount_total > 0) {
            totals.append(paragraph(`${messages.discount} −${money(current.discount_total, currency)}`));
        }

        totals.append(
            paragraph(
                element('strong', {
                    textContent: `${messages.subtotal} ${money(current.subtotal - current.discount_total, currency)}`,
                }),
            ),
            paragraph(messages.atCheckout),
            element('a', {
                href: current.checkout_url,
                className: 'button wp-element-button',
                textContent: messages.checkOut,
            }),
        );
        root.append(form, totals);

        if (focused) {
            root.querySelector<HTMLElement>(`[data-slate-focus="${focused}"]`)?.focus();
        }
    }

    document.querySelectorAll<HTMLFormElement>('[data-slate-product]').forEach(buy);
    document.querySelectorAll('[data-slate-gallery]').forEach(showGallery);
    document.querySelectorAll<HTMLFormElement>('[data-slate-controls]').forEach((form) => {
        form.querySelector('select')?.addEventListener('change', () => form.requestSubmit());
    });

    const carts = document.querySelectorAll<HTMLElement>('[data-slate-cart]');
    const counts = document.querySelectorAll<HTMLElement>('[data-slate-count]');

    cart.subscribe(() => {
        carts.forEach(showCart);

        const lines = cart.getState().cart?.lines ?? [];
        const count = lines.reduce((sum, line) => sum + line.quantity, 0);
        counts.forEach((element) => {
            element.textContent = String(count);
            element.hidden = count === 0;
        });
    });

    const load = () => cart.load().catch(ignore);

    // Going back from the checkout can bring back an old page...
    window.addEventListener('pageshow', (event) => event.persisted && load());
    window.addEventListener('storage', (event) => event.key === 'slate-cart' && load());
    void load();
}

function element<K extends keyof HTMLElementTagNameMap>(
    name: K,
    properties: Partial<HTMLElementTagNameMap[K]> = {},
    children: (Node | string)[] = [],
): HTMLElementTagNameMap[K] {
    const made = Object.assign(document.createElement(name), properties);
    made.append(...children);

    return made;
}

function link(href: string, textContent: string) {
    return element('a', { href, textContent });
}

function paragraph(...children: (Node | string)[]) {
    return element('p', {}, children);
}

function alert(message: string) {
    const made = paragraph(message);
    made.setAttribute('role', 'alert');

    return made;
}
