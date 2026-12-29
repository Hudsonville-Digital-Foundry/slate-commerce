import { Link, usePage } from '@inertiajs/react';

import { FrontDoor } from '@/components/front-door';
import { BackupCodes, type SecondStep, SecondStepSettings } from '@/components/second-step';
import { Button } from '@/components/ui/button';

/** Where someone ends up who has no second step yet, in a shop that asks everyone for one. */
export default function SetUpSecondStep({ second_step }: { second_step: SecondStep }) {
    const { props, flash } = usePage();
    const on = second_step.app || second_step.phone !== '';

    if (on) {
        return (
            <FrontDoor title="Your second step is on" description="From now on, we'll ask for a code when you sign in.">
                <div className="grid gap-4">
                    {flash.backup_codes && <BackupCodes codes={flash.backup_codes} />}
                    <Button asChild>
                        <Link href="/admin">{flash.backup_codes ? "I've saved them, continue" : 'Continue'}</Link>
                    </Button>
                </div>
            </FrontDoor>
        );
    }

    return (
        <FrontDoor
            title="Set up your second step"
            description={`${props.store.name} asks everyone on the staff for a code when they sign in. It takes a minute, and you'll need your phone.`}
        >
            <div className="grid gap-6">
                <SecondStepSettings step={second_step} />
                <Link
                    href="/admin/logout"
                    method="post"
                    as="button"
                    className="w-fit justify-self-center rounded text-sm text-muted-foreground underline underline-offset-4 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                >
                    Sign out
                </Link>
            </div>
        </FrontDoor>
    );
}
