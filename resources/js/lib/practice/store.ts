import type { Person } from '@/components/lookups';
import type { Repair, RepairItem } from '@/lib/repairs';
import type { TradeIn, TradeInItem } from '@/lib/trade-ins';
import { worth } from '@/lib/trade-ins';
import type Dashboard from '@/pages/Admin/Dashboard';
import type InventoryIndex from '@/pages/Admin/Inventory/Index';
import type InventoryShow from '@/pages/Admin/Inventory/Show';
import type OrdersIndex from '@/pages/Admin/Orders/Index';
import type OrdersShow from '@/pages/Admin/Orders/Show';
import type ProductsEdit from '@/pages/Admin/Products/Edit';
import type ProductsIndex from '@/pages/Admin/Products/Index';
import type RepairsIndex from '@/pages/Admin/Repairs/Index';
import type RepairsShow from '@/pages/Admin/Repairs/Show';
import type StaffIndex from '@/pages/Admin/Staff/Index';
import type TradeInsIndex from '@/pages/Admin/TradeIns/Index';
import type TradeInsShow from '@/pages/Admin/TradeIns/Show';
import type { Address, Box, Customer, Location, Order, OrderItem, Paginated, ProductInput, Variant } from '@/types';

// A made-up store that answers the admin's own pages, so that people can
// practice on them. Everything in it is in the browser. Its types come from the
// pages, so that a page that changes doesn't leave it behind.

type PropsOf<Page extends (props: never) => unknown> = Parameters<Page>[0];

interface Pages {
    'Admin/Dashboard': PropsOf<typeof Dashboard>;
    'Admin/Inventory/Index': PropsOf<typeof InventoryIndex>;
    'Admin/Inventory/Show': PropsOf<typeof InventoryShow>;
    'Admin/Orders/Index': PropsOf<typeof OrdersIndex>;
    'Admin/Orders/Show': PropsOf<typeof OrdersShow>;
    'Admin/Products/Edit': PropsOf<typeof ProductsEdit>;
    'Admin/Products/Index': PropsOf<typeof ProductsIndex>;
    'Admin/Repairs/Index': PropsOf<typeof RepairsIndex>;
    'Admin/Repairs/Show': PropsOf<typeof RepairsShow>;
    'Admin/Staff/Index': PropsOf<typeof StaffIndex>;
    'Admin/TradeIns/Index': PropsOf<typeof TradeInsIndex>;
    'Admin/TradeIns/Show': PropsOf<typeof TradeInsShow>;
}

type PageOf = { [Name in keyof Pages]: { component: Name; props: Pages[Name] } }[keyof Pages];

/** A page, and the address it has in the real admin. */
export type View = PageOf & { path: string };

export type Reply =
    | { view: View; flash?: string }
    | { json: unknown; slow?: boolean }
    | { errors: Record<string, string> };

type Movement = Pages['Admin/Inventory/Show']['movements']['data'][number];
type Member = Pages['Admin/Staff/Index']['users'][number];

/** Everything that the practice store knows. It has to survive JSON. */
export interface World {
    orders: Order[];
    variants: (Variant & { product_type: string })[];
    products: ProductInput[];
    movements: (Movement & { variant_id: number })[];
    customers: Customer[];
    tradeIns: TradeIn[];
    repairs: Repair[];
    staff: Member[];
    currency: string;
    /** Who practices. */
    me: { id: number; name: string; email: string };
}

/** No real store ever gets this far, so a link that leaks out finds nothing. */
const far = 9_000_000_000;
export const id = (n: number) => far + n;

const nextId = (...lists: { id: number }[][]) => Math.max(id(100), ...lists.flat().map((each) => each.id)) + 1;
const hoursAgo = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString();
const now = () => hoursAgo(0);

export const orderIds = { parcel: id(1), byHand: id(2), broken: id(3) };
const mug = id(11);
const candle = id(12);
const notebook = id(13);
const handheld = id(14);
export const variantIds = { mug, candle, notebook, handheld };

const location: Location = {
    id: id(1),
    name: 'The shop',
    sells_online: true,
    position: 0,
    address: address('Practice', 'Store', '12 Main St', 'Hudsonville', 'MI', '49426'),
};

export const boxes: Box[] = [
    { id: id(1), name: 'Small box', length: 6, width: 6, height: 4, unit: 'in', weight_grams: 90 },
    { id: id(2), name: 'Medium box', length: 10, width: 8, height: 6, unit: 'in', weight_grams: 180 },
    { id: id(3), name: 'Large box', length: 16, width: 12, height: 10, unit: 'in', weight_grams: 380 },
];

