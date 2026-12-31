import { Head, Link, router, useForm, usePage, usePoll } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useEffect } from 'react';

import { Notice } from '@/components/admin';
import { type BackupProps, BackupSettings } from '@/components/backups';
import { DeliveryRates, type ShippingRate } from '@/components/delivery-rates';
import { type Account, AccountForm, TestEmail } from '@/components/email-account';
import { CheckField } from '@/components/field';
import { type FirstStore, FirstStoreForm } from '@/components/first-store-form';
import { type Module, ModuleCard } from '@/components/module-card';
import { SetupProgress, StepMark } from '@/components/readiness';
import { type TaxProps, TaxRates } from '@/components/tax-rates';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { isOpen, setupPath, type SetupStep, type StepID, words } from '@/lib/setup';
import { cn } from '@/lib/utils';

interface Kind {
    id: string;
    name: string;
    description: string;
    on: boolean;
}

interface Props extends Partial<TaxProps>, Partial<BackupProps> {
    step: StepID | 'kinds' | 'finish';
    /** The ones that whoever is signed in may do. */
    steps: SetupStep[];
    asks_kinds: boolean;
    /** Nothing is open, not even what someone else has to do. */
    ready: boolean;
    kinds?: Kind[];
    first?: FirstStore;
    account?: Account;
    server?: string;
    shipping_rates?: ShippingRate[];
    modules?: Module[];
    test_payments?: string[];
    /** The service that works out tax, while it has a test key. */
    test_tax?: Module[];
    order?: { id: number; number: string; payment_status: string } | null;
}

const kindsTitle = 'What kind of shop do you run?';

const guide = (page: string) => `https://slate.hudsonvilledigital.com/docs/${page}/`;

export default function Setup(props: Props) {
    const { step, steps, asks_kinds: asksKinds } = props;
    const pages = [...(asksKinds ? (['kinds'] as const) : []), ...steps.map(({ id }) => id), 'finish' as const];
    const at = pages.indexOf(step);
    const [previous, next] = [pages[at - 1], pages[at + 1]];
    const current = steps.find(({ id }) => id === step);

    return (
        <div className="grid items-start gap-8 md:grid-cols-[14rem_minmax(0,1fr)]">
            <Steps {...props} />
            <main className="grid min-w-0 gap-6">
                {step === 'kinds' && <Kinds kinds={props.kinds ?? []} />}
                {current && (
                    <>
                        <Heading title={words[current.id].title}>{words[current.id].about}</Heading>
                        <Step key={current.id} {...props} done={current.done} />
                    </>
                )}
                {step === 'finish' && <Finish steps={steps} ready={props.ready} />}
                {next && (
                    <footer className="flex flex-wrap items-center gap-2 border-t pt-4 max-sm:flex-col-reverse max-sm:items-stretch">
                        {previous && (
                            <Button asChild variant="ghost">
                                <Link href={`${setupPath}/${previous}`}>Back</Link>
                            </Button>
                        )}
                        <span className="flex-1 max-sm:hidden" />
                        {current && isOpen(current) && (
                            <Button
                                type="button"
                                variant="outline"
                                onClick={() =>
                                    router.put(
                                        `${setupPath}/${current.id}/waiver`,
                                        {},
                                        { onSuccess: () => router.visit(`${setupPath}/${next}`) },
                                    )
                                }
                            >
                                {words[current.id].waive}
                            </Button>
                        )}
                        {step === 'kinds' ? (
                            <Button form="kinds">Continue</Button>
                        ) : (
                            <Button asChild variant={current && isOpen(current) ? 'outline' : 'default'}>
                                <Link href={`${setupPath}/${next}`}>
                                    {current && isOpen(current) ? 'Skip for now' : 'Continue'}
                                </Link>
                            </Button>
                        )}
                    </footer>
                )}
            </main>
        </div>
    );
}

