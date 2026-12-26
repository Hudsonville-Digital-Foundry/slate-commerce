import { Link, useForm, useHttp } from '@inertiajs/react';
import { FileBox, SearchX } from 'lucide-react';
import { type FormEvent, useEffect, useState } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader, Pager, Search } from '@/components/admin';
import { SelectField, TextField } from '@/components/field';
import { Finder, VariantFinder } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { nameOf } from '@/lib/parts';
import type { Paginated, Variant } from '@/types';

interface PrintFile {
    id: number;
    variant_id: number;
    file_id: number;
    file_name: string;
    plate: number;
    plate_name: string;
    printer: string;
    makes: number;
    needs: number;
    variant: Variant;
}

interface LibraryFile {
    id: number;
    name: string;
    printer: string;
    seconds: number;
}

interface Plate {
    index: number;
    name: string;
}

interface Props {
    files: Paginated<PrintFile>;
    filters: { search: string };
}

export default function Files({ files, filters }: Props) {
    return (
        <>
            <PageHeader
                title="Print files"
                description="Which file in Bambuddy makes which product."
                back={{ href: '/admin/prints', label: 'Prints' }}
            >
                <EditDialog title="Add a print file" trigger={<Button>Add a print file</Button>}>
                    {(close) => <FileForm close={close} />}
                </EditDialog>
            </PageHeader>
            {files.data.some(({ variant }) => variant.track_inventory) && (
                <Notice>
                    Slate only prints to order what it doesn't keep a count of. When you count something's stock, an
                    order takes one from your shelf. To print it for every order, switch off Count stock on the product.
                </Notice>
            )}
            <Search path="/admin/print-files" placeholder="Product, SKU, or file" filters={filters} />
            {files.data.length === 0 ? (
                <Empty
                    icon={filters.search ? SearchX : FileBox}
                    title={filters.search ? 'No print files match' : 'No print files yet'}
                >
                    {filters.search
                        ? 'Try another search.'
                        : 'Upload your sliced files to Bambuddy first. Then add them here, one for each product or part that you print.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Product</TableHead>
                                    <TableHead>File</TableHead>
                                    <TableHead>Printer</TableHead>
                                    <TableHead className="text-right">In one print</TableHead>
                                    <TableHead className="text-right">For one product</TableHead>
                                    <TableHead />
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {files.data.map((file) => (
                                    <TableRow key={file.id}>
                                        <TableCell>
                                            <Link
                                                href={`/admin/products/${file.variant.product?.id}/edit`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {nameOf(file.variant)}
                                            </Link>
                                            <p className="text-xs text-muted-foreground">{file.variant.sku}</p>
                                            {file.variant.track_inventory && (
                                                <p className="text-xs text-warning">Stock is counted, not printed</p>
                                            )}
                                        </TableCell>
                                        <TableCell className="break-all">
                                            {file.file_name}
                                            {file.plate > 0 && (
                                                <p className="text-xs text-muted-foreground">
                                                    {file.plate_name || `Plate ${file.plate}`}
                                                </p>
                                            )}
                                        </TableCell>
                                        <TableCell>{file.printer}</TableCell>
                                        <TableCell className="text-right tabular-nums">{file.makes}</TableCell>
                                        <TableCell className="text-right tabular-nums">{file.needs}</TableCell>
                                        <TableCell className="text-right">
                                            <EditDialog
                                                title={nameOf(file.variant)}
                                                trigger={
                                                    <Button
                                                        variant="ghost"
                                                        size="sm"
                                                        aria-label={`Change ${file.file_name} for ${nameOf(file.variant)}`}
                                                    >
                                                        Change
                                                    </Button>
                                                }
                                            >
                                                {(close) => <FileForm file={file} close={close} />}
                                            </EditDialog>
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={files} />
        </>
    );
}

function FileForm({ file, close }: { file?: PrintFile; close: () => void }) {
    const [variant, setVariant] = useState(file ? nameOf(file.variant) : '');
    const [chosen, setChosen] = useState(file?.file_name ?? '');
    const [plates, setPlates] = useState<Plate[]>([]);
    const library = useHttp<Record<string, never>, { plates: Plate[] }>({});
    const form = useForm({
        variant_id: file?.variant_id ?? 0,
        file_id: file?.file_id ?? 0,
        plate: file?.plate ?? 0,
        makes: file?.makes ?? 1,
        needs: file?.needs ?? 1,
    });

    const showPlates = (id: number) =>
        void library.get(`/admin/print-files/library/${id}`, {
            onSuccess: ({ plates: found }) => {
                setPlates(found);
                form.setData((data) => ({
                    ...data,
                    plate:
                        found.length < 2 ? 0 : found.some((p) => p.index === data.plate) ? data.plate : found[0].index,
                }));
            },
        });

    // Its plates may have changed since it was chosen...
    useEffect(() => {
        if (file) {
            showPlates(file.file_id);
        }
    }, []);

    const chooseFile = (found: LibraryFile | null) => {
        setChosen(found?.name ?? '');
        setPlates([]);
        form.setData((data) => ({ ...data, file_id: found?.id ?? 0, plate: 0 }));

        if (found) {
            showPlates(found.id);
        }
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        const options = { onSuccess: close, preserveScroll: true };

        if (file) {
            form.put(`/admin/print-files/${file.id}`, options);
        } else {
            form.post('/admin/print-files', options);
        }
    };

    const fileError =
        form.errors.file_id ?? Object.values(library.errors as Record<string, string | undefined>).find(Boolean);

    return (
        <form onSubmit={submit} className="grid gap-5">
            {!file && (
                <Choice
                    label="Product"
                    chosen={variant}
                    error={form.errors.variant_id}
                    clear={() => {
                        setVariant('');
                        form.setData('variant_id', 0);
                    }}
                >
                    <VariantFinder
                        nothing="No product matches."
                        onChoose={(found) => {
                            setVariant([found.title, found.variant].filter(Boolean).join(', '));
                            form.setData('variant_id', found.id);
                        }}
                    />
                </Choice>
            )}
            <Choice label="File in Bambuddy" chosen={chosen} error={fileError} clear={() => chooseFile(null)}>
                <Finder<LibraryFile>
                    path="/admin/print-files/library"
                    label="Name of the file"
                    nothing="No sliced file matches. Upload it to Bambuddy's file manager first."
                    onChoose={chooseFile}
                    describe={(found) => (
                        <span className="min-w-0">
                            <span className="font-medium break-all">{found.name}</span>
                            <span className="block text-muted-foreground">
                                {[found.printer, durationOf(found.seconds)].filter(Boolean).join(', ')}
                            </span>
                        </span>
                    )}
                />
            </Choice>
            {plates.length > 1 && (
                <SelectField
                    label="Plate"
                    help="Add the file again for each other plate that this product needs."
                    value={String(form.data.plate)}
                    error={form.errors.plate}
                    options={plates.map((p): [string, string] => [
                        String(p.index),
                        p.name ? `${p.index}: ${p.name}` : `Plate ${p.index}`,
                    ])}
                    onChange={(plate) => form.setData('plate', Number(plate))}
                />
            )}
            <div className="grid gap-4 sm:grid-cols-2">
                <TextField
                    label="In one print"
                    help="How many come off the plate each time."
                    type="number"
                    min={1}
                    required
                    value={String(form.data.makes)}
                    error={form.errors.makes}
                    onChange={(makes) => form.setData('makes', Number(makes))}
                />
                <TextField
                    label="For one product"
                    help="How many of them go into one that you sell."
                    type="number"
                    min={1}
                    required
                    value={String(form.data.needs)}
                    error={form.errors.needs}
                    onChange={(needs) => form.setData('needs', Number(needs))}
                />
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2">
                <Button disabled={form.processing || library.processing}>{file ? 'Save' : 'Add print file'}</Button>
                {file && (
                    <Confirm
                        label="Remove"
                        question="Stop printing this file for new orders? What's in the queue already stays there."
                        href={`/admin/print-files/${file.id}`}
                    />
                )}
            </div>
        </form>
    );
}

interface ChoiceProps {
    label: string;
    chosen: string;
    error?: string;
    clear: () => void;
    children: React.ReactNode;
}

function Choice({ label, chosen, error, clear, children }: ChoiceProps) {
    return (
        <div className="grid min-w-0 gap-2 text-sm">
            <p className="font-medium">{label}</p>
            {chosen ? (
                <div className="flex items-center justify-between gap-3">
                    <p className="min-w-0 break-all">{chosen}</p>
                    <Button type="button" variant="ghost" size="sm" onClick={clear}>
                        Change
                    </Button>
                </div>
            ) : (
                children
            )}
            {error && (
                <p role="alert" className="text-destructive">
                    {error}
                </p>
            )}
        </div>
    );
}

function durationOf(seconds: number) {
    const minutes = Math.round(seconds / 60);

    if (minutes === 0) {
        return '';
    }

    return minutes < 60 ? `${minutes} min` : `${Math.floor(minutes / 60)} h ${minutes % 60} min`;
}
