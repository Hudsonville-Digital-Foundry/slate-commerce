import type { ReactNode } from 'react';

import { CheckField, TextField } from '@/components/field';

export interface BucketData {
    name: string;
    endpoint: string;
    region: string;
    path_style: boolean;
    access_key: string;
}

export type Service = 's3' | 'r2' | 'other';

export const services: [Service, string][] = [
    ['r2', 'Cloudflare R2'],
    ['s3', 'Amazon S3'],
    ['other', 'another S3-compatible service'],
];

const isR2 = (endpoint: string) =>
    URL.canParse(endpoint) && new URL(endpoint).hostname.endsWith('.r2.cloudflarestorage.com');

export function serviceOf({ endpoint }: BucketData): Service {
    if (isR2(endpoint)) {
        return 'r2';
    }

    return endpoint ? 'other' : 's3';
}

/** What to save, without what someone filled in for another service first. */
export const settingsFor = <T extends BucketData>(service: Service, values: T): T => ({
    ...values,
    endpoint: service === 's3' ? '' : values.endpoint,
    region: service === 'r2' ? 'auto' : values.region === 'auto' ? '' : values.region,
    path_style: service === 'other' && values.path_style,
});

interface Props {
    service: Service;
    data: BucketData & { secret_key: string };
    errors: Partial<Record<keyof BucketData | 'secret_key', string>>;
    hasSecretKey: boolean;
    /** What the key has to be allowed to do. */
    keyHelp: string;
    onChange: (change: Partial<BucketData & { secret_key: string }>) => void;
    /** Other fields about the bucket, before its keys. */
    children?: ReactNode;
}

/** Where a bucket is, and the keys to it. */
export function BucketFields({ service, data, errors, hasSecretKey, keyHelp, onChange, children }: Props) {
    return (
        <>
            <TextField
                label="Bucket"
                help="The name of a bucket that's only for this installation."
                required
                value={data.name}
                error={errors.name}
                onChange={(name) => onChange({ name })}
            />
            {service !== 's3' && (
                <TextField
                    label="Address of the service"
                    help={
                        service === 'r2'
                            ? "Cloudflare calls it the S3 API. You'll find it in the bucket's settings."
                            : 'Your storage service calls it the endpoint.'
                    }
                    type="url"
                    placeholder={
                        service === 'r2'
                            ? 'https://<account>.r2.cloudflarestorage.com'
                            : 'https://nyc3.digitaloceanspaces.com'
                    }
                    required
                    value={data.endpoint}
                    error={errors.endpoint}
                    onChange={(endpoint) => onChange({ endpoint })}
                />
            )}
            {service !== 'r2' && (
                <TextField
                    label="Region"
                    help="Where the bucket is, such as us-east-1. That's also what Slate uses if you leave it empty."
                    value={data.region === 'auto' ? '' : data.region}
                    error={errors.region}
                    onChange={(region) => onChange({ region })}
                />
            )}
            {children}
            <TextField
                label="Access key ID"
                help={
                    service === 's3'
                        ? `${keyHelp} Leave both keys empty if your server has an IAM role for that.`
                        : keyHelp
                }
                autoComplete="off"
                required={service !== 's3'}
                value={data.access_key}
                error={errors.access_key}
                onChange={(access_key) => onChange({ access_key })}
            />
            <TextField
                label="Secret access key"
                help={
                    hasSecretKey
                        ? "Slate has one already, and doesn't show it. Leave this empty to keep it."
                        : undefined
                }
                type="password"
                autoComplete="new-password"
                value={data.secret_key}
                error={errors.secret_key}
                onChange={(secret_key) => onChange({ secret_key })}
            />
            {service === 'other' && (
                <CheckField
                    label="The bucket's name goes behind the address, as with MinIO"
                    checked={data.path_style}
                    onChange={(path_style) => onChange({ path_style })}
                />
            )}
        </>
    );
}
