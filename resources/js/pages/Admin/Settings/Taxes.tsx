import { PageHeader } from '@/components/admin';
import { type TaxProps, TaxRates } from '@/components/tax-rates';

export default function Taxes(props: TaxProps) {
    return (
        <>
            <PageHeader title="Tax" />
            <TaxRates {...props} />
        </>
    );
}
