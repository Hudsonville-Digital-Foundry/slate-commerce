import { useHttp } from '@inertiajs/react';
import { Heading } from '@tiptap/extension-heading';
import { Image } from '@tiptap/extension-image';
import { TableKit } from '@tiptap/extension-table';
import { type Editor, EditorContent, Node, useEditor, useEditorState } from '@tiptap/react';
import { StarterKit } from '@tiptap/starter-kit';
import {
    Bold,
    Code,
    CodeXml,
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

import { FieldNote, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { playerOf } from '@/lib/embeds';
import { inLines, isPlain, tidy } from '@/lib/html';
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

/** Pages already have a title at the first level, and texts from elsewhere often have another. */
const Headings = Heading.extend({
    parseHTML: () => [
        { tag: 'h1', attrs: { level: 2 } },
        { tag: 'h2', attrs: { level: 2 } },
        { tag: 'h3', attrs: { level: 3 } },
        { tag: 'h4', attrs: { level: 4 } },
        { tag: 'h5', attrs: { level: 4 } },
        { tag: 'h6', attrs: { level: 4 } },
    ],
}).configure({ levels: [2, 3, 4] });

interface RichTextFieldProps {
    label: string;
    help?: string;
    error?: string;
    /** HTML. The editor starts with it, and doesn't follow later changes. */
    value: string;
    onChange: (html: string) => void;
    /** What it can have besides text. Without 'videos', the editor still keeps those that are there. */
    media?: 'pictures' | 'pictures and videos';
    /** Where pictures go, for staff who can't manage products. */
    uploadTo?: string;
    /** Whether staff can write the HTML themselves. The server has to take it as it is. */
    html?: boolean;
    /** Only what every mail app can show: bold, italic, links, and lists. */
    simple?: boolean;
}

/** A text with headings, lists, links and tables. */
export function RichTextField({
    label,
    help,
    error,
    value,
    onChange,
    media,
    uploadTo = '/admin/products/images',
    html = false,
    simple = false,
}: RichTextFieldProps) {
    const id = useId();
    const [source, setSource] = useState<string | null>(null);
    const note = error ?? help;
    const editor = useEditor({
        extensions: [
            StarterKit.configure({
                heading: false,
                ...(simple && { blockquote: false, code: false, codeBlock: false, horizontalRule: false }),
                link: { openOnClick: false, HTMLAttributes: { target: null, rel: null } },
            }),
            ...(simple ? [] : [Headings, TableKit.configure({ table: { resizable: false } })]),
            ...(media ? [Image, Embed] : []),
        ],
        content: value,
        editorProps: {
            attributes: {
                role: 'textbox',
                'aria-multiline': 'true',
                'aria-labelledby': `${id}-label`,
                ...(note ? { 'aria-describedby': `${id}-note` } : {}),
                class: cn('written px-4 py-3 outline-none', simple ? 'min-h-28' : html ? 'min-h-40' : 'min-h-64'),
            },
        },
        onUpdate: ({ editor: changed }) => onChange(changed.isEmpty ? '' : tidy(changed.getHTML())),
    });

    const toggleSource = () => {
        if (source === null) {
            setSource(inLines(value));
        } else {
            // The form keeps the HTML as it was written, until someone changes the text here...
            editor.commands.setContent(value, { emitUpdate: false });
            setSource(null);
        }
    };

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
                {source === null ? (
                    <>
                        <Toolbar
                            editor={editor}
                            media={media}
                            uploadTo={uploadTo}
                            simple={simple}
                            onSource={html ? toggleSource : undefined}
                        />
                        {html && !isPlain(value) && (
                            <p className="border-b bg-muted px-4 py-2 text-xs text-muted-foreground">
                                This text has custom HTML or styles that the editor can't show. They're safe unless you
                                change the text here. To keep them, use the HTML button instead.
                            </p>
                        )}
                        <EditorContent editor={editor} />
                    </>
                ) : (
                    <>
                        <div className="flex justify-end border-b p-1">
                            <Button type="button" variant="ghost" size="sm" onClick={toggleSource}>
                                Back to the editor
                            </Button>
                        </div>
                        <Textarea
                            aria-labelledby={`${id}-label`}
                            aria-describedby={note ? `${id}-note` : undefined}
                            spellCheck={false}
                            className="min-h-40 rounded-t-none border-0 px-4 py-3 font-mono shadow-none focus-visible:ring-0"
                            value={source}
                            onChange={(event) => {
                                setSource(event.target.value);
                                onChange(event.target.value);
                            }}
                        />
                    </>
                )}
            </div>
            <FieldNote id={`${id}-note`} error={error} help={help} />
        </div>
    );
}

type Panel = 'link' | 'image' | 'video' | null;

interface ToolbarProps {
    editor: Editor;
    media: RichTextFieldProps['media'];
    uploadTo: string;
    simple: boolean;
    onSource?: () => void;
}

function Toolbar({ editor, media, uploadTo, simple, onSource }: ToolbarProps) {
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
                {!simple && (
                    <>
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
                    </>
                )}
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
                {!simple && (
                    <>
                        <Tool icon={Quote} label="Quote" on={on.quote} run={() => chain().toggleBlockquote().run()} />
                        <Tool icon={Code} label="Code" on={on.code} run={() => chain().toggleCodeBlock().run()} />
                        <Tool
                            icon={Table}
                            label="Table"
                            on={on.table}
                            run={() =>
                                !on.table && chain().insertTable({ rows: 3, cols: 2, withHeaderRow: true }).run()
                            }
                        />
                    </>
                )}
                {media && (
                    <>
                        <Tool icon={ImagePlus} label="Picture" on={panel === 'image'} run={() => toggle('image')} />
                        {media === 'pictures and videos' && (
                            <Tool icon={Video} label="Video" on={panel === 'video'} run={() => toggle('video')} />
                        )}
                    </>
                )}
                <Tool icon={Undo2} label="Undo" disabled={!on.canUndo} run={() => chain().undo().run()} />
                <Tool icon={Redo2} label="Redo" disabled={!on.canRedo} run={() => chain().redo().run()} />
                {onSource && <Tool icon={CodeXml} label="HTML" run={onSource} />}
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
            {panel === 'image' && <ImagePanel editor={editor} uploadTo={uploadTo} close={() => setPanel(null)} />}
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

function ImagePanel({ editor, uploadTo, close }: PanelProps & { uploadTo: string }) {
    const [alt, setAlt] = useState('');
    const upload = useHttp<{ image: File | null }, { url: string }>({ image: null });

    const send = (file: File | undefined) => {
        if (file) {
            upload.transform(() => ({ image: file }));
            void upload.post(uploadTo, {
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
