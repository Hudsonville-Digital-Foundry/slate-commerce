export interface Paginated<T> {
    data: T[];
    current_page: number;
    last_page: number;
    total: number;
    prev_page_url: string | null;
    next_page_url: string | null;
}

export interface ProductInput {
    id: number;
    title: string;
    handle: string;
    description: string;
    status: string;
    vendor: string;
    product_type: string;
    tax_code: string | null;
    /** Empty while the variants say it. */
    condition: '' | 'new' | 'used' | 'refurbished' | null;
    tags: string[];
    options: string[];
    metafields: Record<string, string>;
    seo_title: string;
    seo_description: string;
    media: Medium[];
    variants: VariantInput[];
    collection_ids: number[];
    store_ids: number[];
    plan_ids: number[];
    subscription_only: boolean;
}

/** A way to subscribe to products. */
export interface SubscriptionPlan {
    id: number;
    name: string;
    unit: string;
    count: number;
    /** In hundredths of a percent. */
    percent_off: number;
    active: boolean;
}

/** An image or a video of a product. */
export interface Medium {
    url: string;
    alt: string;
    /** Whether a video plays by itself, over and over and without sound. */
    loops: boolean;
    /** The cover that someone chose for a video, or empty. */
    cover_url: string;
    /** Empty for a video that has no cover yet. */
    thumbnail_url: string;
    /** Null for an image. */
    video: VideoState | null;
}

export interface VideoState {
    id: number;
    status: 'waiting' | 'running' | 'failed' | 'ready';
    progress: number;
    problem: string;
    provider: '' | 'youtube' | 'vimeo';
    seconds: number;
}

export interface VariantInput {
    id: number;
    sku: string;
    barcode: string;
    price: number;
    compare_at_price: number | null;
    /** What the store pays for one. Left out for staff who can't see costs. */
    cost?: number | null;
    option_values: string[];
    track_inventory: boolean;
    /** Whether more are made once the stock is gone, so that it never sells out. */
    made_to_order: boolean;
    requires_shipping: boolean;
    taxable: boolean;
    weight_grams: number;
    /** Whether there is no other like it. It then leaves the shop when it sells. */
    one_of_a_kind: boolean;
    /** Photos of this very copy. */
    photos: Photo[] | null;
    /** One of the product's images, or empty. */
    image_url: string;
    downloads: Download[] | null;
    /** What one of these is made of. Usual variants have nothing here. */
    bundle: BundleItem[] | null;
}

/** A photo of something that is one of a kind. */
export interface Photo {
    url: string;
    alt: string;
    thumbnail_url: string;
}

export interface BundleItem {
    variant_id: number;
    quantity: number;
    product_id: number;
    title: string;
    variant_title: string;
    sku: string;
    price: number;
}

/** What was in one unit of a bundle when it was ordered. */
export type BundleContent = Pick<BundleItem, 'variant_id' | 'quantity' | 'title' | 'variant_title' | 'sku'>;

export interface Download {
    id: number;
    name: string;
    /** Empty when an import couldn't copy the file. */
    file: string;
    size: number;
}

export interface Variant extends VariantInput {
    title: string;
    product?: Product;
    levels?: Level[];
}

export interface Product {
    id: number;
    title: string;
    handle: string;
    status: string;
    vendor: string;
    /** The stores that sell it. Only the list of products has them. */
    store_ids?: number[];
    media: { url: string; alt: string; thumbnail_url: string }[];
    variants: Variant[];
}

export interface Location {
    id: number;
    name: string;
    sells_online: boolean;
    position: number;
    /** Where parcels leave from, or null when nobody entered it. */
    address: Address | null;
}

export interface Box {
    id: number;
    name: string;
    length: number;
    width: number;
    height: number;
    unit: string;
    /** What it weighs when it is empty. */
    weight_grams: number;
}

export interface ShippingLabel {
    id: number;
    status: 'buying' | 'bought' | 'failed' | 'voided';
    refund: '' | 'requested' | 'pending' | 'refunded' | 'rejected';
    carrier: string;
    service: string;
    amount: number;
    currency: string;
    test: boolean;
    tracking_number: string;
    error: string;
    created_at: string;
    user?: { name: string } | null;
}

export interface Level {
    id: number;
    location_id: number;
    on_hand: number;
    committed: number;
    location?: Location;
}

export interface Address {
    first_name: string;
    last_name: string;
    company: string;
    address1: string;
    address2: string;
    city: string;
    region: string;
    postal_code: string;
    country: string;
    phone: string;
}

export interface Property {
    name: string;
    value: string;
}

