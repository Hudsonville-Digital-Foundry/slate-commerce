import { CopyAddress } from '@/components/copy-address';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';

/** What Meta's apps have to know about this store before anyone can sign in. */
export function ReturnAddress({ address }: { address: string }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>In your app at Meta</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-3 text-sm">
                <p>Add this address to the valid redirect addresses of your app, exactly as it is here:</p>
                <CopyAddress address={address} />
                <p className="text-muted-foreground">
                    The{' '}
                    <a
                        href="https://slate.hudsonvilledigital.com/docs/social-media/"
                        target="_blank"
                        rel="noreferrer"
                        className="underline underline-offset-4"
                    >
                        guide
                    </a>{' '}
                    takes you through each step.
                </p>
            </CardContent>
        </Card>
    );
}
