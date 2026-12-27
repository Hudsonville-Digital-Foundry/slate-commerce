import type { CodePhone, Order, Rewards, SavedAddress, Texts } from '@slate-commerce/storefront';

import { element, link, say, textButton, value } from './dom.js';
import type { Shop } from './shared.js';

export function showAccount(root: HTMLElement, shop: Shop) {
    const { slate, account, messages, money, date, explain, productUrl } = shop;
    const part = <T extends HTMLElement = HTMLElement>(name: string) =>
        root.querySelector<T>(`[data-slate-part="${name}"]`)!;
    const input = (form: HTMLFormElement, name: string) => form.elements.namedItem(name) as HTMLInputElement;

    const emailForm = part<HTMLFormElement>('email');
    const codeForm = part<HTMLFormElement>('code');
    const profileForm = part<HTMLFormElement>('profile');
    const addressForm = part<HTMLFormElement>('address');
    const birthdayForm = part<HTMLFormElement>('birthday');
    const referralForm = part<HTMLFormElement>('referral');
    const textMe = part<HTMLButtonElement>('text-me');
    const message = part('message');
    let editing: number | undefined;
    let shownFor = '';

    /** Does something with the button off, and says what went wrong. */
    const attempt = async (button: HTMLButtonElement, work: () => Promise<unknown>, done = '') => {
        button.disabled = true;
        say(message, '');

        try {
            await work();
            say(message, done);
        } catch (error) {
            say(message, explain(error), true);
        }

        button.disabled = false;
    };

    const onSubmit = (form: HTMLFormElement, work: () => Promise<unknown>, done?: string) =>
        form.addEventListener('submit', (event) => {
            event.preventDefault();
            void attempt(form.querySelector<HTMLButtonElement>('[type=submit]')!, work, done);
        });

    /** Where the shopper was before they had to sign in, if that is a page of this site. */
    const next = () => {
        const asked = new URLSearchParams(location.search).get('slate_next');

        try {
            const address = asked ? new URL(asked, location.origin) : null;

            return address?.origin === location.origin ? address.href : null;
        } catch {
            return null;
        }
    };

    const askForCode = (open: boolean) => {
        codeForm.hidden = !open;
        emailForm.hidden = open;
        (open ? input(codeForm, 'code') : input(emailForm, 'email')).focus();
    };

    onSubmit(emailForm, async () => {
        const email = value(emailForm, 'email');
        await account.requestCode(email);
        part('sent').textContent = messages.codeEmailed.replace('%s', email);
        textMe.hidden = !account.getState().canText;
        askForCode(true);
    });
    textMe.addEventListener('click', () =>
        attempt(textMe, async () => {
            await account.requestCode(value(emailForm, 'email'), { byText: true });
            part('sent').textContent = messages.codeTexted;
            textMe.hidden = true;
            askForCode(true);
        }),
    );
    onSubmit(codeForm, async () => {
        await account.signIn(value(codeForm, 'code'));
        codeForm.reset();
        codeForm.hidden = true;
        emailForm.hidden = false;

        const page = next();

        if (page) {
            location.replace(page);
        }
    });
    part('again').addEventListener('click', () => {
        say(message, '');
        askForCode(false);
    });
    const signOut = part<HTMLButtonElement>('sign-out');
    signOut.addEventListener('click', () => attempt(signOut, account.signOut));

    const stateOf = (order: Order) => {
        if (order.status === 'canceled') {
            return messages.canceled;
        }
        if (order.payment_status === 'refunded') {
            return messages.refunded;
        }

        return { unfulfilled: messages.gettingReady, partial: messages.partlySent, fulfilled: messages.sent }[
            order.fulfillment_status
        ];
    };

    const showOrders = async (page: number) => {
        const { data, meta } = await slate.account.orders({ page });
        const rows = data.map((order) =>
            element('li', {}, [
                element('div', {}, [
                    link(order.url, messages.order.replace('%s', String(order.number))),
                    element('div', {
                        className: 'slate-quiet',
                        textContent: order.items
                            .map(({ quantity, title }) => (quantity > 1 ? `${quantity} × ${title}` : title))
                            .join(', '),
                    }),
                ]),
                element('div', {}, [
                    element('div', { textContent: money(order.total, order.currency) }),
                    element('div', {
                        className: 'slate-quiet',
                        textContent: [stateOf(order), date(order.placed_at)].filter(Boolean).join(' · '),
                    }),
                ]),
            ]),
        );

        part('orders')[page === 1 ? 'replaceChildren' : 'append'](
            ...(meta.total === 0 ? [element('li', { textContent: messages.noOrders })] : rows),
        );

        const more = part<HTMLButtonElement>('more-orders');
        more.hidden = page >= meta.last_page;
        more.onclick = () => attempt(more, () => showOrders(page + 1));
    };

    const showRewards = (found: Rewards | null) => {
        part('rewards').hidden = found === null;

        if (!found) {
            return;
        }

        const count = (points: number) => points.toLocaleString();
        part('points').textContent = messages.points.replace('%s', count(found.points));
        const { standing, birthday, referral } = found;

        part('standing').hidden = standing === null;
        part('standing').textContent = [
            standing?.level &&
                messages.level.replace('%1$s', standing.level).replace('%2$s', count(standing.multiplier)),
            standing?.next &&
                messages.nextLevel
                    .replace('%1$s', money(standing.next.spend - standing.spent, found.currency))
                    .replace('%2$s', standing.next.name),
        ]
            .filter(Boolean)
            .join(' ');

        birthdayForm.hidden = birthday?.date !== '';
        part('birthday-points').textContent = messages.birthday.replace('%s', count(birthday?.points ?? 0));

        part('friends').hidden = referral === null;
        referralForm.hidden = !referral?.takes_code;
        part('code-to-share').textContent = referral
            ? [
                  messages.yourCode.replace('%s', referral.code),
                  referral.points > 0 && messages.forYou.replace('%s', count(referral.points)),
                  referral.friend_points > 0 && messages.forFriend.replace('%s', count(referral.friend_points)),
              ]
                  .filter(Boolean)
                  .join(' ')
            : '';

        part('offers').replaceChildren(
            ...found.rewards.map(({ id, name, points, amount }) => {
                const key = crypto.getRandomValues(new Uint32Array(4)).join('-');
                const missing = points - found.points;
                const why = missing > 0 ? messages.toGo.replace('%s', count(missing)) : messages.inStore;

                return element('li', {}, [
                    element('div', {}, [
                        element('div', { textContent: name }),
                        element('div', {
                            className: 'slate-quiet',
                            textContent: messages.takes.replace('%s', count(points)),
                        }),
                    ]),
                    missing > 0 || amount === 0
                        ? element('div', { className: 'slate-quiet', textContent: why })
                        : textButton(messages.redeem.replace('%s', money(amount, found.currency)), name, (button) =>
                              attempt(
                                  button,
                                  async () => {
                                      showRewards(await slate.account.redeem(id, key));
                                      await account.load();
                                  },
                                  messages.saved,
                              ),
                          ),
                ]);
            }),
        );
    };

    onSubmit(
        birthdayForm,
        async () => {
            const birthday = ['month', 'day'].map((name) => value(birthdayForm, name).padStart(2, '0')).join('-');
            showRewards(await slate.account.setBirthday(birthday));
        },
        messages.saved,
    );
    onSubmit(
        referralForm,
        async () => showRewards(await slate.account.enterReferral(value(referralForm, 'code'))),
        messages.saved,
    );

    const textsForm = part<HTMLFormElement>('texts-form');
    const stopTexts = part<HTMLButtonElement>('stop-texts');

    const showTexts = (found: Texts | null) => {
        part('texts').hidden = found === null;

        if (!found) {
            return;
        }

        const { status, phone, number, keyword, wording } = found;
        part('texts-status').textContent = {
            none: '',
            invited: messages.textsInvited.replace('%1$s', phone).replace('%2$s', keyword),
            joined: messages.textsJoined.replace('%s', phone),
            stopped: messages.textsStopped.replace('%1$s', phone).replace('%2$s', number),
        }[status];
        part('texts-wording').textContent = wording;
        textsForm.hidden = status === 'joined';
        stopTexts.hidden = status !== 'joined';
    };

    onSubmit(textsForm, async () => showTexts(await slate.account.requestTexts(value(textsForm, 'phone'))));
    stopTexts.addEventListener('click', () =>
        attempt(stopTexts, async () => showTexts(await slate.account.stopTexts())),
    );

    const codePhoneForm = part<HTMLFormElement>('code-phone-form');
    const codePhoneConfirm = part<HTMLFormElement>('code-phone-confirm');
    const removeCodePhone = part<HTMLButtonElement>('remove-code-phone');

    const showCodePhone = (found: CodePhone | null) => {
        part('code-phone').hidden = found === null;

        if (!found) {
            return;
        }

        const { phone, sent } = found;
        part('code-phone-status').textContent = sent
            ? messages.codePhoneSent
            : phone
              ? messages.codePhone.replace('%s', phone)
              : messages.noCodePhone;
        codePhoneForm.hidden = sent || phone !== '';
        codePhoneConfirm.hidden = !sent;
        removeCodePhone.hidden = sent || phone === '';
    };

    onSubmit(codePhoneForm, async () =>
        showCodePhone(await slate.account.requestCodePhone(value(codePhoneForm, 'phone'))),
    );
    onSubmit(codePhoneConfirm, async () => {
        showCodePhone(await slate.account.confirmCodePhone(value(codePhoneConfirm, 'code')));
        codePhoneConfirm.reset();
    });
    removeCodePhone.addEventListener('click', () =>
        attempt(removeCodePhone, async () => showCodePhone(await slate.account.removeCodePhone())),
    );

    const showOwnReviews = async () => {
        const { data } = await slate.account.reviews();
        part('own-reviews').hidden = data.length === 0;
        part('reviews').replaceChildren(
            ...data.map(({ id, product, rating, status }) =>
                element('li', {}, [
                    element('div', {}, [
                        link(productUrl(product.handle).href, product.title),
                        element('div', {
                            className: 'slate-quiet',
                            textContent: `${messages.stars.replace('%s', String(rating))} · ${messages[status]}`,
                        }),
                    ]),
                    textButton(messages.delete, product.title, (button) =>
                        attempt(button, async () => {
                            await slate.account.deleteReview(id);
                            await showOwnReviews();
                        }),
                    ),
                ]),
            ),
        );
    };

    const editAddress = (address?: SavedAddress) => {
        editing = address?.id;
        addressForm.reset();

        if (address) {
            for (const field of addressForm.querySelectorAll('input')) {
                const saved = address[field.name as keyof SavedAddress];

                if (typeof saved === 'boolean') {
                    field.checked = saved;
                } else {
                    field.value = String(saved);
                }
            }
        }

        addressForm.hidden = false;
        input(addressForm, 'first_name').focus();
    };

    const addressCard = (address: SavedAddress) => {
        const lines = [
            `${address.first_name} ${address.last_name}`,
            address.address1,
            address.address2,
            [address.city, address.region, address.postal_code].filter(Boolean).join(', '),
            address.country,
            address.is_default ? messages.default : '',
        ];

        return element('li', {}, [
            element(
                'address',
                {},
                lines.filter((line) => line.trim()).map((line) => element('div', { textContent: line })),
            ),
            textButton(messages.change, address.address1, () => editAddress(address)),
            textButton(messages.delete, address.address1, (button) =>
                attempt(button, () => account.deleteAddress(address.id)),
            ),
        ]);
    };

    part('new-address').addEventListener('click', () => editAddress());
    part('cancel-address').addEventListener('click', () => {
        addressForm.hidden = true;
    });
    onSubmit(
        addressForm,
        async () => {
            const field = (name: string) => value(addressForm, name);
            await account.saveAddress(
                {
                    first_name: field('first_name'),
                    last_name: field('last_name'),
                    address1: field('address1'),
                    address2: field('address2'),
                    city: field('city'),
                    region: field('region'),
                    postal_code: field('postal_code'),
                    country: field('country'),
                    phone: field('phone'),
                    is_default: input(addressForm, 'is_default').checked,
                },
                editing,
            );
            addressForm.hidden = true;
        },
        messages.saved,
    );
    onSubmit(
        profileForm,
        () =>
            account.update({
                first_name: value(profileForm, 'first_name'),
                last_name: value(profileForm, 'last_name'),
                phone: value(profileForm, 'phone'),
                accepts_marketing: input(profileForm, 'accepts_marketing').checked,
            }),
        messages.saved,
    );

    account.subscribe(() => {
        const { account: found, ready, busy } = account.getState();

        if (!ready || busy) {
            return;
        }

        part('loading').hidden = true;
        part('guest').hidden = found !== null;
        part('customer').hidden = found === null;

        if (!found) {
            shownFor = '';

            return;
        }

        part('who').textContent = found.email;
        part('credit').hidden = found.store_credit === 0;
        part('credit').textContent = messages.credit.replace('%s', money(found.store_credit, found.currency));
        part('addresses').replaceChildren(
            ...(found.addresses.length > 0
                ? found.addresses.map(addressCard)
                : [element('li', { textContent: messages.noAddresses })]),
        );

        // What someone is typing in their details stays when an address changes...
        if (shownFor !== found.email) {
            shownFor = found.email;
            input(profileForm, 'first_name').value = found.first_name;
            input(profileForm, 'last_name').value = found.last_name;
            input(profileForm, 'phone').value = found.phone;
            input(profileForm, 'accepts_marketing').checked = found.accepts_marketing;
            input(textsForm, 'phone').value = found.phone;
            input(codePhoneForm, 'phone').value = found.phone;
            Promise.all([
                showOrders(1),
                showOwnReviews(),
                slate.account.rewards().then(showRewards),
                slate.account.texts().then(showTexts),
                slate.account.codePhone().then(showCodePhone),
            ]).catch((error) => say(message, explain(error), true));
        }
    });

    account.load().catch((error) => {
        part('loading').hidden = true;
        say(message, explain(error), true);
    });
}
