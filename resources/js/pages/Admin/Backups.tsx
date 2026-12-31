import { PageHeader } from '@/components/admin';
import { BackupHistory, type BackupProps, BackupSettings } from '@/components/backups';

export default function Backups(props: BackupProps) {
    return (
        <>
            <PageHeader
                title="Backups"
                description="If the server breaks, a backup is your only way back. Choose when Slate makes one, and where copies go."
            />
            <BackupSettings {...props} />
            {props.installed && <BackupHistory {...props} />}
        </>
    );
}
