import { Link, router, useForm } from '@inertiajs/react';
import { SearchX, Star } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, PageHeader, Pager, Search, Status } from '@/components/admin';
import { Select, TextAreaField } from '@/components/field';
import { Stars } from '@/components/stars';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { formatDate } from '@/lib/money';
import type { Paginated, Review } from '@/types';

interface Props {
    reviews: Paginated<Review>;
    filters: { search: string; status: string };
}

const statuses: Record<Review['status'], string> = {
    pending: 'waiting',
    published: 'published',
    rejected: 'rejected',
};

export default function Reviews({ reviews, filters }: Props) {
    const filtered = Object.values(filters).some(Boolean);

    return (
        <>
            <PageHeader title="Reviews" description="Your shop shows a review after you publish it." />
            <Search path="/admin/reviews" placeholder="Product, name or text" filters={filters}>
                <Select
                    name="status"
                    aria-label="Status"
                    defaultValue={filters.status}
                    options={[
                        ['', 'Any status'],
                        ['pending', 'Waiting'],
                        ['published', 'Published'],
                        ['rejected', 'Rejected'],
                    ]}
                />
            </Search>
            {reviews.data.length === 0 ? (
                <Empty icon={filtered ? SearchX : Star} title={filtered ? 'No reviews match' : 'No reviews yet'}>
                    {filtered
                        ? 'Try another search, or clear the filters.'
                        : 'Customers can review a product from their account, or from the page of an order you sent.'}
                </Empty>
            ) : (
                <ul className="grid gap-4">
                    {reviews.data.map((review) => (
                        <li key={review.id}>
                            <ReviewCard review={review} />
                        </li>
                    ))}
                </ul>
            )}
            <Pager page={reviews} />
        </>
    );
}

function ReviewCard({ review }: { review: Review }) {
    const path = `/admin/reviews/${review.id}`;
    const decide = (status: Review['status']) =>
        router.put(path, { status, reply: review.reply }, { preserveScroll: true });

    return (
        <Card>
            <CardContent className="grid gap-3 text-sm">
                <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <Stars rating={review.rating} />
                    <Link
                        href={`/admin/products/${review.product_id}`}
                        className="font-medium underline-offset-4 hover:underline"
                    >
                        {review.product?.title}
                    </Link>
                    <span className="ml-auto">
                        <Status value={statuses[review.status]} />
                    </span>
                </div>
                <div className="grid max-w-prose gap-1">
                    {review.title && <p className="font-medium">{review.title}</p>}
                    {review.body ? (
                        <p className="break-words whitespace-pre-line">{review.body}</p>
                    ) : (
                        !review.title && <p className="text-muted-foreground">Only stars, no text.</p>
                    )}
                </div>
                <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-muted-foreground">
                    {review.customer ? (
                        <Link
                            href={`/admin/customers/${review.customer.id}`}
                            className="underline underline-offset-4 hover:text-foreground"
                        >
                            {review.name}
                        </Link>
                    ) : (
                        review.name
                    )}
                    <span>{formatDate(review.reviewed_at)}</span>
                    {review.verified && <Badge variant="secondary">Verified buyer</Badge>}
                </p>
                {review.reply && (
                    <div className="max-w-prose border-l-2 pl-3">
                        <p className="text-muted-foreground">Your reply</p>
                        <p className="break-words whitespace-pre-line">{review.reply}</p>
                    </div>
                )}
                <div className="flex flex-wrap gap-2">
                    {review.status !== 'published' && (
                        <Button size="sm" onClick={() => decide('published')}>
                            Publish
                        </Button>
                    )}
                    {review.status !== 'rejected' && (
                        <Button size="sm" variant="outline" onClick={() => decide('rejected')}>
                            {review.status === 'published' ? 'Take down' : 'Reject'}
                        </Button>
                    )}
                    <EditDialog
                        title={`Reply to ${review.name}`}
                        trigger={
                            <Button size="sm" variant="outline">
                                {review.reply ? 'Edit reply' : 'Reply'}
                            </Button>
                        }
                    >
                        {(close) => <ReplyForm review={review} close={close} />}
                    </EditDialog>
                    <Confirm label="Delete" question="Delete this review?" href={path} />
                </div>
            </CardContent>
        </Card>
    );
}

function ReplyForm({ review, close }: { review: Review; close: () => void }) {
    const form = useForm({ status: review.status, reply: review.reply });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/reviews/${review.id}`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextAreaField
                label="Your reply"
                help="Your shop shows it below the review. Leave it empty to remove it."
                value={form.data.reply}
                error={form.errors.reply}
                onChange={(reply) => form.setData('reply', reply)}
            />
            <Button disabled={form.processing} className="w-fit">
                Save reply
            </Button>
        </form>
    );
}