const rates = [
    { ref: 'ground', carrier: 'USPS', service: 'Ground Advantage', amount: 640, days: 4 },
    { ref: 'priority', carrier: 'USPS', service: 'Priority Mail', amount: 985, days: 2 },
    { ref: 'ups', carrier: 'UPS', service: 'Ground', amount: 1120, days: 3 },
].map((rate) => ({ ...rate, provider: 'practice', currency: 'USD', test: false }));

function address(first: string, last: string, street: string, city: string, region: string, zip: string): Address {
    return {
        first_name: first,
        last_name: last,
        company: '',
        address1: street,
        address2: '',
        city,
        region,
        postal_code: zip,
        country: 'US',
        phone: '',
    };
}

function customer(n: number, first: string, last: string, phone: string): Customer {
    return {
        id: id(n),
        email: `${first.toLowerCase()}@example.com`,
        first_name: first,
        last_name: last,
        phone,
        addresses: [],
        accepts_marketing: false,
        note: '',
        tags: [],
        signed_in_at: null,
        store_credit: 0,
        created_at: hoursAgo(2000),
    };
}

function orderItem(
    n: number,
    title: string,
    variant: string,
    sku: string,
    price: number,
    quantity: number,
    grams: number,
): OrderItem {
    return {
        id: id(n),
        properties: [],
        title,
        variant_title: variant,
        sku,
        price,
        quantity,
        discount: 0,
        tax: 0,
        total: price * quantity,
        plan: null,
        requires_shipping: true,
        weight_grams: grams,
        fulfilled_quantity: 0,
        removed_quantity: 0,
        returned_quantity: 0,
        made_quantity: 0,
    };
}

function order(
    n: number,
    number: string,
    buyer: Customer,
    to: Address,
    items: OrderItem[],
    hours: number,
    currency: string,
): Order {
    const subtotal = items.reduce((sum, item) => sum + item.price * item.quantity, 0);
    const [shipping, tax] = [795, Math.round(subtotal * 0.06)];
    const total = subtotal + shipping + tax;

    return {
        id: id(n),
        number,
        source: 'online',
        store_id: id(1),
        status: 'open',
        origin: '',
        origin_place: '',
        external_number: '',
        external_buyer: '',
        external_url: '',
        email: buyer.email ?? '',
        currency,
        subtotal,
        discount_total: 0,
        discounts: [],
        tax_lines: [{ id: id(n), name: 'Sales tax', amount: tax }],
        payments: [
            { id: id(n), provider: 'stripe', status: 'paid', amount: total, created_at: hoursAgo(hours), note: '' },
        ],
        shipping_total: shipping,
        shipping_method: 'Standard',
        tax_total: tax,
        taxes_included: false,
        total,
        tip_total: 0,
        refunded_total: 0,
        payment_status: 'paid',
        fulfillment_status: 'unfulfilled',
        attention: '',
        note: '',
        placed_at: hoursAgo(hours),
        po_number: '',
        text_phone: '',
        subscription_id: null,
        due_at: null,
        customer_id: buyer.id,
        tax_exempt: false,
        tax_certificate: '',
        shipping_address: to,
        billing_address: null,
        items,
        fulfillments: [],
        labels: [],
        refunds: [],
    };
}

function product(
    n: number,
    title: string,
    type: string,
    image: string,
    sku: string,
    price: number,
    grams: number,
): ProductInput {
    return {
        id: id(n),
        title,
        handle: sku.toLowerCase(),
        description: '',
        status: 'active',
        vendor: 'Practice Goods',
        product_type: type,
        tax_code: null,
        condition: '',
        tags: [],
        options: [],
        metafields: {},
        seo_title: '',
        seo_description: '',
        media: image
            ? [{ url: image, alt: title, loops: false, cover_url: '', thumbnail_url: image, video: null }]
            : [],
        variants: [blankVariant({ id: id(n), sku, price, weight_grams: grams })],
        collection_ids: [],
        store_ids: [],
        plan_ids: [],
        subscription_only: false,
    };
}

function blankVariant(values: Partial<ProductInput['variants'][number]> = {}): ProductInput['variants'][number] {
    return {
        id: 0,
        sku: '',
        barcode: '',
        price: 0,
        compare_at_price: null,
        option_values: [],
        track_inventory: true,
        made_to_order: false,
        requires_shipping: true,
        taxable: true,
        weight_grams: 0,
        one_of_a_kind: false,
        photos: null,
        image_url: '',
        downloads: null,
        bundle: null,
        ...values,
    };
}

