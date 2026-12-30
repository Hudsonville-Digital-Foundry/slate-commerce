import { type Account, type CodePhone, type SavedAddress, SlateError, type Texts } from '@slate-commerce/storefront';
import { type FormEvent, type ReactNode, useEffect, useState } from 'react';

import { LinkButton, useAttempt } from '@/components/account';
import { AddressFields, emptyAddress, type Regions } from '@/components/address';
import { CheckField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { account, slate } from '@/lib/account';
import type { Address } from '@/types';

export function Profile({ found }: { found: Account }) {
    const [profile, setProfile] = useState({
        first_name: found.first_name,
        last_name: found.last_name,
        phone: found.phone,
        accepts_marketing: found.accepts_marketing,
    });
    const { busy, attempt, says } = useAttempt();
    const set = (key: 'first_name' | 'last_name' | 'phone') => (value: string) =>
        setProfile({ ...profile, [key]: value });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        void attempt(() => account.update(profile), 'Your details are saved.');
    };

    return (
        <form onSubmit={submit} className="grid gap-4 sm:grid-cols-2">
            <TextField
                label="First name"
                autoComplete="given-name"
                maxLength={100}
                value={profile.first_name}
                onChange={set('first_name')}
            />
            <TextField
                label="Last name"
                autoComplete="family-name"
                maxLength={100}
                value={profile.last_name}
                onChange={set('last_name')}
            />
            <TextField
                className="sm:col-span-2"
                label="Phone"
                type="tel"
                autoComplete="tel"
                maxLength={30}
                value={profile.phone}
                onChange={set('phone')}
            />
            <div className="grid gap-4 sm:col-span-2">
                <CheckField
                    label="Send me news and offers by email"
                    checked={profile.accepts_marketing}
                    onChange={(accepts) => setProfile({ ...profile, accepts_marketing: accepts })}
                />
                {says}
                <Button disabled={busy} className="w-fit">
                    Save
                </Button>
            </div>
        </form>
    );
}

interface AddressesProps {
    addresses: SavedAddress[];
    countries: string[];
    regions: Regions;
}

export function Addresses({ addresses, countries, regions }: AddressesProps) {
    const [editing, setEditing] = useState<SavedAddress | 'new' | null>(null);
    const { busy, attempt, says } = useAttempt();

    if (editing) {
        return (
            <AddressForm
                saved={editing === 'new' ? null : editing}
                close={() => setEditing(null)}
                {...{ countries, regions }}
            />
        );
    }

    return (
        <div className="grid gap-4">
            {addresses.length === 0 && <p>Save an address, and the checkout fills it in for you.</p>}
            <ul className="grid gap-4 sm:grid-cols-2">
                {addresses.map((address) => (
                    <li key={address.id} className="grid content-between gap-3 rounded-lg border p-4">
                        <address className="break-words not-italic">
                            {[
                                `${address.first_name} ${address.last_name}`,
                                address.company,
                                address.address1,
                                address.address2,
                                [address.city, address.region, address.postal_code].filter(Boolean).join(', '),
                                address.country,
                            ]
                                .filter((line) => line.trim())
                                .map((line) => (
                                    <div key={line}>{line}</div>
                                ))}
                            {address.is_default && <div className="text-muted-foreground">Default</div>}
                        </address>
                        <div className="flex gap-4">
                            <LinkButton label={`Change ${address.address1}`} onClick={() => setEditing(address)}>
                                Change
                            </LinkButton>
                            <LinkButton
                                disabled={busy}
                                label={`Delete ${address.address1}`}
                                onClick={() => attempt(() => account.deleteAddress(address.id))}
                            >
                                Delete
                            </LinkButton>
                        </div>
                    </li>
                ))}
            </ul>
            {says}
            <Button variant="outline" className="w-fit" onClick={() => setEditing('new')}>
                Add an address
            </Button>
        </div>
    );
}

interface AddressFormProps {
    saved: SavedAddress | null;
    countries: string[];
    regions: Regions;
    close: () => void;
}

