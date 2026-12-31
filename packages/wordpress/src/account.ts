import type {
    CodePhone,
    CreditChange,
    Order,
    Page,
    Repair,
    Rewards,
    SavedAddress,
    Texts,
} from '@slate-commerce/storefront';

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
                    ...order.parcels.map(({ company, number, url, sent_at: sentAt }) =>
                        element('div', { className: 'slate-quiet' }, [
                            [messages.sentOn.replace('%s', date(sentAt)), [company, number].filter(Boolean).join(' ')]
                                .filter(Boolean)
                                .join(', '),
                            ...(url ? [' · ', link(url, messages.track)] : []),
                        ]),
                    ),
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

    interface Line {
        title: string;
        url?: string;
        about?: string[];
        facts: (string | false)[];
    }

    const quiet = (textContent: string) => element('div', { className: 'slate-quiet', textContent });

    /** Fills a list that only shows for customers who have something in it. */
    const showHistory = async <P extends Page<unknown>>(
        name: string,
        load: (params: { page: number }) => Promise<P>,
        describe: (row: P['data'][number]) => Line,
        page = 1,
    ): Promise<P> => {
        const found = await load({ page });
        part(name).hidden = found.meta.total === 0;
        part(`${name}-rows`)[page === 1 ? 'replaceChildren' : 'append'](
            ...found.data.map(describe).map(({ title, url, about = [], facts }) =>
                element('li', {}, [
                    element('div', {}, [
                        url ? link(url, title) : element('div', { textContent: title }),
                        ...about.filter(Boolean).map(quiet),
                    ]),
                    element(
                        'div',
                        {},
                        facts.filter((fact) => fact !== false && fact !== '').map((fact) => quiet(String(fact))),
                    ),
                ]),
            ),
        );

        const more = part<HTMLButtonElement>(`more-${name}`);
        more.hidden = page >= found.meta.last_page;
        more.onclick = () => attempt(more, () => showHistory(name, load, describe, page + 1));

        return found;
    };

    const fill = (text: string, ...values: string[]) =>
        values.reduce((filled, value, index) => filled.replace(`%${index + 1}$s`, value).replace('%s', value), text);
    const several = (quantity: number, title: string) => (quantity > 1 ? `${quantity} × ${title}` : title);

    const showSubscriptions = () =>
        showHistory('subscriptions', slate.account.subscriptions, (subscription) => ({
            title: subscription.items.map(({ quantity, title }) => several(quantity, title)).join(', '),
            url: subscription.url,
            facts: [
                `${money(subscription.subtotal, subscription.currency)} ${subscription.every}`,
                subscription.needs_card
                    ? messages.cardDeclined
                    : {
                          active: fill(messages.nextOrder, date(subscription.next_at)),
                          paused: messages.paused,
                          canceled: messages.canceled,
                      }[subscription.status],
            ],
        }));

    const repairStates: Record<Repair['status'], string> = {
        received: messages.repairReceived,
        estimated: messages.repairEstimated,
        working: messages.repairWorking,
        waiting_for_parts: messages.repairWaiting,
        ready: messages.repairReady,
        picked_up: messages.repairPickedUp,
        canceled: messages.canceled,
    };
    const showRepairs = () =>
        showHistory('repairs', slate.account.repairs, (repair) => ({
            title: repair.device,
            url: repair.url,
            about: [repair.problem, fill(messages.repairNumber, repair.number, date(repair.created_at))],
            facts: [
                repair.total !== null && money(repair.total, repair.currency),
                repairStates[repair.status],
                repair.amount_due > 0 && fill(messages.payNow, money(repair.amount_due, repair.currency)),
            ],
        }));

    const showTickets = () =>
        showHistory('tickets', slate.account.tickets, (booking) => ({
            title: booking.title,
            url: booking.url,
            about: [
                new Date(booking.starts_at).toLocaleString(document.documentElement.lang || undefined, {
                    dateStyle: 'full',
                    timeStyle: 'short',
                    timeZone: booking.time_zone,
                }),
                booking.place,
            ],
            facts: [
                booking.canceled ? messages.canceled : fill(messages.tickets, String(booking.tickets)),
                booking.over && !booking.canceled && messages.over,
            ],
        }));

    const showTradeIns = () =>
        showHistory('trade-ins', slate.account.tradeIns, (trade) => ({
            title: fill(messages.tradeIn, trade.number),
            about: trade.items.map(
                ({ quantity, title, condition }) => several(quantity, title) + (condition && ` (${condition})`),
            ),
            facts: [
                trade.status === 'accepted'
                    ? money(trade.total, trade.currency)
                    : fill(messages.offer, money(trade.credit, trade.currency), money(trade.cash, trade.currency)),
                {
                    offered: messages.ourOffer,
                    accepted: { '': '', cash: messages.inCash, credit: messages.inCredit, check: messages.byCheck }[
                        trade.payout
                    ],
                    declined: messages.declined,
                }[trade.status],
                date(trade.decided_at ?? trade.created_at),
            ],
        }));

    const showConsignments = async () => {
        const found = await showHistory('consignments', slate.account.consignments, (consignment) => ({
            title: fill(messages.consignment, consignment.number),
            about: consignment.items.map(({ quantity, title, sold, returned, share_percent: share }) => {
                const left = quantity - sold - returned;
                const parts = [
                    left > 0 && fill(messages.onSale, String(left)),
                    sold > 0 && fill(messages.sold, String(sold)),
                    returned > 0 && fill(messages.back, String(returned)),
                ];

                return `${several(quantity, title)}: ${parts.filter(Boolean).join(', ')}. ${fill(messages.share, `${share}%`)}`;
            }),
            facts: [
                fill(
                    messages.onSaleUntil,
                    // The last day ends in UTC, wherever the customer is.
                    new Date(consignment.ends_at).toLocaleDateString(document.documentElement.lang || undefined, {
                        dateStyle: 'long',
                        timeZone: 'UTC',
                    }),
                ),
            ],
        }));
        part('owed').textContent =
            found.owed === 0
                ? messages.owedNothing
                : fill(messages.owed, money(found.owed, found.currency), money(found.payable, found.currency));
    };

    const reasons: Record<CreditChange['kind'], string> = {
        trade_in: messages.creditTradeIn,
        consignment: messages.creditConsignment,
        order: messages.creditOrder,
        released: messages.creditReleased,
        refund: messages.creditRefund,
        used: messages.creditUsed,
        adjusted: messages.creditAdjusted,
        reward: messages.creditReward,
    };
    const showStoreCredit = () =>
        showHistory('store-credit', slate.account.storeCredit, (change) => ({
            title: reasons[change.kind],
            facts: [
                (change.amount > 0 ? '+' : '') + money(change.amount, account.getState().account?.currency ?? 'USD'),
                date(change.happened_at),
            ],
        }));

    const limitsOf = (limits: Rewards['rewards'][number] | Rewards['coupons'][number], currency: string) =>
        [
            limits.applies_to.length > 0 &&
                messages.goodFor.replace('%s', () => limits.applies_to.map(({ name }) => name).join(', ')),
            limits.highest_price > 0 && messages.highestPrice.replace('%s', money(limits.highest_price, currency)),
            limits.most_off > 0 && messages.mostOff.replace('%s', money(limits.most_off, currency)),
        ]
            .filter(Boolean)
            .join('. ');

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
            ...found.rewards.map((reward) => {
                const { id, name, points, amount, gives } = reward;
                const key = crypto.getRandomValues(new Uint32Array(4)).join('-');
                const missing = points - found.points;
                const why = missing > 0 ? messages.toGo.replace('%s', count(missing)) : messages.inStore;

                return element('li', {}, [
                    element('div', {}, [
                        element('div', { textContent: name }),
                        element('div', {
                            className: 'slate-quiet',
                            textContent: [messages.takes.replace('%s', count(points)), limitsOf(reward, found.currency)]
                                .filter(Boolean)
                                .join('. '),
                        }),
                    ]),
                    missing > 0 || gives === ''
                        ? element('div', { className: 'slate-quiet', textContent: why })
                        : textButton(
                              gives === 'credit'
                                  ? messages.redeem.replace('%s', money(amount, found.currency))
                                  : messages.getCoupon,
                              name,
                              (button) =>
                                  attempt(
                                      button,
                                      async () => {
                                          showRewards(await slate.account.redeem(id, key));
                                          await account.load();
                                          await showStoreCredit();
                                      },
                                      gives === 'credit' ? messages.saved : messages.gotCoupon,
                                  ),
                          ),
                ]);
            }),
        );

        part('coupons').hidden = found.coupons.length === 0;
        part('coupon-list').replaceChildren(
            ...found.coupons.map((coupon) =>
                element('li', {}, [
                    element('div', {}, [
                        element('div', { textContent: coupon.name }),
                        element('div', {
                            className: 'slate-quiet',
                            textContent: [
                                messages.couponCode.replace('%s', coupon.code),
                                limitsOf(coupon, found.currency),
                            ]
                                .filter(Boolean)
                                .join('. '),
                        }),
                    ]),
                    textButton(messages.giveBack, coupon.name, (button) =>
                        attempt(
                            button,
                            async () => showRewards(await slate.account.returnCoupon(coupon.id)),
                            messages.saved,
                        ),
                    ),
                ]),
            ),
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
                showSubscriptions(),
                showRepairs(),
                showTickets(),
                showTradeIns(),
                showConsignments(),
                showStoreCredit(),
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