function stocked(from: ProductInput, onHand: number, committed: number): World['variants'][number][] {
    return from.variants.map((variant) => ({
        ...variant,
        title: variant.option_values.join(' / ') || 'Default',
        product_type: from.product_type,
        product: { ...from, variants: [] },
        levels: [{ id: variant.id, location_id: location.id, on_hand: onHand, committed, location }],
    }));
}

export function newWorld(me: World['me'], currency: string): World {
    const customers = [
        customer(1, 'Robin', 'Vale', '616 555 0101'),
        customer(2, 'Sam', 'Okafor', '616 555 0102'),
        customer(3, 'Noor', 'Haddad', '616 555 0103'),
    ] as const;
    const products = [
        product(11, 'Enamel camp mug', 'Mugs', '/demo/mug.svg', 'MUG-CAMP', 1800, 340),
        product(12, 'Cedar candle', 'Candles', '/demo/candle.svg', 'CANDLE-CEDAR', 2200, 410),
        product(13, 'Dotted notebook', 'Stationery', '/demo/notebook.svg', 'NOTE-DOT', 1400, 260),
        product(14, 'Pocket Player handheld', 'Consoles', '', 'POCKET-USED', 8000, 300),
    ] as const;
    const mugs = (n: number, quantity: number) => orderItem(n, 'Enamel camp mug', '', 'MUG-CAMP', 1800, quantity, 340);
    const sent = order(
        3,
        '#1039',
        customers[2],
        address('Noor', 'Haddad', '9 Elm Ct', 'Zeeland', 'MI', '49464'),
        [mugs(5, 2)],
        120,
        currency,
    );

    return {
        currency,
        me,
        customers: [...customers],
        products: [...products],
        variants: [
            ...stocked(products[0], 12, 2),
            ...stocked(products[1], 6, 1),
            ...stocked(products[2], 20, 1),
            ...stocked(products[3], 1, 0),
        ],
        movements: [],
        orders: [
            order(
                1,
                '#1042',
                customers[0],
                address('Robin', 'Vale', '410 Cherry St SE', 'Grand Rapids', 'MI', '49503'),
                [mugs(1, 2), orderItem(2, 'Dotted notebook', '', 'NOTE-DOT', 1400, 1, 260)],
                1,
                currency,
            ),
            order(
                2,
                '#1041',
                customers[1],
                address('Sam', 'Okafor', '77 Lakeshore Dr', 'Holland', 'MI', '49424'),
                [orderItem(3, 'Cedar candle', '', 'CANDLE-CEDAR', 2200, 1, 410)],
                3,
                currency,
            ),
            {
                ...sent,
                ...markSent(
                    sent,
                    { tracking_company: 'USPS', service: 'Priority Mail', tracking_number: '9400 1000 0000 1039' },
                    'Alex',
                ),
            },
        ],
        tradeIns: [],
        repairs: [],
        staff: [member(me.id, me.name, me.email, 'owner'), member(id(2), 'Alex Kim', 'alex@example.com', 'manager')],
    };
}

function member(memberId: number, name: string, email: string, has: string): Member {
    return { id: memberId, name, email, has, mine: false, store_ids: null, invited_at: null, second_step: false };
}

interface Shipment {
    tracking_company: string;
    service: string;
    tracking_number: string;
}

/** What changes about an order when all of it leaves. */
function markSent(of: Order, shipment: Shipment, by: string): Partial<Order> {
    return {
        fulfillment_status: 'fulfilled',
        status: 'completed',
        items: of.items.map((item) => ({ ...item, fulfilled_quantity: item.quantity })),
        fulfillments: [
            {
                id: nextId(of.fulfillments),
                status: 'sent',
                ...shipment,
                tracking_url: '',
                items: of.items.map((item) => ({
                    order_item_id: item.id,
                    quantity: item.quantity - item.fulfilled_quantity,
                })),
                created_at: now(),
                user: { name: by },
            },
        ],
    };
}

function pageOf<T>(data: T[]): Paginated<T> {
    return { data, current_page: 1, last_page: 1, total: data.length, prev_page_url: null, next_page_url: null };
}

const matches = (search: string, ...texts: (string | null)[]) =>
    texts.some((text) => text?.toLowerCase().includes(search.trim().toLowerCase()));

type Input = Record<string, unknown>;

