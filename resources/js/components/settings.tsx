import { CheckField, SelectField, TextField } from '@/components/field';

export interface Setting {
    key: string;
    label: string;
    help: string;
    kind: '' | 'text' | 'secret' | 'toggle' | 'select';
    required: boolean;
    default?: string;
    options: string[] | null;
}

interface Props {
    settings: Setting[];
    values: Record<string, string>;
    /** The secrets that are filled in already. */
    stored: string[];
    errors: Record<string, string | undefined>;
    onChange: (values: Record<string, string>) => void;
}

/** The form of a module or of a connection. */
export function SettingFields({ settings, values, stored, errors, onChange }: Props) {
    return settings.map((setting) => {
        const value = values[setting.key] ?? '';
        const set = (next: string) => onChange({ ...values, [setting.key]: next });
        const shared = { label: setting.label, help: setting.help, error: errors[setting.key] };

        if (setting.kind === 'toggle') {
            return (
                <CheckField
                    key={setting.key}
                    label={setting.label}
                    help={setting.help}
                    checked={value === 'true'}
                    onChange={(checked) => set(String(checked))}
                />
            );
        }

        if (setting.kind === 'select') {
            return (
                <SelectField
                    key={setting.key}
                    {...shared}
                    value={value}
                    options={(setting.options ?? []).map((o): [string, string] => [
                        o,
                        o.charAt(0).toUpperCase() + o.slice(1),
                    ])}
                    onChange={set}
                />
            );
        }

        return (
            <TextField
                key={setting.key}
                {...shared}
                type={setting.kind === 'secret' ? 'password' : 'text'}
                autoComplete="off"
                placeholder={stored.includes(setting.key) ? 'Saved. Type to replace it.' : ''}
                value={value}
                onChange={set}
            />
        );
    });
}
