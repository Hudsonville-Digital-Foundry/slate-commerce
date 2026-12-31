import { router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useEffect, useState } from 'react';

import { Notice, PageHeader } from '@/components/admin';
import {
    type BucketData,
    BucketFields,
    type Service,
    serviceOf,
    services,
    settingsFor,
} from '@/components/bucket-fields';
import { SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

const guide = 'https://slate.hudsonvilledigital.com/docs/images/#using-a-bucket-and-a-cdn';

interface Bucket extends BucketData {
    url: string;
}

interface Files {
    server: number;
    bucket: number;
}

interface Move {
    status: '' | 'waiting' | 'running' | 'done';
    moved: number;
    failed: number;
    problem: string;
}

interface Props {
    uses_bucket: boolean;
    /** Whether .env on the server still says where images go. */
    in_env: boolean;
    bucket: Bucket;
    has_secret_key: boolean;
    files: Files;
    move: Move;
}

export default function Storage({
    uses_bucket: usesBucket,
    in_env: inEnv,
    bucket,
    has_secret_key,
    files,
    move,
}: Props) {
    return (
        <>
            <PageHeader
                title="Image storage"
                description="Where Slate keeps the images and videos of your products and pages."
            />
            {inEnv && usesBucket && (
                <Notice tone="info">
                    <span>
                        These settings come from the file .env on your server right now. Once you save them here, Slate
                        stops reading them there.
                    </span>
                </Notice>
            )}
            <StorageForm usesBucket={usesBucket} bucket={bucket} hasSecretKey={has_secret_key} />
            <Moving usesBucket={usesBucket} inEnv={inEnv} files={files} move={move} />
        </>
    );
}

function StorageForm({
    usesBucket,
    bucket,
    hasSecretKey,
}: {
    usesBucket: boolean;
    bucket: Bucket;
    hasSecretKey: boolean;
}) {
    const { errors: pageErrors } = usePage().props;
    const [service, setService] = useState<Service | 'server'>(() => (usesBucket ? serviceOf(bucket) : 'server'));
    const form = useForm({ ...bucket, secret_key: '' });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((values) => ({
            ...(service === 'server' ? values : settingsFor(service, values)),
            uses_bucket: service !== 'server',
        }));
        form.put('/admin/storage', { preserveScroll: true, onSuccess: () => form.setData('secret_key', '') });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Where new images go</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    Your own server is fine for most shops. A storage service takes the work of sending images off it,
                    and shoppers far away see them sooner.{' '}
                    <a
                        href={guide}
                        target="_blank"
                        rel="noreferrer"
                        className="font-medium text-foreground underline underline-offset-4"
                    >
                        How to set one up
                    </a>
                </p>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-md gap-4">
                    {pageErrors.storage && <Notice tone="danger">{pageErrors.storage}</Notice>}
                    <SelectField
                        label="Keep them"
                        value={service}
                        options={[
                            ['server', 'On this server'],
                            ...services.map(([id, name]): [string, string] => [id, `In ${name}`]),
                        ]}
                        onChange={(value) => setService(value as Service | 'server')}
                    />
                    {service !== 'server' && (
                        <BucketFields
                            service={service}
                            data={data}
                            errors={errors}
                            hasSecretKey={hasSecretKey}
                            keyHelp="It needs to read, write, and delete files in this bucket."
                            onChange={(change) => form.setData({ ...data, ...change })}
                        >
                            <TextField
                                label="Public address"
                                help={
                                    service === 'r2'
                                        ? 'The domain you connected to the bucket. Shoppers get your images from here.'
                                        : 'The address of the CDN in front of the bucket. Without one, leave this empty and make the bucket itself public.'
                                }
                                type="url"
                                placeholder="https://images.example.com"
                                required={service === 'r2'}
                                value={data.url}
                                error={errors.url}
                                onChange={(url) => form.setData('url', url)}
                            />
                        </BucketFields>
                    )}
                    <Button disabled={form.processing} className="w-fit">
                        {service === 'server' ? 'Save' : form.processing ? 'Trying it…' : 'Try it and save'}
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

const count = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'file' : 'files'}`;

function Moving({ usesBucket, inEnv, files, move }: { usesBucket: boolean; inEnv: boolean; files: Files; move: Move }) {
    const [starting, setStarting] = useState(false);
    const left = usesBucket ? files.server : files.bucket;
    const busy = move.status === 'waiting' || move.status === 'running';

    useEffect(() => {
        if (!busy) {
            return;
        }
        const timer = setInterval(() => router.reload({ only: ['files', 'move'] }), 3000);

        return () => clearInterval(timer);
    }, [busy]);

    if (left === 0 && move.status === '') {
        return null;
    }

    const [from, to] = usesBucket ? ['on your server', 'to the bucket'] : ['in the bucket', 'to your server'];

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Images and videos you already have</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground" aria-live="polite">
                    {left > 0
                        ? `${count(left)} ${left === 1 ? 'is' : 'are'} still ${from}. Shoppers keep seeing them either way.`
                        : `Everything is ${usesBucket ? 'in the bucket' : 'on your server'}.`}
                </p>
            </CardHeader>
            <CardContent className="grid max-w-2xl empty:hidden gap-4 text-sm">
                {move.problem && <Notice tone="danger">{move.problem}</Notice>}
                {move.status === 'done' && move.failed > 0 && (
                    <Notice>
                        <span>
                            Slate couldn&rsquo;t move {count(move.failed)}. The server&rsquo;s log says why. If the
                            originals are gone, upload those images again.
                        </span>
                    </Notice>
                )}
                {busy ? (
                    <p>
                        Slate is moving them {to}: {count(move.moved)} done so far. You can leave this page.
                    </p>
                ) : inEnv ? (
                    left > 0 && (
                        <p>
                            Save the settings above to move them from here, or run{' '}
                            <code className="rounded bg-muted px-1 py-0.5">./slate images:process</code> on the server.
                        </p>
                    )
                ) : (
                    left > 0 && (
                        <Button
                            variant="outline"
                            className="w-fit"
                            disabled={starting}
                            onClick={() =>
                                router.post(
                                    '/admin/storage/moves',
                                    {},
                                    {
                                        preserveScroll: true,
                                        onStart: () => setStarting(true),
                                        onFinish: () => setStarting(false),
                                    },
                                )
                            }
                        >
                            Move them {to}
                        </Button>
                    )
                )}
            </CardContent>
        </Card>
    );
}