interface Asked {
    world: World;
    /** The number in the address, if it has one. */
    id: number;
    query: URLSearchParams;
    input: Input;
}

type Answer = (asked: Asked) => Reply | null;

const routes: [method: string, path: RegExp, answer: Answer][] = [
    ['get', /^\/admin$/, ({ world }) => ({ view: homePage(world) })],

    ['get', /^\/admin\/orders$/, ({ world, query }) => ({ view: ordersPage(world, query) })],
    ['get', /^\/admin\/orders\/(\d+)$/, ({ world, id: of }) => orderReply(world, of)],
    [
        'put',
        /^\/admin\/orders\/(\d+)$/,
        ({ world, id: of, input }) => {
            change(world.orders, of, () => ({ note: text(input.note) }));

            return orderReply(world, of, 'Order saved.');
        },
    ],
    [
        'post',
        /^\/admin\/orders\/(\d+)\/label-quotes$/,
        ({ world }) => ({
            json: { id: 'practice', rates: rates.map((rate) => ({ ...rate, currency: world.currency })), problems: [] },
            slow: true,
        }),
    ],
    ['post', /^\/admin\/orders\/(\d+)\/labels$/, buyLabel],
    [
        'post',
        /^\/admin\/orders\/(\d+)\/fulfillments$/,
        ({ world, id: of, input }) => {
            const shipment = {
                tracking_company: text(input.tracking_company),
                service: text(input.service),
                tracking_number: text(input.tracking_number),
            };
            ship(world, of, shipment);

            return orderReply(world, of, 'Marked as sent. The customer gets an email.');
        },
    ],
    ['post', /^\/admin\/orders\/(\d+)\/refunds$/, refund],

    [
        'get',
        /^\/admin\/inventory$/,
        ({ world, query }) => {
            const search = query.get('search') ?? '';
            const found = world.variants.filter((v) => matches(search, v.product?.title ?? '', v.sku));

            return {
                view: {
                    path: '/admin/inventory',
                    component: 'Admin/Inventory/Index',
                    props: { variants: pageOf(found), locations: [location], filters: { search } },
                },
            };
        },
    ],
    [
        'get',
        /^\/admin\/inventory\/(\d+)$/,
        ({ world, id: of }) => {
            const variant = world.variants.find((v) => v.id === of);

            return (
                (variant && {
                    view: {
                        path: `/admin/inventory/${of}`,
                        component: 'Admin/Inventory/Show',
                        props: { variant, movements: pageOf(world.movements.filter((m) => m.variant_id === of)) },
                    },
                }) ??
                null
            );
        },
    ],
    [
        'put',
        /^\/admin\/inventory$/,
        (asked) => {
            const { world, input } = asked;
            move(world, Number(input.variant_id), Number(input.on_hand), 0, 'counted', text(input.reason));

            const reply = answer(world, 'get', '/admin/inventory', {});

            return reply && 'view' in reply ? { ...reply, flash: 'Stock updated.' } : reply;
        },
    ],

    [
        'get',
        /^\/admin\/products$/,
        ({ world, query }) => {
            const filters = { search: query.get('search') ?? '', status: query.get('status') ?? '', store_id: 0 };
            const found = world.products.filter(
                (p) => matches(filters.search, p.title) && (!filters.status || p.status === filters.status),
            );
            const available = Object.fromEntries(
                world.variants.map((v) => [v.id, (v.levels?.[0]?.on_hand ?? 0) - (v.levels?.[0]?.committed ?? 0)]),
            );

            return {
                view: {
                    path: '/admin/products',
                    component: 'Admin/Products/Index',
                    props: {
                        products: pageOf(
                            found.map((p) => ({ ...p, variants: p.variants.map((v) => ({ ...v, title: 'Default' })) })),
                        ),
                        available,
                        filters,
                    },
                },
            };
        },
    ],
    [
        'get',
        /^\/admin\/products\/create$/,
        () => ({
            view: productPage({
                ...product(0, '', '', '', '', 0, 0),
                id: 0,
                status: 'draft',
                vendor: '',
                variants: [blankVariant()],
            }),
        }),
    ],
    [
        'get',
        /^\/admin\/products\/(\d+)$/,
        ({ world, id: of }) => {
            const found = world.products.find((p) => p.id === of);

            return found ? { view: productPage(found) } : null;
        },
    ],
    ['post', /^\/admin\/products$/, saveProduct],
    ['put', /^\/admin\/products\/(\d+)$/, saveProduct],

    [
        'get',
        /^\/admin\/lookups\/variants$/,
        ({ world, query }) => ({
            json: {
                data: world.variants
                    .filter((v) => matches(query.get('search') ?? '', v.product?.title ?? '', v.sku))
                    .map((v) => ({
                        id: v.id,
                        product_id: v.product?.id,
                        title: v.product?.title,
                        variant: '',
                        sku: v.sku,
                        product_type: v.product_type,
                        status: 'active',
                        price: v.price,
                        on_hand: v.levels?.[0]?.on_hand ?? 0,
                        offer: null,
                    })),
            },
        }),
    ],
    [
        'get',
        /^\/admin\/lookups\/customers$/,
        ({ world, query }) => {
            const search = query.get('search') ?? '';

            return {
                json: {
                    data: world.customers
                        .filter((c) => matches(search, `${c.first_name} ${c.last_name}`, c.email, c.phone))
                        .map(personFrom),
                },
            };
        },
    ],
    [
        'post',
        /^\/admin\/lookups\/customers$/,
        ({ world, input }) => {
            const added = {
                ...customer(0, '', '', text(input.phone)),
                id: nextId(world.customers),
                first_name: text(input.first_name),
                last_name: text(input.last_name),
                email: text(input.email) || null,
            };
            world.customers.push(added);

            return { json: personFrom(added) };
        },
    ],

    [
        'get',
        /^\/admin\/trade-ins$/,
        ({ world }) => ({
            view: {
                path: '/admin/trade-ins',
                component: 'Admin/TradeIns/Index',
                props: {
                    trade_ins: pageOf([...world.tradeIns].reverse()),
                    filters: { search: '', status: '', store_id: 0 },
                    rates: tradeRates,
                },
            },
        }),
    ],
    ['get', /^\/admin\/trade-ins\/create$/, ({ world }) => ({ view: tradeInPage(world, null) })],
    ['get', /^\/admin\/trade-ins\/(\d+)$/, ({ world, id: of }) => tradeInReply(world, of)],
    ['post', /^\/admin\/trade-ins$/, saveTradeIn],
    ['put', /^\/admin\/trade-ins\/(\d+)$/, saveTradeIn],
    ['post', /^\/admin\/trade-ins\/(\d+)\/decision$/, decide],

    ['get', /^\/admin\/guides\/matches$/, () => ({ json: { guides: [], lessons: [] } })],
    [
        'get',
        /^\/admin\/repairs$/,
        ({ world }) => ({
            view: {
                path: '/admin/repairs',
                component: 'Admin/Repairs/Index',
                props: {
                    repairs: pageOf([...world.repairs].reverse()),
                    supplied: [],
                    filters: { search: '', status: '', store_id: 0 },
                },
            },
        }),
    ],
    ['get', /^\/admin\/repairs\/create$/, ({ world }) => ({ view: repairPage(world, null) })],
    ['get', /^\/admin\/repairs\/(\d+)$/, ({ world, id: of }) => repairReply(world, of)],
    ['post', /^\/admin\/repairs$/, saveRepair],
    ['put', /^\/admin\/repairs\/(\d+)$/, saveRepair],
    [
        'put',
        /^\/admin\/repairs\/(\d+)\/status$/,
        ({ world, id: of, input }) => {
            change(world.repairs, of, () => ({ status: input.status as Repair['status'] }));

            return repairReply(world, of, 'Status changed.');
        },
    ],
    [
        'post',
        /^\/admin\/repairs\/(\d+)\/payments$/,
        ({ world, id: of, input }) => {
            change(world.repairs, of, ({ payments }) => ({
                payments: [
                    ...payments,
                    {
                        id: nextId(payments),
                        order_id: null,
                        method: input.method as Repair['payments'][number]['method'],
                        amount: Number(input.amount),
                        note: text(input.note),
                        paid_at: now(),
                    },
                ],
            }));

            return repairReply(world, of, 'Payment saved.');
        },
    ],

    ['get', /^\/admin\/staff$/, ({ world }) => ({ view: staffPage(world) })],
    [
        'post',
        /^\/admin\/staff$/,
        ({ world, input }) => {
            if (world.staff.some(({ email }) => email === input.email)) {
                return { errors: { email: 'Someone already has this email address.' } };
            }

            world.staff.push({
                ...member(nextId(world.staff), String(input.name), String(input.email), String(input.role)),
                mine: true,
                invited_at: input.password ? null : now(),
            });

            return { view: staffPage(world), flash: 'Staff member saved.' };
        },
    ],
    [
        'delete',
        /^\/admin\/staff\/(\d+)$/,
        ({ world, id: of }) => {
            world.staff = world.staff.filter((each) => each.id !== of);

            return { view: staffPage(world), flash: 'Staff member removed.' };
        },
    ],
];

