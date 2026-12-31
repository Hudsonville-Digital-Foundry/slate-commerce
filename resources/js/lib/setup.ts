/** What a store needs before it can open. The checks are in readiness/readiness.go. */
export interface SetupStep {
    id: StepID;
    /** Slate can see that it's taken care of. */
    done: boolean;
    /** Someone told Slate not to wait for it. */
    waived: boolean;
    /** Whoever is signed in may do it. */
    mine: boolean;
}

export type StepID =
    | 'store'
    | 'email'
    | 'products'
    | 'delivery'
    | 'tax'
    | 'payments'
    | 'site'
    | 'order'
    | 'live'
    | 'backups';

interface Words {
    title: string;
    /** Why it matters, on Home and above the form. */
    about: string;
    /** What someone says when Slate shouldn't wait for it. */
    waive: string;
}

export const setupPath = '/admin/setup';

export const words: Record<StepID, Words> = {
    store: {
        title: 'Check your store details',
        about: 'Your name shows up on your site, at checkout, and in every email, so make sure it reads the way you want.',
        waive: 'They’re fine as they are',
    },
    email: {
        title: 'Set up email',
        about: 'Until you do, nobody gets a receipt, and customers can’t sign in to their accounts.',
        waive: 'We don’t need email',
    },
    products: {
        title: 'Add your products',
        about: 'Add one to get going, or bring them all over from the system you use now. Shoppers only see the ones that are set to Active.',
        waive: 'We don’t need this',
    },
    delivery: {
        title: 'Set your delivery rates',
        about: 'Shoppers pick one of these at checkout. If no rate covers where someone lives, they can’t order.',
        waive: 'We don’t ship anything',
    },
    tax: {
        title: 'Sort out tax',
        about: 'Tell Slate where you collect sales tax and how much, or let a service work it out for every address.',
        waive: 'We don’t collect tax',
    },
    payments: {
        title: 'Take payments',
        about: 'Connect at least one of these so people can pay you. Start with test keys if you’d like to try it first.',
        waive: 'We don’t take payments online',
    },
    site: {
        title: 'Put your shop online',
        about: 'This is the website your customers browse. Until there is one, they see a placeholder at your address.',
        waive: 'We don’t need a website',
    },
    order: {
        title: 'Place a test order',
        about: 'Buy something from yourself before anyone else does. It’s the quickest way to find out what you missed.',
        waive: 'We’ve tried it already',
    },
    live: {
        title: 'Switch to real payments',
        about: 'Swap your test keys for live ones when you’re ready to open. With test keys, orders go through without anyone paying.',
        waive: 'We don’t take payments online',
    },
    backups: {
        title: 'Keep backups somewhere safe',
        about: 'If the server breaks, a backup is your only way back. Pick when Slate makes one and where copies go, and this is done once the first copy arrives and you’ve saved your recovery key.',
        waive: 'We back up another way',
    },
};

export const isOpen = ({ done, waived }: SetupStep) => !done && !waived;
