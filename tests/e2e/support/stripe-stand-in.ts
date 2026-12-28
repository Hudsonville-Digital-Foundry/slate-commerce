// Behaves like the parts of Stripe that the tests use: Checkout Sessions, the page
// people pay on, refunds, and the webhook. run.sh runs it with `node`.
import { createHmac, randomBytes } from 'node:crypto';
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';

const port = 8010;
const here = `http://localhost:${port}`;
const { SLATE_E2E_URL: slate, SLATE_E2E_STRIPE_KEY: key, SLATE_E2E_STRIPE_WEBHOOK_SECRET: webhookSecret } = process.env;

if (!slate || !key || !webhookSecret) {
    throw new Error('Set SLATE_E2E_URL, SLATE_E2E_STRIPE_KEY, and SLATE_E2E_STRIPE_WEBHOOK_SECRET.');
}

interface Session {
    id: string;
    url: string;
    status: 'open' | 'complete' | 'expired';
    payment_status: 'unpaid' | 'paid';
    amount_total: number;
    currency: string;
    payment_intent: string | null;
    success_url: string;
}

const sessions = new Map<string, Session>();
/** What was answered to each Idempotency-Key, which Stripe repeats. */
const answered = new Map<string, unknown>();
/** What is left to refund of each payment. */
const refundable = new Map<string, number>();

const newID = (prefix: string) => `${prefix}_${randomBytes(12).toString('hex')}`;

class Refused extends Error {
    readonly status: number;

    constructor(status: number, message: string) {
        super(message);
        this.status = status;
    }
}

createServer((req, res) => {
    answer(req, res).catch((error: unknown) => {
        const status = error instanceof Refused ? error.status : 500;
        send(res, status, { error: { message: error instanceof Error ? error.message : 'Unknown' } });
    });
}).listen(port, () => console.log(`Standing in for Stripe at ${here}`));

async function answer(req: IncomingMessage, res: ServerResponse): Promise<void> {
    const [, area, ...path] = new URL(req.url ?? '/', here).pathname.split('/');
    const body = await read(req);

    if (area === 'pay') {
        const session = find(path[0]);

        if (req.method === 'GET') {
            res.writeHead(200, { 'Content-Type': 'text/html' }).end(page(session));
        } else {
            send(res, 200, await pay(session, JSON.parse(body) as Payment));
        }

        return;
    }

    if (req.headers.authorization !== `Bearer ${key}`) {
        throw new Refused(401, 'Invalid API Key provided');
    }

    const repeats = req.headers['idempotency-key'];
    const known = typeof repeats === 'string' ? answered.get(repeats) : undefined;
    const result = known ?? api(`${req.method} ${path.join('/')}`, path, new URLSearchParams(body));

    if (typeof repeats === 'string') {
        answered.set(repeats, result);
    }

    send(res, 200, result);
}

function api(route: string, path: string[], form: URLSearchParams): unknown {
    switch (route) {
        case 'GET checkout/sessions':
            return { data: [] };
        case 'POST checkout/sessions':
            return start(form);
        case `GET checkout/sessions/${path[2]}`:
            return find(path[2]);
        case `POST checkout/sessions/${path[2]}/expire`:
            return expire(find(path[2]));
        case 'POST refunds':
            return refund(form);
        default:
            throw new Refused(404, `The stand-in for Stripe doesn't know ${route}`);
    }
}

function start(form: URLSearchParams): Session {
    const id = newID('cs_test');
    const amounts = [...form].filter(([name]) => name.endsWith('[unit_amount]')).map(([, value]) => Number(value));
    const session: Session = {
        id,
        url: `${here}/pay/${id}`,
        status: 'open',
        payment_status: 'unpaid',
        amount_total: amounts.reduce((sum, amount) => sum + amount, 0),
        currency: form.get('line_items[0][price_data][currency]') ?? '',
        payment_intent: null,
        success_url: form.get('success_url') ?? '',
    };
    sessions.set(id, session);

    return session;
}