/** What the practice store says to a request, or null when it doesn't have that page. */
export function answer(world: World, method: string, address: string, input: Input): Reply | null {
    const [path = '', query = ''] = address.split('?');

    for (const [verb, pattern, reply] of routes) {
        const found = verb === method.toLowerCase() && pattern.exec(path);

        if (found) {
            return reply({ world, id: Number(found[1] ?? 0), query: new URLSearchParams(query), input });
        }
    }

    return null;
}

/** What someone typed in a field, or nothing. */
const text = (value: unknown) => (typeof value === 'string' || typeof value === 'number' ? String(value) : '');

function change<T extends { id: number }>(list: T[], of: number, edit: (now: T) => Partial<T>) {
    const at = list.findIndex((each) => each.id === of);

    if (at >= 0) {
        list[at] = { ...list[at]!, ...edit(list[at]!) };
    }
}

function homePage({ orders, variants }: World): View {
    return {
        path: '/admin',
        component: 'Admin/Dashboard',
        props: {
            summary: {
                sales: orders.reduce((sum, each) => sum + each.total - each.refunded_total, 0),
                orders: orders.length,
                unfulfilled: orders.filter((each) => each.fulfillment_status !== 'fulfilled').length,
                overdue: 0,
                attention: 0,
                low_stock: variants.filter((v) => (v.levels?.[0]?.on_hand ?? 0) <= 3).length,
                problems: 0,
                reviews: 0,
                applications: 0,
            },
            filters: { store_id: 0 },
            recent: orders,
        },
    };
}