export interface OrderItem {
    id: number;
    /** What the shopper asked for, such as a name to engrave. */
    properties: Property[];
    title: string;
    variant_title: string;
    sku: string;
    price: number;
    quantity: number;
    discount: number;
    tax: number;
    total: number;
    /** How often the customer wants it again, or null. */
    plan: { id: number; name: string; every: string } | null;
    requires_shipping: boolean;
    weight_grams: number;
    fulfilled_quantity: number;
    removed_quantity: number;
    returned_quantity: number;
    /** How many weren't in stock, so they are made for this order. */
    made_quantity: number;
    /** Left out for anything that isn't a bundle. */
    bundle?: BundleContent[];
}

export interface Fulfillment {
    id: number;
    status: string;
    tracking_company: string;
    service: string;
    tracking_number: string;
    tracking_url: string;
    items: { order_item_id: number; quantity: number }[];
    created_at: string;
    user?: { name: string } | null;
}

export interface Order {
    id: number;
    number: string;
    source: string;
    store_id: number;
    status: string;
    /** The connection that the order was copied from, or empty. */
    origin: string;
    origin_place: string;
    external_number: string;
    /** What the other system calls the buyer, or empty. */
    external_buyer: string;
    external_url: string;
    email: string;
    currency: string;
    subtotal: number;
    discount_total: number;
    discounts: { code: string; title: string; amount: number }[];
    tax_lines: { id: number; name: string; amount: number }[];
    payments: {
        id: number;
        provider: string;
        status: string;
        amount: number;
        created_at: string;
        /** What staff wrote with a payment that they recorded, such as the number of a check. */
        note: string;
        user?: { name: string } | null;
    }[];
    shipping_total: number;
    shipping_method: string;
    tax_total: number;
    /** The tax is a part of the prices, instead of added to them. */
    taxes_included: boolean;
    total: number;
    tip_total: number;
    refunded_total: number;
    payment_status: string;
    fulfillment_status: string;
    attention: string;
    note: string;
    placed_at: string;
    /** What the customer's own books know the order by. */
    po_number: string;
    /** Where the customer gets texts about it, or empty. */
    text_phone: string;
    /** The subscription that placed it, or null. */
    subscription_id: number | null;
    /** The member of staff who entered it. */
    placed_by?: { name: string } | null;
    /** Set for an order that wasn't paid at the checkout. */
    due_at: string | null;
    customer_id: number | null;
    /** The business account that the order was placed for. */
    company?: { id: number; name: string } | null;
    tax_exempt: boolean;
    tax_certificate: string;
    shipping_address: Address | null;
    /** Null when it is the same as the shipping address. */
    billing_address: Address | null;
    items: OrderItem[];
    fulfillments: Fulfillment[];
    labels: ShippingLabel[];
    refunds: {
        id: number;
        amount: number;
        reason: string;
        status: string;
        error: string;
        /** Whether the customer got store credit for it. */
        as_credit: boolean;
        created_at: string;
        user?: { name: string } | null;
    }[];
}

export interface Customer {
    id: number;
    email: string | null;
    first_name: string;
    last_name: string;
    phone: string;
    addresses: (Address & { id: number; is_default: boolean })[];
    accepts_marketing: boolean;
    note: string;
    tags: string[];
    /** Null when they never signed in to their account. */
    signed_in_at: string | null;
    store_credit: number;
    created_at: string;
    /** The business account that this person buys for. */
    company?: { id: number; name: string } | null;
}

export interface CreditEntry {
    id: number;
    amount: number;
    kind: 'trade_in' | 'consignment' | 'order' | 'released' | 'refund' | 'used' | 'adjusted' | 'reward';
    note: string;
    order_id: number | null;
    happened_at: string;
    user?: { name: string } | null;
}

export interface Review {
    id: number;
    product_id: number;
    name: string;
    rating: number;
    title: string;
    body: string;
    /** Whether this person bought the product. */
    verified: boolean;
    status: 'pending' | 'published' | 'rejected';
    reply: string;
    reviewed_at: string;
    product?: { title: string };
    customer?: { id: number } | null;
}

/** The 3D prints of one file for a line of an order. */
export interface PrintJob {
    id: number;
    title: string;
    variant_title: string;
    properties: Property[];
    status: 'held' | 'waiting' | 'queued' | 'printed' | 'failed' | 'canceling' | 'canceled';
    problem: string;
    service: 'bambuddy' | 'printago';
    /** The SKU, when Printago prints it. */
    file_name: string;
    plate: number;
    plate_name: string;
    printer: string;
    prints: number;
    printing: number;
    printed: number;
}

/** Something that looks after the printers. */
export interface PrintService {
    id: 'bambuddy' | 'printago';
    name: string;
}

export interface PrintsDesk {
    /** Whether the module that prints is on. */
    on: boolean;
    /** Whether something on the order could be printed but isn't. */
    printable: boolean;
    jobs: PrintJob[];
}
