import { useHttp } from '@inertiajs/react';
import { ArrowDown, ArrowUp, Trash2 } from 'lucide-react';

import { TextAreaField, TextField } from '@/components/field';
import { ProductPicker } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { type Block, blockNames, type ProductChoice } from '@/lib/campaigns';

interface BlocksProps {
    blocks: Block[];
    /** Names of products by ID. */
    names: Record<number, string>;
    /** Changes what the form has by then, because images take a while to arrive. */
    onChange: (change: (blocks: Block[]) => Block[]) => void;
    onName: (product: ProductChoice) => void;
}

/** The parts of a campaign's email, from top to bottom. */
export function Blocks({ blocks, names, onChange, onName }: BlocksProps) {
    const move = (index: number, by: number) =>
        onChange((now) => {
            const moved = [...now];
            moved.splice(index + by, 0, ...moved.splice(index, 1));

            return moved;
        });

    return (
        <div className="grid gap-3">
            <ol className="grid gap-3">
                {blocks.map((block, index) => (
                    // Parts have no name of their own, and their fields are filled from the form...
                    // oxlint-disable-next-line react/no-array-index-key
                    <li key={index} className="grid gap-3 rounded-md border p-4">
                        <div className="flex items-center gap-1">
                            <p className="flex-1 text-sm font-medium">{blockNames[block.kind]}</p>
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                aria-label={`Move ${blockNames[block.kind].toLowerCase()} up`}
                                disabled={index === 0}
                                onClick={() => move(index, -1)}
                            >
                                <ArrowUp aria-hidden />
                            </Button>
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                aria-label={`Move ${blockNames[block.kind].toLowerCase()} down`}
                                disabled={index === blocks.length - 1}
                                onClick={() => move(index, 1)}
                            >
                                <ArrowDown aria-hidden />
                            </Button>
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                aria-label={`Remove ${blockNames[block.kind].toLowerCase()}`}
                                onClick={() => onChange((now) => now.filter((_, i) => i !== index))}
                            >
                                <Trash2 aria-hidden />
                            </Button>
                        </div>
                        <Fields
                            block={block}
                            name={names[block.product_id] ?? ''}
                            onName={onName}
                            onChange={(values) =>
                                onChange((now) => now.map((each, i) => (i === index ? { ...each, ...values } : each)))
                            }
                        />
                    </li>
                ))}
            </ol>
            <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm text-muted-foreground">Add</span>
                {(Object.keys(blockNames) as Block['kind'][]).map((kind) => (
                    <Button
                        key={kind}
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() =>
                            onChange((now) => [...now, { kind, text: '', url: '', image_url: '', product_id: 0 }])
                        }
                    >
                        {blockNames[kind]}
                    </Button>
                ))}
            </div>
        </div>
    );
}

interface FieldsProps {
    block: Block;
    name: string;
    onChange: (values: Partial<Block>) => void;
    onName: (product: ProductChoice) => void;
}

function Fields({ block, name, onChange, onName }: FieldsProps) {
    switch (block.kind) {
        case 'heading':
            return <TextField label="Text" value={block.text} onChange={(text) => onChange({ text })} />;
        case 'text':
            return <TextAreaField label="Text" value={block.text} onChange={(text) => onChange({ text })} />;
        case 'button':
            return (
                <div className="grid gap-3 sm:grid-cols-2">
                    <TextField label="Text" value={block.text} onChange={(text) => onChange({ text })} />
                    <Link block={block} onChange={onChange} />
                </div>
            );
        case 'image':
            return <ImageFields block={block} onChange={onChange} />;
        case 'product':
            return (
                <ProductPicker
                    title={name}
                    onChoose={(product) => {
                        onName(product);
                        onChange({ product_id: product.id });
                    }}
                />
            );
        case 'divider':
            return null;
    }
}

function Link({ block, onChange }: Pick<FieldsProps, 'block' | 'onChange'>) {
    return (
        <TextField
            label={block.kind === 'image' ? 'Link, if any' : 'Link'}
            type="url"
            placeholder="https://"
            value={block.url}
            onChange={(url) => onChange({ url })}
        />
    );
}

function ImageFields({ block, onChange }: Pick<FieldsProps, 'block' | 'onChange'>) {
    const upload = useHttp<{ image: File | null }, { url: string }>({ image: null });

    const send = (file: File | undefined) => {
        if (file) {
            upload.transform(() => ({ image: file }));
            void upload.post('/admin/products/images', { onSuccess: ({ url }) => onChange({ image_url: url }) });
        }
    };

    return (
        <div className="grid gap-3">
            {block.image_url && <img src={block.image_url} alt="" className="max-h-40 w-fit rounded-md border" />}
            <label className="grid justify-items-start gap-1.5 text-sm font-medium">
                {block.image_url ? 'Use another image' : 'Image'}
                <input
                    type="file"
                    accept="image/jpeg,image/png,image/gif"
                    className="text-sm font-normal"
                    disabled={upload.processing}
                    onChange={(event) => send(event.target.files?.[0])}
                />
                <span className="text-xs font-normal text-muted-foreground">
                    {upload.processing ? 'Uploading...' : 'JPEG, PNG or GIF. Some mail apps show no other kinds.'}
                </span>
            </label>
            {upload.errors.image && (
                <p role="alert" className="text-sm text-destructive">
                    {upload.errors.image}
                </p>
            )}
            <div className="grid gap-3 sm:grid-cols-2">
                <TextField
                    label="Description"
                    help="For people who can't see the image."
                    value={block.text}
                    onChange={(text) => onChange({ text })}
                />
                <Link block={block} onChange={onChange} />
            </div>
        </div>
    );
}
