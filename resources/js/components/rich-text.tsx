import { useHttp } from '@inertiajs/react';
import { Image } from '@tiptap/extension-image';
import { TableKit } from '@tiptap/extension-table';
import { type Editor, EditorContent, Node, useEditor, useEditorState } from '@tiptap/react';
import { StarterKit } from '@tiptap/starter-kit';
import {
    Bold,
    Code,
    Heading2,
    Heading3,
    ImagePlus,
    Italic,
    Link as LinkIcon,
    List,
    ListOrdered,
    type LucideIcon,
    Quote,
    Redo2,
    Table,
    Undo2,
    Video,
} from 'lucide-react';
import { type KeyboardEvent, useId, useState } from 'react';

import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { playerOf } from '@/lib/embeds';
import { cn } from '@/lib/utils';

/** A video of YouTube or Vimeo. */
const Embed = Node.create({
    name: 'embed',
    group: 'block',
    atom: true,
    addAttributes: () => ({ src: { default: null } }),
    parseHTML: () => [
        {
            tag: 'iframe[src]',
            getAttrs: (frame) => {
                const src = playerOf(frame.getAttribute('src') ?? '');

                return src ? { src } : false;
            },
        },
    ],
    renderHTML: ({ node }) => ['iframe', { src: node.attrs.src, title: 'Video' }],
});

interface RichTextFieldProps {
    label: string;
    help?: string;
    error?: string;
    /** HTML. The editor starts with it, and doesn't follow later changes. */
    value: string;
    onChange: (html: string) => void;
    /** Whether it can have pictures and videos. */
    media?: boolean;
}

/** A text with headings, lists, links and tables. The server cleans its HTML. */
export function RichTextField({ label, help, error, value, onChange, media = false }: RichTextFieldProps) {
    const id = useId();
    const note = error ?? help;
    const editor = useEditor({
        extensions: [
            StarterKit.configure({
                heading: { levels: [2, 3, 4] },
                link: { openOnClick: false, HTMLAttributes: { target: null, rel: null } },
            }),
            TableKit.configure({ table: { resizable: false } }),
            ...(media ? [Image, Embed] : []),
        ],
        content: value,
        editorProps: {
            attributes: {
                role: 'textbox',
                'aria-multiline': 'true',
                'aria-labelledby': `${id}-label`,
                ...(note ? { 'aria-describedby': `${id}-note` } : {}),
                class: 'written min-h-64 px-4 py-3 outline-none',
            },
        },
        onUpdate: ({ editor: changed }) => onChange(changed.isEmpty ? '' : changed.getHTML()),
    });

    return (
        <div className="grid min-w-0 gap-1.5">
            <span id={`${id}-label`} className="text-sm leading-none font-medium">
                {label}
            </span>
            <div
                className={cn(
                    'min-w-0 rounded-md border border-input bg-background shadow-xs focus-within:border-ring',
                    error && 'border-destructive',
                )}
            >
                <Toolbar editor={editor} media={media} />
                <EditorContent editor={editor} />
            </div>
            {note && (
                <p id={`${id}-note`} className={cn('text-xs text-muted-foreground', error && 'text-destructive')}>
                    {note}
                </p>
            )}
        </div>
    );
}

type Panel = 'link' | 'image' | 'video' | null;

function Toolbar({ editor, media }: { editor: Editor; media: boolean }) {
    const [panel, setPanel] = useState<Panel>(null);
    const on = useEditorState({
        editor,
        selector: ({ editor: now }) => ({
            bold: now.isActive('bold'),
            italic: now.isActive('italic'),
            h2: now.isActive('heading', { level: 2 }),
            h3: now.isActive('heading', { level: 3 }),
            bullets: now.isActive('bulletList'),
            numbers: now.isActive('orderedList'),
            quote: now.isActive('blockquote'),
            code: now.isActive('codeBlock'),
            link: now.isActive('link'),
            table: now.isActive('table'),
            canUndo: now.can().undo(),
            canRedo: now.can().redo(),
        }),
    });

    const chain = () => editor.chain().focus();
    const toggle = (which: Panel) => setPanel(panel === which ? null : which);

    return (
        <div className="sticky top-0 z-10 rounded-t-md border-b bg-background">
            <div role="toolbar" aria-label="Formatting" className="flex flex-wrap gap-0.5 p-1">
                <Tool
                    icon={Heading2}
                    label="Heading"
                    on={on.h2}
                    run={() => chain().toggleHeading({ level: 2 }).run()}
                />
                <Tool
                    icon={Heading3}
                    label="Smaller heading"
                    on={on.h3}
                    run={() => chain().toggleHeading({ level: 3 }).run()}
                />
                <Tool icon={Bold} label="Bold" on={on.bold} run={() => chain().toggleBold().run()} />
                <Tool icon={Italic} label="Italic" on={on.italic} run={() => chain().toggleItalic().run()} />
                <Tool icon={LinkIcon} label="Link" on={on.link || panel === 'link'} run={() => toggle('link')} />
                <Tool icon={List} label="Bulleted list" on={on.bullets} run={() => chain().toggleBulletList().run()} />
                <Tool
                    icon={ListOrdered}
                    label="Numbered list"
                    on={on.numbers}
                    run={() => chain().toggleOrderedList().run()}
                />
                <Tool icon={Quote} label="Quote" on={on.quote} run={() => chain().toggleBlockquote().run()} />
                <Tool icon={Code} label="Code" on={on.code} run={() => chain().toggleCodeBlock().run()} />
                <Tool
                    icon={Table}
                    label="Table"
                    on={on.table}
                    run={() => !on.table && chain().insertTable({ rows: 3, cols: 2, withHeaderRow: true }).run()}
                />
                {media && (
                    <>
                        <Tool icon={ImagePlus} label="Picture" on={panel === 'image'} run={() => toggle('image')} />
                        <Tool icon={Video} label="Video" on={panel === 'video'} run={() => toggle('video')} />
                    </>
                )}
                <Tool icon={Undo2} label="Undo" disabled={!on.canUndo} run={() => chain().undo().run()} />
                <Tool icon={Redo2} label="Redo" disabled={!on.canRedo} run={() => chain().redo().run()} />
            </div>
            {on.table && (
                <div className="flex flex-wrap gap-1 border-t p-1">
                    <Small label="Add row" run={() => chain().addRowAfter().run()} />
                    <Small label="Remove row" run={() => chain().deleteRow().run()} />
                    <Small label="Add column" run={() => chain().addColumnAfter().run()} />
                    <Small label="Remove column" run={() => chain().deleteColumn().run()} />
                    <Small label="Remove table" run={() => chain().deleteTable().run()} />
                </div>
            )}
            {panel === 'link' && <LinkPanel editor={editor} close={() => setPanel(null)} />}
            {panel === 'image' && <ImagePanel editor={editor} close={() => setPanel(null)} />}
            {panel === 'video' && <VideoPanel editor={editor} close={() => setPanel(null)} />}
        </div>
    );
}

