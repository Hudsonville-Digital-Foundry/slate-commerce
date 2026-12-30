import { Link, useForm, usePage } from '@inertiajs/react';

import { Notice } from '@/components/admin';
import { AssistantReach } from '@/components/assistant-reach';
import { FrontDoor } from '@/components/front-door';
import { Button } from '@/components/ui/button';

interface Ask {
    response_type: string;
    client_id: string;
    redirect_uri: string;
    state: string;
    scope: string;
    resource: string;
    code_challenge: string;
    code_challenge_method: string;
}

interface Props {
    problem: string;
    ask?: Ask;
    app?: string;
    /** Where the app sends someone back to, or nothing for a program on their own computer. */
    host?: string;
    may_change?: boolean;
}

/** Where an AI assistant's app sends someone to let it into the store. */
export default function ConnectAssistant({ problem, ask, app = '', host = '', may_change = false }: Props) {
    if (problem || !ask) {
        return (
            <FrontDoor title="That app can't connect" description={problem}>
                <Button asChild className="w-full">
                    <Link href="/admin/assistants">Back to your store</Link>
                </Button>
            </FrontDoor>
        );
    }

    return <Question ask={ask} app={app} host={host} mayChange={may_change} />;
}

function Question({ ask, app, host, mayChange }: { ask: Ask; app: string; host: string; mayChange: boolean }) {
    const { store, auth } = usePage().props;
    const form = useForm({ ...ask, allow: false, can_change: mayChange });

    const answer = (allow: boolean) => {
        form.transform((data) => ({ ...data, allow }));
        form.post('/admin/assistants/authorize');
    };

    return (
        <FrontDoor
            title={`Let ${app} into ${store.name}?`}
            description={`It works in your name, ${auth?.name}, and never gets further than you do.`}
        >
            <div className="grid gap-5">
                {mayChange ? (
                    <AssistantReach
                        canChange={form.data.can_change}
                        onChange={(canChange) => form.setData('can_change', canChange)}
                    />
                ) : (
                    <p className="text-sm">It asks to look things up. It can&rsquo;t change anything.</p>
                )}
                <Notice tone={host ? 'info' : 'warning'}>
                    {host ? (
                        <>
                            You&rsquo;ll go back to <strong className="break-all">{host}</strong>. Only say yes if you
                            just asked that site to connect.
                        </>
                    ) : (
                        <>
                            This is a program on your own computer, and Slate can&rsquo;t check that it&rsquo;s really{' '}
                            {app}. Only say yes if you just started this yourself.
                        </>
                    )}
                </Notice>
                <div className="grid gap-2">
                    <Button disabled={form.processing} onClick={() => answer(true)}>
                        Yes, connect it
                    </Button>
                    <Button variant="outline" disabled={form.processing} onClick={() => answer(false)}>
                        No, don&rsquo;t
                    </Button>
                </div>
                <p className="text-xs text-muted-foreground">
                    What it reads here goes to the company that runs it. You can disconnect it under System, then AI
                    assistants.
                </p>
            </div>
        </FrontDoor>
    );
}
