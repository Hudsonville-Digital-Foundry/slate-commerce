import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { Layers } from 'lucide-react';

import { Confirm, EditDialog, Empty, PageHeader } from '@/components/admin';
import { TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

interface Collection {
    id: number;
    title: string;
    handle: string;
    description: string;
    product_count: number;
}

export default function Collections({ collections }: { collections: Collection[] }) {
    return (
        <>
            <PageHeader ofStore title="Collections">
                <EditDialog title="Add collection" trigger={<Button>Add collection</Button>}>
                    {(close) => <CollectionForm close={close} />}
                </EditDialog>
            </PageHeader>
            {collections.length === 0 ? (
                <Empty icon={Layers} title="No collections yet">
                    Collections group products, such as Summer or Gifts. Add products to them on each product's page.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Collection</TableHead>
                                    <TableHead>Handle</TableHead>
                                    <TableHead>Products</TableHead>
                                    <TableHead>
                                        <span className="sr-only">Actions</span>
                                    </TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {collections.map((collection) => (
                                    <TableRow key={collection.id}>
                                        <TableCell className="font-medium">{collection.title}</TableCell>
                                        <TableCell>{collection.handle}</TableCell>
                                        <TableCell>{collection.product_count}</TableCell>
                                        <TableCell className="text-right">
                                            <EditDialog
                                                title={collection.title}
                                                trigger={
                                                    <Button variant="ghost" size="sm">
                                                        Edit
                                                    </Button>
                                                }
                                            >
                                                {(close) => <CollectionForm collection={collection} close={close} />}
                                            </EditDialog>
                                            <Confirm
                                                label="Delete"
                                                question={`Delete ${collection.title}? Its products stay.`}
                                                href={`/admin/collections/${collection.id}`}
                                            />
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
        </>
    );
}

function CollectionForm({ collection, close }: { collection?: Collection; close: () => void }) {
    const form = useForm({
        title: collection?.title ?? '',
        handle: collection?.handle ?? '',
        description: collection?.description ?? '',
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(collection ? 'put' : 'post', `/admin/collections${collection ? `/${collection.id}` : ''}`, {
            onSuccess: close,
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Title"
                required
                value={form.data.title}
                error={form.errors.title}
                onChange={(title) => form.setData('title', title)}
            />
            <TextField
                label="Handle"
                help="The last part of its address. Leave it empty to use the title."
                value={form.data.handle}
                error={form.errors.handle}
                onChange={(handle) => form.setData('handle', handle)}
            />
            <TextAreaField
                label="Description"
                value={form.data.description}
                onChange={(description) => form.setData('description', description)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