function ordersPage({ orders }: World, query: URLSearchParams): View {
    const get = (name: string) => query.get(name) ?? '';
    const filters = {
        search: get('search'),
        payment: get('payment'),
        status: get('status'),
        fulfillment: get('fulfillment'),
        source: get('source'),
        store_id: 0,
    };
    const found = orders.filter(
        (each) =>
            matches(filters.search, each.number, each.email) &&
            (!filters.status || each.status === filters.status) &&
            (!filters.payment || each.payment_status === filters.payment) &&
            (!filters.fulfillment || each.fulfillment_status === filters.fulfillment) &&
            (!filters.source || each.source === filters.source),
    );

    const sources = [{ id: 'online', name: 'Online store' }];

    return {
        path: '/admin/orders',
        component: 'Admin/Orders/Index',
        props: { orders: pageOf(found), filters, sources },
    };
}

function orderReply(world: World, of: number, flash?: string): Reply | null {
    const found = world.orders.find((each) => each.id === of);

    return found
        ? {
              flash,
              view: {
                  path: `/admin/orders/${of}`,
                  component: 'Admin/Orders/Show',
                  props: {
                      order: found,
                      desk: {
                          sells: true,
                          locations: [{ id: location.id, name: location.name, address: location.address! }],
                          boxes,
                      },
                      prints: { on: false, printable: false, jobs: [] },
                  },
              },
          }
        : null;
}

/** Changes what is on the shelf and what is promised, and writes down why. */
function move(world: World, of: number, onHand: number, committed: number, kind: string, reason: string, by?: Order) {
    change(world.variants, of, ({ levels = [] }) => {
        const [level] = levels;

        if (!level) {
            return {};
        }

        world.movements.unshift({
            id: nextId(world.movements),
            variant_id: of,
            on_hand_delta: onHand - level.on_hand,
            committed_delta: committed,
            kind,
            reason,
            source: 'Slate',
            created_at: now(),
            location,
            order: by ? { id: by.id, number: by.number } : null,
            user: { name: world.me.name },
        });

        return { levels: [{ ...level, on_hand: onHand, committed: level.committed + committed }] };
    });
}

function ship(world: World, of: number, shipment: Shipment) {
    change(world.orders, of, (sending) => {
        for (const item of sending.items) {
            const variant = world.variants.find(({ sku }) => sku === item.sku);
            const onHand = variant?.levels?.[0]?.on_hand ?? 0;

            if (variant) {
                move(world, variant.id, onHand - item.quantity, -item.quantity, 'sent', '', sending);
            }
        }

        return markSent(sending, shipment, world.me.name);
    });
}