function Steps({ step, steps, asks_kinds: asksKinds }: Props) {
    const done = steps.filter((other) => !isOpen(other)).length;

    return (
        <nav aria-label="Setup" className="grid gap-3">
            <p className="text-sm text-muted-foreground">
                {done} of {steps.length} done
            </p>
            <SetupProgress done={done} total={steps.length} />
            <ol className="hidden gap-0.5 md:grid">
                {asksKinds && (
                    <li>
                        <StepLink to="kinds" active={step === 'kinds'}>
                            Your kind of shop
                        </StepLink>
                    </li>
                )}
                {steps.map((other, index) => (
                    <li key={other.id}>
                        <StepLink to={other.id} active={step === other.id}>
                            <StepMark open={isOpen(other)} number={index + 1} />
                            <span>
                                {words[other.id].title}
                                {!isOpen(other) && <span className="sr-only">, done</span>}
                            </span>
                        </StepLink>
                    </li>
                ))}
            </ol>
        </nav>
    );
}

function StepLink({ to, active, children }: { to: string; active: boolean; children: ReactNode }) {
    return (
        <Link
            href={`${setupPath}/${to}`}
            aria-current={active ? 'step' : undefined}
            className={cn(
                'flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring',
                active && 'bg-accent font-medium text-foreground hover:bg-accent',
            )}
        >
            {children}
        </Link>
    );
}

function Heading({ title, children }: { title: string; children: ReactNode }) {
    return (
        <header>
            <Head title={title} />
            <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
            <p className="mt-1 max-w-prose text-muted-foreground">{children}</p>
        </header>
    );
}

function Kinds({ kinds }: { kinds: Kind[] }) {
    const form = useForm<{ kinds: string[] }>({ kinds: kinds.filter(({ on }) => on).map(({ id }) => id) });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`${setupPath}/kinds`);
    };

    return (
        <>
            <Heading title={kindsTitle}>
                Pick everything that fits, and Slate switches on the pages you need. If none of these sound like you,
                just continue. You can change your mind under Modules whenever you like.
            </Heading>
            <form id="kinds" onSubmit={submit} className="grid gap-3">
                {kinds.map(({ id, name, description }) => (
                    <Card key={id} className="py-4">
                        <CardContent>
                            <CheckField
                                label={name}
                                help={description}
                                checked={form.data.kinds.includes(id)}
                                onChange={(checked) =>
                                    form.setData(
                                        'kinds',
                                        checked
                                            ? [...form.data.kinds, id]
                                            : form.data.kinds.filter((other) => other !== id),
                                    )
                                }
                            />
                        </CardContent>
                    </Card>
                ))}
            </form>
        </>
    );
}

function Step({ done, ...props }: Props & { done: boolean }) {
    switch (props.step) {
        case 'store':
            return (
                props.first && (
                    <Card>
                        <CardContent className="max-w-xl">
                            <FirstStoreForm store={props.first} />
                        </CardContent>
                    </Card>
                )
            );
        case 'email':
            return (
                props.account && (
                    <>
                        <AccountForm
                            key={`${props.account.service}-${props.account.saved}`}
                            account={props.account}
                            server={props.server ?? ''}
                        />
                        {done && <TestEmail />}
                    </>
                )
            );
        case 'products':
            return <ProductsStep done={done} />;
        case 'delivery':
            return <DeliveryRates rates={props.shipping_rates ?? []} />;
        case 'tax':
            return (
                <>
                    <TaxRates
                        prices_include_tax={props.prices_include_tax ?? false}
                        tax_rates={props.tax_rates ?? []}
                        tax_service={props.tax_service ?? ''}
                    />
                    {props.modules?.map((module) => (
                        <ModuleCard key={module.id} module={module} />
                    ))}
                </>
            );
        case 'payments':
            return props.modules?.map((module) => <ModuleCard key={module.id} module={module} />);
        case 'live':
            return <LiveStep {...props} />;
        case 'site':
            return <SiteStep done={done} />;
        case 'order':
            return <OrderStep order={props.order} />;
        case 'backups':
            return <BackupsStep {...props} />;
        default:
            return null;
    }
}

