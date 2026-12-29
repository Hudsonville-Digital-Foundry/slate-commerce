import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Notice, PageHeader } from '@/components/admin';
import { CheckField, TextField } from '@/components/field';
import { ReportBuilder, startWith } from '@/components/report-builder';
import { AskedChart } from '@/components/report-chart';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { complete, here, type Option, type Report, type Source, usePreview } from '@/lib/reports';

interface Props {
    report: Report | null;
    sources: Source[];
    periods: Option[];
    can_share: boolean;
    /** Where the report goes once it is saved. */
    dashboard: { id: number; name: string; shared: boolean } | null;
}

export default function ReportForm(props: Props) {
    return props.sources.length === 0 ? (
        <>
            <PageHeader title="New report" back={{ href: '/admin/reports', label: 'Reports' }} />
            <Notice tone="info">
                Your role doesn&apos;t let you see anything that a report could be about. Ask whoever manages your staff
                accounts to change that.
            </Notice>
        </>
    ) : (
        <Editor {...props} />
    );
}

function Editor({ report, sources, periods, can_share, dashboard }: Props) {
    const { currency } = usePage().props.store;
    const existing = report?.id ? report : null;

    const form = useForm(() => ({
        name: report?.name ?? '',
        description: report?.description ?? '',
        shared: report?.shared ?? dashboard?.shared ?? false,
        time_zone: report?.time_zone || here(),
        dashboard_id: dashboard?.id ?? 0,
        ...(report ? { chart: report.chart, question: complete(report.question) } : startWith(sources[0]!)),
    }));
    const { data, errors } = form;
    const asked = usePreview({ chart: data.chart, question: data.question, time_zone: data.time_zone });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(existing ? 'put' : 'post', existing ? `/admin/reports/${existing.id}` : '/admin/reports', {
            preserveScroll: true,
        });
    };

    const back = existing
        ? { href: `/admin/reports/${existing.id}`, label: existing.name }
        : dashboard
          ? { href: `/admin/dashboards/${dashboard.id}`, label: dashboard.name }
          : { href: '/admin/reports', label: 'Reports' };

    return (
        <form onSubmit={submit} className="grid grid-cols-1 gap-6">
            <PageHeader saves title={existing ? 'Edit report' : 'New report'} back={back}>
                <Button asChild variant="outline">
                    <Link href={back.href}>Cancel</Link>
                </Button>
                <Button type="submit" disabled={form.processing}>
                    {dashboard ? 'Save and add' : 'Save'}
                </Button>
            </PageHeader>
            <div className="grid items-start gap-6 lg:grid-cols-[21rem_minmax(0,1fr)]">
                <Card className="max-lg:order-2">
                    <CardContent>
                        <ReportBuilder
                            {...{ sources, periods, currency }}
                            chart={data.chart}
                            question={data.question}
                            onChange={(design) => form.setData((before) => ({ ...before, ...design }))}
                        />
                    </CardContent>
                </Card>
                <div className="grid min-w-0 gap-6 lg:sticky lg:top-6">
                    <Card>
                        <CardContent className="grid gap-4">
                            <TextField
                                label="Name"
                                required
                                maxLength={120}
                                placeholder="Such as Sales by product type"
                                value={data.name}
                                error={errors.name}
                                onChange={(name) => form.setData('name', name)}
                            />
                            <TextField
                                label="Description"
                                help="Optional. What someone should know when they read it."
                                value={data.description}
                                error={errors.description}
                                onChange={(description) => form.setData('description', description)}
                            />
                            {(can_share || data.shared) && (
                                <CheckField
                                    label="Share with everyone on staff"
                                    help="People only see the numbers that their role lets them see."
                                    checked={data.shared}
                                    onChange={(shared) => form.setData('shared', shared)}
                                />
                            )}
                            {errors.shared && <p className="text-sm text-destructive">{errors.shared}</p>}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>{data.name || 'Preview'}</CardTitle>
                        </CardHeader>
                        <CardContent>
                            {(errors as Record<string, string>).question && (
                                <p role="alert" className="mb-3 text-sm text-destructive">
                                    {(errors as Record<string, string>).question}
                                </p>
                            )}
                            <AskedChart asked={asked} chart={data.chart} />
                        </CardContent>
                    </Card>
                </div>
            </div>
        </form>
    );
}