function buyLabel({ world, id: of, input }: Asked): Reply | null {
    const rate = rates.find(({ ref }) => ref === input.rate);

    if (!rate) {
        return { errors: { rate: 'Choose a service first.' } };
    }

    const tracking = '9400 1000 0000 1042';
    ship(world, of, { tracking_company: rate.carrier, service: rate.service, tracking_number: tracking });
    change(world.orders, of, ({ labels }): Partial<Order> => ({
        labels: [
            ...labels,
            {
                id: nextId(labels),
                status: 'bought',
                refund: '',
                carrier: rate.carrier,
                service: rate.service,
                amount: rate.amount,
                currency: world.currency,
                test: false,
                tracking_number: tracking,
                error: '',
                created_at: now(),
                user: { name: world.me.name },
            },
        ],
    }));

    return orderReply(world, of, 'Label bought. Print it below. The customer gets an email.');
}

function refund({ world, id: of, input }: Asked): Reply | null {
    const found = world.orders.find((each) => each.id === of);
    const amount = Number(input.amount);

    if (!found || amount <= 0 || amount > found.total - found.refunded_total) {
        return { errors: { amount: 'Enter an amount up to what the customer paid.' } };
    }

    change(world.orders, of, ({ refunds, refunded_total: before, total }) => ({
        refunded_total: before + amount,
        payment_status: before + amount === total ? 'refunded' : 'partially_refunded',
        refunds: [
            ...refunds,
            {
                id: nextId(refunds),
                amount,
                reason: text(input.reason),
                status: 'succeeded',
                error: '',
                as_credit: input.as_credit === true,
                created_at: now(),
                user: { name: world.me.name },
            },
        ],
    }));

    return orderReply(world, of, 'Refund sent.');
}

function productPage(shown: ProductInput): View {
    return {
        path: shown.id ? `/admin/products/${shown.id}` : '/admin/products/create',
        component: 'Admin/Products/Edit',
        props: {
            product: shown,
            collections: [],
            has_tax_codes: false,
            marketplaces: [],
            listings: [],
            plans: [],
            gone: [],
            is_card: false,
        },
    };
}

function saveProduct({ world, id: of, input }: Asked): Reply {
    const sent = input as unknown as ProductInput;
    const saved: ProductInput = { ...sent, id: of || nextId(world.products), variants: [] };
    let next = nextId(world.variants);
    saved.variants = sent.variants.map((variant) => ({ ...variant, id: variant.id || next++ }));

    if (of) {
        change(world.products, of, () => saved);
    } else {
        world.products.unshift(saved);
    }

    const known = world.variants;
    world.variants = [
        ...stocked(saved, 0, 0).map((v) => ({
            ...v,
            levels: known.find((old) => old.id === v.id)?.levels ?? v.levels,
        })),
        ...known.filter((v) => v.product?.id !== saved.id),
    ];

    return { view: productPage(saved), flash: 'Product saved.' };
}

function personFrom(from: Customer): Person {
    return {
        id: from.id,
        name: `${from.first_name} ${from.last_name}`.trim(),
        email: from.email ?? '',
        phone: from.phone,
        store_credit: from.store_credit,
    };
}

const tradeRates = { cash_ppm: 400_000, credit_ppm: 500_000, types: [] };

function tradeInPage(world: World, shown: TradeIn | null): View {
    return {
        path: shown ? `/admin/trade-ins/${shown.id}` : '/admin/trade-ins/create',
        component: 'Admin/TradeIns/Show',
        props: {
            trade_in: shown,
            rates: tradeRates,
            locations: [location],
            stock: Object.fromEntries(
                (shown?.items ?? []).map((item) => [
                    item.key,
                    world.variants.find((v) => v.id === item.variant_id)?.levels?.[0]?.on_hand ?? 0,
                ]),
            ),
            offers: {},
            has_cards: false,
            lots: [],
        },
    };
}

function tradeInReply(world: World, of: number, flash?: string): Reply | null {
    const found = world.tradeIns.find((each) => each.id === of);

    return found ? { view: tradeInPage(world, found), flash } : null;
}