function ProductsStep({ done }: { done: boolean }) {
    const can = useCan();

    return (
        <Choices
            note={done ? 'You have products in your shop. Add more whenever you like.' : 'Slate keeps your place here.'}
        >
            <Choice title="Add one yourself" action="Add a product" href="/admin/products/create">
                Good for a small shop, or to see how it works first.
            </Choice>
            {can('imports.run') && (
                <Choice title="Bring them over" action="Import" href="/admin/import">
                    Upload a file from Shopify, or connect your WooCommerce store. Customers and orders can come along.
                </Choice>
            )}
            {can('sync.setup') && (
                <Choice title="Keep another system in step" action="Set up sync" href="/admin/sync">
                    If you ring people up in Lightspeed, for example, your products and stock can come from there.
                </Choice>
            )}
        </Choices>
    );
}

function SiteStep({ done }: { done: boolean }) {
    const { store } = usePage().props;

    return (
        <Choices
            note={
                done ? (
                    <>
                        Your shop is online.{' '}
                        <a href={store.url} target="_blank" rel="noreferrer">
                            Take a look
                        </a>
                    </>
                ) : (
                    'This is usually the biggest step, so it’s fine to come back to it.'
                )
            }
        >
            <Choice title="Start with our shop" action="Read the guide" href={guide('storefronts')}>
                The Astro starter is a complete shop that you can change to look like yours.
            </Choice>
            <Choice title="Use your WordPress site" action="Read the guide" href={guide('wordpress')}>
                A plugin adds your products and the cart to the site you have.
            </Choice>
            <Choice title="Upload a site you built" action="Upload" href="/admin/site">
                Drop in a zip of the finished files, and it goes live right away.
            </Choice>
        </Choices>
    );
}

function OrderStep({ order }: Pick<Props, 'order'>) {
    // An earlier order may have been paid, but this is the one on the page.
    const paid = !!order && ['paid', 'partially_refunded', 'refunded'].includes(order.payment_status);
    const { store } = usePage().props;
    const { start, stop } = usePoll(5000, { only: ['order', 'steps'] }, { autoStart: false });

    useEffect(() => {
        if (paid) {
            stop();
        } else {
            start();
        }

        return stop;
    }, [paid, start, stop]);

    return (
        <Card>
            <CardContent className="grid gap-4 text-sm">
                <ol className="grid list-decimal gap-2 pl-5">
                    <li>
                        Open{' '}
                        <a
                            href={store.url}
                            target="_blank"
                            rel="noreferrer"
                            className="font-medium underline underline-offset-4"
                        >
                            your shop
                        </a>
                        , put something in the cart, and check out with a real address. Are the delivery price and the
                        tax what you expect?
                    </li>
                    <li>
                        Pay. With test keys, you can use a test card such as 4242 4242 4242 4242 at Stripe. With live
                        keys, it&rsquo;s real money, and you can refund it afterwards.
                    </li>
                    <li>Check that the email with your receipt arrives.</li>
                    <li>Open the order here, send it with a tracking number, and then refund it.</li>
                </ol>
                <div role="status" className="rounded-lg bg-muted px-4 py-3">
                    {!order && 'Slate is watching for your order. It shows up here as soon as you check out.'}
                    {order && !paid && (
                        <>
                            Order {order.number} is here, and Slate is waiting for the payment.{' '}
                            <OrderLink id={order.id} />
                        </>
                    )}
                    {order && paid && (
                        <>
                            It works! Order {order.number} came in. <OrderLink id={order.id} />
                        </>
                    )}
                </div>
            </CardContent>
        </Card>
    );
}

function OrderLink({ id }: { id: number }) {
    return (
        <Link href={`/admin/orders/${id}`} className="font-medium underline underline-offset-4">
            Open it
        </Link>
    );
}

function LiveStep({ modules = [], test_payments: testing = [], test_tax: testTax = [] }: Props) {
    const on = modules.filter(({ enabled }) => enabled);

    if (on.length === 0) {
        return (
            <Notice tone="info">
                You don&rsquo;t take payments yet. <Link href={`${setupPath}/payments`}>Set that up first</Link>
            </Notice>
        );
    }

    return (
        <>
            {testing.length > 0 && (
                <Notice>
                    {testing.join(' and ')} still {testing.length === 1 ? 'has' : 'have'} test keys, so nobody really
                    pays.
                </Notice>
            )}
            {testTax.map(({ id, name }) => (
                <Notice key={id}>{name} has a test key, so the tax it works out may be wrong.</Notice>
            ))}
            {testing.length + testTax.length === 0 && <Notice tone="info">Everything here takes real money.</Notice>}
            {[...on, ...testTax].map((module) => (
                <ModuleCard key={module.id} module={module} />
            ))}
        </>
    );
}

