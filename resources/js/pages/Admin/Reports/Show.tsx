import { Link, usePage } from '@inertiajs/react';
import { Download } from 'lucide-react';
import { useState } from 'react';

import { Confirm, PageHeader } from '@/components/admin';
import { Select } from '@/components/field';
import { PeriodPicker } from '@/components/report-builder';
import { AskedChart, ReportTable } from '@/components/report-chart';
import { type Mailing, ReportEmails } from '@/components/report-emails';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { answerPath, complete, type Option, type Period, type Report, useAnswer, useMarks } from '@/lib/reports';

interface Props {
    report: Report;
    periods: Option[];
    mine: boolean;
    mailing: Mailing;
}

export default function ShowReport({ report, periods, mine, mailing }: Props) {
    const { stores = [] } = usePage().props;
    const question = complete(report.question);
    const [period, setPeriod] = useState<Period>(question.period);
    const [store, setStore] = useState('');

    const asked = useAnswer(answerPath(report.id, 'answer', { period, store }), useMarks());
    const { answer } = asked;

    return (
        <>
            <PageHeader
                title={report.name}
                description={report.description || undefined}
                back={{ href: '/admin/reports', label: 'Reports' }}
            >
                <Button asChild variant="outline">
                    <a href={answerPath(report.id, 'rows.csv', { period, store })} download>
                        <Download className="size-4" aria-hidden />
                        Download CSV
                    </a>
                </Button>
                <Button asChild variant="outline">
                    <Link href={`/admin/reports/create?copy=${report.id}`}>Make a copy</Link>
                </Button>
                {mine && (
                    <Button asChild>
                        <Link href={`/admin/reports/${report.id}/edit`}>Edit</Link>
                    </Button>
                )}
            </PageHeader>
            <div className="flex flex-wrap items-center gap-2">
                <PeriodPicker periods={periods} value={period} usual="As saved" onChange={setPeriod} />
                {stores.length > 1 && (
                    <Select
                        aria-label="Store"
                        value={store}
                        options={[
                            ['', 'All stores'],
                            ...stores.map(({ id, name }): [string, string] => [String(id), name]),
                        ]}
                        onChange={({ target }) => setStore(target.value)}
                    />
                )}
                {answer && <Updated at={answer.at} />}
            </div>
            <Card>
                <CardContent>
                    <AskedChart asked={asked} chart={report.chart} whole />
                </CardContent>
            </Card>
            {answer && report.chart !== 'table' && report.chart !== 'number' && answer.rows.length > 0 && (
                <Card>
                    <CardHeader>
                        <CardTitle>The numbers</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <ReportTable answer={answer} />
                    </CardContent>
                </Card>
            )}
            <ReportEmails
                path={`/admin/reports/${report.id}`}
                {...{ mailing, periods }}
                allTime={question.period.id === 'all'}
            />
            {mine && (
                <div>
                    <Confirm
                        label="Delete report"
                        question={`Delete "${report.name}"? It also comes off the dashboards that show it.`}
                        href={`/admin/reports/${report.id}`}
                    />
                </div>
            )}
        </>
    );
}

function Updated({ at }: { at: string }) {
    return (
        <span className="text-sm text-muted-foreground">
            Updates by itself. Last change at{' '}
            {new Date(at).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })}.
        </span>
    );
}