interface ToolProps {
    icon: LucideIcon;
    label: string;
    on?: boolean;
    disabled?: boolean;
    run: () => void;
}

function Tool({ icon: Icon, label, on, disabled, run }: ToolProps) {
    return (
        <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={label}
            title={label}
            aria-pressed={on}
            disabled={disabled}
            className={cn(on && 'bg-accent')}
            // Keeps the cursor in the text...
            onMouseDown={(event) => event.preventDefault()}
            onClick={run}
        >
            <Icon aria-hidden />
        </Button>
    );
}

function Small({ label, run }: { label: string; run: () => void }) {
    return (
        <Button type="button" variant="ghost" size="xs" onClick={run}>
            {label}
        </Button>
    );
}

interface PanelProps {
    editor: Editor;
    close: () => void;
}

/** Enter would otherwise send the form around the editor. */
const onEnter = (run: () => void) => (event: KeyboardEvent) => {
    if (event.key === 'Enter') {
        event.preventDefault();
        run();
    }
};

function LinkPanel({ editor, close }: PanelProps) {
    const [href, setHref] = useState<string>(editor.getAttributes('link').href ?? '');

    const save = () => {
        const target = /^(\/|#|[a-z]+:)/i.test(href.trim()) ? href.trim() : `https://${href.trim()}`;
        const chain = editor.chain().focus();

        if (href.trim() === '') {
            chain.extendMarkRange('link').unsetLink().run();
        } else if (editor.state.selection.empty && !editor.isActive('link')) {
            chain
                .insertContent({ type: 'text', text: href.trim(), marks: [{ type: 'link', attrs: { href: target } }] })
                .run();
        } else {
            chain.extendMarkRange('link').setLink({ href: target }).run();
        }

        close();
    };

    return (
        <div className="flex flex-wrap items-end gap-2 border-t p-3">
            <TextField
                label="Link to"
                placeholder="https:// or /products/mug"
                className="min-w-48 flex-1"
                value={href}
                onChange={setHref}
                onKeyDown={onEnter(save)}
            />
            <Button type="button" variant="outline" onClick={save}>
                {href.trim() === '' ? 'Remove link' : 'Save link'}
            </Button>
        </div>
    );
}

function ImagePanel({ editor, close }: PanelProps) {
    const [alt, setAlt] = useState('');
    const upload = useHttp<{ image: File | null }, { url: string }>({ image: null });

    const send = (file: File | undefined) => {
        if (file) {
            upload.transform(() => ({ image: file }));
            void upload.post('/admin/products/images', {
                onSuccess: ({ url }) => {
                    editor.chain().focus().setImage({ src: url, alt }).run();
                    close();
                },
            });
        }
    };

    return (
        <div className="grid gap-3 border-t p-3">
            <TextField
                label="Description"
                help="For people who can't see the picture. Write it before you choose the file."
                value={alt}
                onChange={setAlt}
                onKeyDown={onEnter(() => undefined)}
            />
            <label className="grid justify-items-start gap-1.5 text-sm font-medium">
                Picture
                <input
                    type="file"
                    accept="image/jpeg,image/png,image/webp,image/gif"
                    className="max-w-full text-sm font-normal"
                    disabled={upload.processing}
                    onChange={(event) => send(event.target.files?.[0])}
                />
            </label>
            {upload.processing && <p className="text-xs text-muted-foreground">Uploading...</p>}
            {upload.errors.image && (
                <p role="alert" className="text-sm text-destructive">
                    {upload.errors.image}
                </p>
            )}
        </div>
    );
}

function VideoPanel({ editor, close }: PanelProps) {
    const [address, setAddress] = useState('');
    const [refused, setRefused] = useState(false);

    const save = () => {
        const src = playerOf(address);
        setRefused(src === null);

        if (src) {
            editor.chain().focus().insertContent({ type: 'embed', attrs: { src } }).run();
            close();
        }
    };

    return (
        <div className="flex flex-wrap items-end gap-2 border-t p-3">
            <TextField
                label="Link to a video on YouTube or Vimeo"
                className="min-w-48 flex-1"
                error={refused ? 'This is no video on YouTube or Vimeo.' : undefined}
                value={address}
                onChange={setAddress}
                onKeyDown={onEnter(save)}
            />
            <Button type="button" variant="outline" onClick={save}>
                Add video
            </Button>
        </div>
    );
}