function BackupsStep({ installed, listens, plan, places, backups, state }: Props) {
    return (
        <>
            {plan && state && (
                <BackupSettings
                    installed={installed ?? false}
                    listens={listens ?? false}
                    plan={plan}
                    places={places ?? []}
                    backups={backups ?? []}
                    state={state}
                />
            )}
            <p className="text-sm text-muted-foreground">
                Before you open, restore one on a spare machine. You don&rsquo;t know that a backup works until you
                have.{' '}
                <a
                    href={`${guide('backups')}#rehearsing-a-restore`}
                    target="_blank"
                    rel="noreferrer"
                    className="font-medium text-foreground underline underline-offset-4"
                >
                    How to rehearse it
                </a>
            </p>
        </>
    );
}

function Finish({ steps, ready }: Pick<Props, 'steps' | 'ready'>) {
    const can = useCan();
    const left = steps.filter(isOpen);

    return (
        <>
            {left.length === 0 ? (
                <Heading title={ready ? 'You’re ready to open' : 'Your part is done'}>
                    {ready
                        ? 'Everything on the list is taken care of. Now you just need customers.'
                        : 'Everything you can do here is taken care of. An owner does the rest.'}
                </Heading>
            ) : (
                <Heading title="That’s every step">
                    {left.length === 1
                        ? 'One thing is still open. It stays at the top of Home until it’s done, so there’s no rush.'
                        : `${left.length} things are still open. They stay at the top of Home until they’re done, so there’s no rush.`}
                </Heading>
            )}
            {left.length > 0 && (
                <Card>
                    <CardContent>
                        <ul className="grid gap-2 text-sm">
                            {left.map(({ id }) => (
                                <li key={id}>
                                    <Link
                                        href={`${setupPath}/${id}`}
                                        className="font-medium underline underline-offset-4"
                                    >
                                        {words[id].title}
                                    </Link>
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
            )}
            {can('staff.manage') && (
                <Choices>
                    <Choice title="Let your team in" action="Add people" href="/admin/staff">
                        Give everyone their own account, with a role that fits what they do.
                    </Choice>
                    <Choice title="Lock your own door" action="Turn it on" href="/admin/account">
                        Have Slate ask for a code from your phone when you sign in. Your account can do everything, so
                        it&rsquo;s worth it.
                    </Choice>
                </Choices>
            )}
            <Button asChild className="w-fit">
                <Link href="/admin">Go to Home</Link>
            </Button>
        </>
    );
}

function Choices({ note, children }: { note?: ReactNode; children: ReactNode }) {
    return (
        <Card>
            <CardContent className="grid gap-4">
                {note && (
                    <p className="text-sm text-muted-foreground [&_a]:font-medium [&_a]:underline [&_a]:underline-offset-4">
                        {note}
                    </p>
                )}
                <ul className="divide-y">{children}</ul>
            </CardContent>
        </Card>
    );
}

function Choice({
    title,
    action,
    href,
    children,
}: {
    title: string;
    action: string;
    href: string;
    children: ReactNode;
}) {
    return (
        <li className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
            <div className="min-w-0 flex-1 basis-64">
                <p className="font-medium">{title}</p>
                <p className="text-muted-foreground">{children}</p>
            </div>
            <Button asChild variant="outline" size="sm">
                {href.startsWith('/') ? (
                    <Link href={href} aria-label={`${action}: ${title}`}>
                        {action}
                    </Link>
                ) : (
                    <a href={href} target="_blank" rel="noreferrer" aria-label={`${action}: ${title}`}>
                        {action}
                    </a>
                )}
            </Button>
        </li>
    );
}
