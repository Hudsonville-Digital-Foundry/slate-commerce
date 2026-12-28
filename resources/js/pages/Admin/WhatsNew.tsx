import { PageHeader, ToneBadge } from '@/components/admin';
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Notes } from '@/components/whats-new';
import type { Release } from '@/lib/whats-new';

export default function WhatsNew({ releases, version }: { releases: Release[]; version: string }) {
    return (
        <>
            <PageHeader
                title="What’s new"
                description="What changed in Slate with each update, with the newest at the top."
            />
            {releases.map((release) => (
                <Card key={release.version} className="max-w-3xl">
                    <CardHeader>
                        <CardTitle>
                            <h2>Version {release.version.slice(1)}</h2>
                        </CardTitle>
                        {release.version === version && (
                            <CardAction>
                                <ToneBadge tone="good">You have this one</ToneBadge>
                            </CardAction>
                        )}
                    </CardHeader>
                    <CardContent>
                        <Notes release={release} heading="h3" />
                    </CardContent>
                </Card>
            ))}
        </>
    );
}
