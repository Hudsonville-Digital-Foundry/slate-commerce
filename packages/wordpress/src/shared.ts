import type { AccountStore, Client } from '@slate-commerce/storefront';

/** What the plugin puts in the page. blocks.php has the words. */
export interface Settings {
    url: string;
    cartUrl: string;
    shopUrl: string;
    accountUrl: string;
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
        | 'taxIncluded'
        | 'checkOut'
        | 'unreachable'
        | 'stars'
        | 'verified'
        | 'reply'
        | 'reviewSent'
        | 'order'
        | 'credit'
        | 'points'
        | 'takes'
        | 'toGo'
        | 'inStore'
        | 'redeem'
        | 'getCoupon'
        | 'gotCoupon'
        | 'giveBack'
        | 'couponCode'
        | 'goodFor'
        | 'highestPrice'
        | 'mostOff'
        | 'level'
        | 'nextLevel'
        | 'yourCode'
        | 'forYou'
        | 'forFriend'
        | 'birthday'
        | 'noOrders'
        | 'noAddresses'
        | 'default'
        | 'change'
        | 'delete'
        | 'saved'
        | 'textsInvited'
        | 'textsJoined'
        | 'textsStopped'
        | 'codeEmailed'
        | 'codeTexted'
        | 'codePhone'
        | 'codePhoneSent'
        | 'noCodePhone'
        | 'gettingReady'
        | 'partlySent'
        | 'sent'
        | 'canceled'
        | 'refunded'
        | 'pending'
        | 'published'
        | 'rejected'
        | 'track'
        | 'sentOn'
        | 'nextOrder'
        | 'paused'
        | 'cardDeclined'
        | 'repairReceived'
        | 'repairEstimated'
        | 'repairWorking'
        | 'repairWaiting'
        | 'repairReady'
        | 'repairPickedUp'
        | 'repairNumber'
        | 'payNow'
        | 'tickets'
        | 'over'
        | 'tradeIn'
        | 'offer'
        | 'ourOffer'
        | 'declined'
        | 'inCash'
        | 'inCredit'
        | 'byCheck'
        | 'consignment'
        | 'onSaleUntil'
        | 'onSale'
        | 'sold'
        | 'back'
        | 'share'
        | 'owed'
        | 'owedNothing'
        | 'creditTradeIn'
        | 'creditConsignment'
        | 'creditOrder'
        | 'creditReleased'
        | 'creditRefund'
        | 'creditUsed'
        | 'creditAdjusted'
        | 'creditReward',
        string
    >;
}

export interface Shop extends Settings {
    slate: Client;
    account: AccountStore;
    money: (amount: number, currency: string) => string;
    date: (moment: string) => string;
    productUrl: (handle: string) => URL;
    /** What to tell the shopper about something that failed. */
    explain: (error: unknown) => string;
}
