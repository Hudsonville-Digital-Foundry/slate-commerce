import { Link, usePage } from '@inertiajs/react';
import { BookOpen, CalendarDays, FileText, Newspaper, SearchX } from 'lucide-react';

import { Empty, PageHeader, Pager, Search, Status } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { type ArticleSummary, desks, kinds, type WebsiteKind } from '@/lib/articles';
import { formatDate } from '@/lib/money';
import { cn } from '@/lib/utils';
import type { Paginated } from '@/types';

const root = '/admin/website';
const icons = { post: Newspaper, page: FileText, event: CalendarDays, guide: BookOpen };

interface Props {
    articles: Paginated<ArticleSummary>;
    filters: { kind: WebsiteKind; search: string };
}

export default function Website({ articles, filters }: Props) {
    const { kind, search } = filters;
    const { desks: open } = usePage().props;
    const names = kinds[kind];
    const add = (
        <Button asChild>
            <Link href={`${root}/articles/create?kind=${kind}`}>{names.add}</Link>
        </Button>
    );

    return (
        <>
            <PageHeader ofStore title="Website" description="What your site says, besides your products.">
                {add}
            </PageHeader>
            <nav aria-label="Kinds" className="flex gap-1 border-b">
                {Object.entries(kinds)
                    .filter(([each]) => {
                        const desk = desks[each as WebsiteKind];

                        return !desk || open?.includes(desk);
                    })
                    .map(([each, { many }]) => (
                        <Link
                            key={each}
                            href={`${root}?kind=${each}`}
                            aria-current={each === kind ? 'page' : undefined}
                            className={cn(
                                '-mb-px border-b-2 border-transparent px-3 py-2 text-sm font-medium text-muted-foreground hover:text-foreground',
                                each === kind && 'border-primary text-foreground',
                            )}
                        >
                            {many}
                        </Link>
                    ))}
            </nav>
            <Search key={kind} path={root} placeholder="Title" filters={filters}>
                <input type="hidden" name="kind" value={kind} />
            </Search>
            {articles.data.length === 0 ? (
                search ? (
                    <Empty icon={SearchX} title="Nothing matches">
                        Try another search.
                    </Empty>
                ) : (
                    <Empty icon={icons[kind]} title={names.none} action={add}>
                        {names.about}
                    </Empty>
                )
            ) : (
                <div className="overflow-x-auto rounded-lg border bg-card">
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Title</TableHead>
                                <TableHead>Status</TableHead>
                                {kind === 'post' && <TableHead>Author</TableHead>}
                                <TableHead>Published</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {articles.data.map((article) => (
                                <TableRow key={article.id}>
                                    <TableCell className="min-w-56 whitespace-normal">
                                        <Link
                                            href={`${root}/articles/${article.id}`}
                                            className="font-medium underline-offset-4 hover:underline"
                                        >
                                            {article.title}
                                        </Link>
                                        <span className="block text-xs text-muted-foreground">
                                            {article.handle ? names.folder + article.handle : 'Only for your staff'}
                                        </span>
                                    </TableCell>
                                    <TableCell>
                                        <Status value={article.status} />
                                        {article.changed && article.status !== 'draft' && (
                                            <span className="mt-1 block text-xs text-muted-foreground">
                                                Changes not published
                                            </span>
                                        )}
                                    </TableCell>
                                    {kind === 'post' && <TableCell>{article.author}</TableCell>}
                                    <TableCell>{article.published_at && formatDate(article.published_at)}</TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </div>
            )}
            <Pager page={articles} />
        </>
    );
}