function find(id: string | undefined): Session {
    const session = sessions.get(id ?? '');

    if (!session) {
        throw new Refused(404, 'No such checkout session');
    }

    return session;
}

function expire(session: Session): Session {
    if (session.status !== 'open') {
        throw new Refused(400, 'Only Checkout Sessions with a status in ["open"] can be expired');
    }

    session.status = 'expired';

    return session;
}

function refund(form: URLSearchParams): unknown {
    const intent = form.get('payment_intent') ?? '';
    const amount = Number(form.get('amount'));
    const left = refundable.get(intent) ?? 0;

    if (!(amount > 0) || amount > left) {
        throw new Refused(400, `Refund amount (${amount}) is greater than the unrefunded amount (${left})`);
    }

    refundable.set(intent, left - amount);

    return { id: newID('re'), status: 'succeeded' };
}

interface Payment {
    number: string;
    authenticated: boolean;
}

async function pay(session: Session, { number, authenticated }: Payment): Promise<unknown> {
    if (session.status !== 'open' || number === '4000000000000002') {
        return { declined: true };
    }

    if (number === '4000000000003220' && !authenticated) {
        return { asksForAuthentication: true };
    }

    session.status = 'complete';
    session.payment_status = 'paid';
    session.payment_intent = newID('pi');
    refundable.set(session.payment_intent, session.amount_total);
    await callWebhook(session);

    return { goTo: session.success_url };
}

async function callWebhook(session: Session): Promise<void> {
    const body = JSON.stringify({ type: 'checkout.session.completed', data: { object: session } });
    const time = Math.floor(Date.now() / 1000);
    const signature = createHmac('sha256', webhookSecret!).update(`${time}.${body}`).digest('hex');
    const response = await fetch(`${slate}/api/webhooks/payments/stripe`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Stripe-Signature': `t=${time},v1=${signature}` },
        body,
    });

    if (!response.ok) {
        console.error(`Slate answered ${response.status} to the webhook.`);
    }
}

async function read(req: IncomingMessage): Promise<string> {
    const chunks: Buffer[] = [];

    for await (const chunk of req) {
        chunks.push(chunk as Buffer);
    }

    return Buffer.concat(chunks).toString();
}

function send(res: ServerResponse, status: number, data: unknown): void {
    res.writeHead(status, { 'Content-Type': 'application/json' }).end(JSON.stringify(data));
}

/** Has the ids that support/stripe.ts looks for on Stripe's own page. */
const page = (session: Session) => `<!doctype html>
<html lang="en">
<title>Pay</title>
<h1>Pay ${(session.amount_total / 100).toFixed(2)} ${session.currency.toUpperCase()}</h1>
<form>
    <input id="cardNumber" aria-label="Card number">
    <input id="cardExpiry" aria-label="Expiration">
    <input id="cardCvc" aria-label="CVC">
    <button data-testid="hosted-payment-submit-button">Pay</button>
</form>
<p role="status"></p>
<button id="test-source-authorize-3ds" hidden>Complete</button>
<script>
    const form = document.querySelector('form');
    const status = document.querySelector('[role=status]');
    const complete = document.querySelector('#test-source-authorize-3ds');

    const submit = form.querySelector('button');

    async function pay(authenticated) {
        // Stripe's buttons can't be used either while it thinks about it...
        submit.disabled = complete.disabled = true;
        await new Promise((resolve) => setTimeout(resolve, 300));

        const number = form.querySelector('#cardNumber').value.replaceAll(' ', '');
        const response = await fetch('', { method: 'POST', body: JSON.stringify({ number, authenticated }) });
        const result = await response.json();

        status.textContent = result.declined ? 'Your card was declined.' : '';
        complete.hidden = complete.disabled = !result.asksForAuthentication;
        submit.disabled = !result.declined;

        if (result.goTo) location.href = result.goTo;
    }

    form.onsubmit = (event) => { event.preventDefault(); pay(false); };
    complete.onclick = () => pay(true);
</script>
</html>`;