function AddressForm({ saved, countries, regions, close }: AddressFormProps) {
    const {
        id,
        is_default: wasDefault,
        ...known
    } = saved ?? {
        id: undefined,
        is_default: false,
        ...emptyAddress,
        country: countries.length === 1 ? countries[0]! : '',
    };
    const [address, setAddress] = useState<Address>(known);
    const [isDefault, setDefault] = useState(wasDefault);
    const [errors, setErrors] = useState<Record<string, string[]>>({});
    const { busy, attempt, says } = useAttempt();

    const submit = (event: FormEvent) => {
        event.preventDefault();
        void attempt(async () => {
            try {
                await account.saveAddress({ ...address, is_default: isDefault }, id);
                close();
            } catch (error) {
                setErrors(error instanceof SlateError ? error.errors : {});

                throw error;
            }
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <AddressFields
                kind="shipping"
                legend={saved ? 'Change the address' : 'Add an address'}
                address={address}
                countries={countries}
                regions={regions}
                errorOf={(key) => errors[key]?.[0]}
                onChange={setAddress}
            />
            <CheckField label="Use this one by default" checked={isDefault} onChange={setDefault} />
            {says}
            <div className="flex gap-2">
                <Button disabled={busy}>Save address</Button>
                <Button type="button" variant="outline" onClick={close}>
                    Cancel
                </Button>
            </div>
        </form>
    );
}

/** Asks for a mobile number. */
function PhoneForm({ phone, label, wording, onSend }: PhoneFormProps) {
    const [number, setNumber] = useState(phone);
    const { busy, attempt, says } = useAttempt();

    const submit = (event: FormEvent) => {
        event.preventDefault();
        void attempt(() => onSend(number));
    };

    return (
        <form onSubmit={submit} className="grid max-w-sm gap-3">
            <TextField
                label="Mobile number"
                type="tel"
                autoComplete="tel"
                required
                maxLength={30}
                value={number}
                onChange={setNumber}
            />
            <p className="text-xs text-muted-foreground">{wording}</p>
            {says}
            <Button variant="outline" disabled={busy} className="w-fit">
                {label}
            </Button>
        </form>
    );
}

interface PhoneFormProps {
    phone: string;
    label: string;
    wording: ReactNode;
    onSend: (phone: string) => Promise<unknown>;
}

/** Loads something that a store may not have, for which the SDK says null. */
function useOptional<T>(load: () => Promise<T | null>) {
    const [found, setFound] = useState<T | null>(null);

    useEffect(() => {
        load()
            .then(setFound)
            // The rest of the page is still good without it.
            .catch(() => undefined);
    }, [load]);

    return [found, setFound] as const;
}

export function MarketingTexts({ phone }: { phone: string }) {
    const [texts, setTexts] = useOptional<Texts>(slate.account.texts);
    const { busy, attempt, says } = useAttempt();

    if (!texts) {
        return null;
    }

    const status = {
        none: 'We can text you about offers and your points.',
        invited: `We sent a text to ${texts.phone}. Reply ${texts.keyword} to it to get our texts.`,
        joined: `You're getting our texts at ${texts.phone}.`,
        stopped: `You've stopped our texts to ${texts.phone}. Changed your mind? Text START to ${texts.number} from that phone.`,
    }[texts.status];

    return (
        <Part title="Text messages" text={status}>
            {texts.status === 'joined' ? (
                <Button
                    variant="outline"
                    className="w-fit"
                    disabled={busy}
                    onClick={() => attempt(async () => setTexts(await slate.account.stopTexts()))}
                >
                    Stop texts
                </Button>
            ) : (
                <PhoneForm
                    phone={phone}
                    label="Text me to confirm"
                    wording={texts.wording}
                    onSend={async (number) => setTexts(await slate.account.requestTexts(number))}
                />
            )}
            {says}
        </Part>
    );
}

export function CodesByText({ phone }: { phone: string }) {
    const [found, setFound] = useOptional<CodePhone>(slate.account.codePhone);
    const [code, setCode] = useState('');
    const { busy, attempt, says } = useAttempt();

    if (!found) {
        return null;
    }

    if (found.sent) {
        const confirm = (event: FormEvent) => {
            event.preventDefault();
            void attempt(async () => {
                setFound(await slate.account.confirmCodePhone(code));
                setCode('');
            });
        };

        return (
            <Part
                title="Sign in by text"
                text="We've texted you a code. Enter it here to confirm that the number is yours."
            >
                <form onSubmit={confirm} className="grid max-w-sm gap-3">
                    <TextField
                        label="Code from the text"
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        required
                        maxLength={20}
                        value={code}
                        onChange={setCode}
                    />
                    {says}
                    <Button variant="outline" disabled={busy} className="w-fit">
                        Confirm my number
                    </Button>
                </form>
            </Part>
        );
    }

    return (
        <Part
            title="Sign in by text"
            text={
                found.phone
                    ? `When you sign in, you can get your code by text at ${found.phone}. We can still email it too.`
                    : 'Want your sign-in codes by text? Add your number.'
            }
        >
            {found.phone ? (
                <Button
                    variant="outline"
                    className="w-fit"
                    disabled={busy}
                    onClick={() => attempt(async () => setFound(await slate.account.removeCodePhone()))}
                >
                    Stop texting me codes
                </Button>
            ) : (
                <PhoneForm
                    phone={phone}
                    label="Text me a code"
                    wording="We'll text you a code now, and whenever you ask for one to sign in. Message and data rates may apply."
                    onSend={async (number) => setFound(await slate.account.requestCodePhone(number))}
                />
            )}
            {says}
        </Part>
    );
}

export function Part({ title, text, children }: { title: string; text?: string; children: ReactNode }) {
    return (
        <section className="grid gap-4 border-t pt-6 first:border-0 first:pt-0">
            <div className="grid gap-1">
                <h3 className="font-semibold">{title}</h3>
                {text && <p className="break-words text-muted-foreground">{text}</p>}
            </div>
            {children}
        </section>
    );
}