function saveTradeIn({ world, id: of, input }: Asked): Reply | null {
    const items = input.items as TradeInItem[];
    const from = world.customers.find((each) => each.id === input.customer_id);

    if (!from) {
        return { errors: { customer_id: 'Choose who brought it in.' } };
    }
    if (items.length === 0) {
        return { errors: { items: 'Add what the customer brought.' } };
    }

    const values = { customer_id: from.id, customer: from, items, note: text(input.note) };

    if (of) {
        change(world.tradeIns, of, () => values);

        return tradeInReply(world, of, 'Offer saved.');
    }

    const added: TradeIn = {
        ...values,
        id: nextId(world.tradeIns),
        store_id: id(1),
        number: 'T1001',
        location_id: location.id,
        status: 'offered',
        currency: world.currency,
        payout: '',
        total: 0,
        decided_at: null,
        created_at: now(),
        user: { name: world.me.name },
    };
    world.tradeIns.push(added);

    return tradeInReply(world, added.id, 'Offer saved.');
}

function decide({ world, id: of, input }: Asked): Reply | null {
    const payout = (input.payout ?? '') as TradeIn['payout'];

    change(world.tradeIns, of, ({ items, customer_id: owner }): Partial<TradeIn> => {
        if (payout === '') {
            return { status: 'declined', decided_at: now() };
        }

        const total = worth(items, payout === 'credit' ? 'credit' : 'cash');

        for (const item of items) {
            const level = world.variants.find((v) => v.id === item.variant_id)?.levels?.[0];

            if (item.variant_id && level) {
                move(world, item.variant_id, level.on_hand + item.quantity, 0, 'received', 'Trade-in');
            }
        }
        if (payout === 'credit') {
            change(world.customers, owner, (now) => ({ store_credit: now.store_credit + total }));
        }

        return {
            status: 'accepted',
            payout,
            total,
            decided_at: now(),
            customer: world.customers.find((each) => each.id === owner),
        };
    });

    return tradeInReply(world, of, payout ? 'Trade-in accepted.' : 'Offer closed.');
}

function repairPage(world: World, shown: Repair | null): View {
    return {
        path: shown ? `/admin/repairs/${shown.id}` : '/admin/repairs/create',
        component: 'Admin/Repairs/Show',
        props: {
            repair: shown,
            url: '',
            locations: [location],
            staff: world.staff.map(({ id: each, name }) => ({ id: each, name })),
            supplies: [],
            guides: [],
            taxable: { labor: false, part: true },
            taxes_included: false,
            texts: '',
        },
    };
}

function repairReply(world: World, of: number, flash?: string): Reply | null {
    const found = world.repairs.find((each) => each.id === of);

    return found ? { view: repairPage(world, found), flash } : null;
}

function saveRepair({ world, id: of, input }: Asked): Reply | null {
    const from = world.customers.find((each) => each.id === input.customer_id);

    if (!from) {
        return { errors: { customer_id: 'Choose whose it is.' } };
    }

    const items = (input.items as Omit<RepairItem, 'id' | 'tax'>[]).map((item, index) => ({
        ...item,
        id: id(200 + index),
        tax: item.taxable ? Math.round(item.price * item.quantity * 0.06) : 0,
    }));
    const typed = (name: string) => text(input[name]);
    const values = {
        customer_id: from.id,
        customer: from,
        technician_id: (input.technician_id as number | null) ?? null,
        device: typed('device'),
        serial: typed('serial'),
        belongings: typed('belongings'),
        problem: typed('problem'),
        note: typed('note'),
        findings: typed('findings'),
        text_phone: typed('text_phone'),
        due_at: typed('due_on') || null,
        deposit: Number(input.deposit ?? 0),
        items,
        tax_total: items.reduce((sum, item) => sum + item.tax, 0),
    };

    if (of) {
        change(world.repairs, of, () => values);

        return repairReply(world, of, 'Repair saved.');
    }

    const added: Repair = {
        ...values,
        id: nextId(world.repairs),
        store_id: id(1),
        number: 'R1001',
        location_id: location.id,
        status: 'received',
        currency: world.currency,
        taxes_included: false,
        tax_pending: false,
        approved_total: null,
        approved_at: null,
        created_at: now(),
        payments: [],
        events: [],
        user: { name: world.me.name },
    };
    world.repairs.push(added);

    return repairReply(world, added.id, 'Repair saved.');
}

function staffPage({ staff }: World): View {
    return {
        path: '/admin/staff',
        component: 'Admin/Staff/Index',
        props: {
            users: staff,
            roles: [
                { id: 'owner', name: 'Owner', mine: false },
                { id: 'manager', name: 'Manager', mine: true },
                { id: 'fulfillment', name: 'Fulfillment', mine: true },
            ],
            only_logged: false,
            second_step_required: false,
            owner: false,
        },
    };
}
