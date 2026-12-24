import { Notice } from '@/components/admin';
import { Card, CardContent } from '@/components/ui/card';
import { useMoney } from '@/lib/money';
import { type Results, share } from '@/lib/marketing';

export function OnlyLogged() {
    return (
        <Notice>
            This installation only writes its emails to the log, so nobody gets them. Set up sending with{' '}
            <code>MAIL_MAILER</code> first.
        </Notice>
    );
}

export function ResultCards({ results }: { results: Results }) {
    const { money } = useMoney();
    const cards = [
        ['Sent', results.sent.toLocaleString(), 'in the last 30 days'],
        ['Clicked', results.clicked.toLocaleString(), share(results.clicked, results.sent) || 'of the emails'],
        [
            'Orders after a click',
            results.orders.toLocaleString(),
            share(results.orders, results.sent) || 'of the emails',
        ],
        ['Sales from those', money(results.sales), 'after refunds'],
    ];

    return (
        <dl className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            {cards.map(([label, value, note]) => (
                <Card key={label}>
                    <CardContent>
                        <dt className="text-sm text-muted-foreground">{label}</dt>
                        <dd className="mt-1 text-2xl font-semibold tabular-nums">{value}</dd>
                        <dd className="text-xs text-muted-foreground">{note}</dd>
                    </CardContent>
                </Card>
            ))}
        </dl>
    );
}
