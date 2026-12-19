'use client';

import React, { useState, useEffect, useMemo, useCallback } from 'react';
import { useRouter } from 'next/navigation';
import { ArrowsClockwiseIcon, BellIcon, ChecksIcon, CheckIcon, CurrencyInrIcon, FlagIcon, GraduationCapIcon, IdentificationCardIcon, MegaphoneIcon, TrashIcon } from '@phosphor-icons/react';
import Pagination from '@/components/ui/Pagination';
import { AdminPageHeader, AdminPanel, EmptyState, FilterTabs, SearchInput, SkeletonRows, btn, cx } from '@/components/admin/ui';
import { notify } from "@/lib/notify";
import { announceUnread, dismissInboxItem, fetchInbox, markInboxAllRead, markInboxRead, type InboxItem } from '@/lib/staffInbox';

// The admin team inbox: alerts from the work queues this staff member's role can act on. A staff
// member's own member notifications (connections, chats, wallet) never show here.
const CATEGORIES = [
    { id: 'all', label: 'All', icon: BellIcon },
    { id: 'verification', label: 'Verification', icon: IdentificationCardIcon },
    { id: 'reports', label: 'Reports', icon: FlagIcon },
    { id: 'money', label: 'Payouts and disputes', icon: CurrencyInrIcon },
    { id: 'experts', label: 'Experts', icon: GraduationCapIcon },
    { id: 'ads', label: 'Ads', icon: MegaphoneIcon },
] as const;

// Alert kinds (from the backend's access.Notify calls) by category
const KIND_PREFIXES: Record<string, string[]> = {
    verification: ['kyc.', 'certification.', 'police.'],
    reports: ['post.', 'story.', 'chat.', 'session.'],
    money: ['withdrawal.', 'topup_refund.', 'dispute.'],
    experts: ['expert.'],
    ads: ['ad.'],
};

const matchesCategory = (item: InboxItem, category: string) =>
    category === 'all' || (KIND_PREFIXES[category] ?? []).some((p) => item.kind.startsWith(p));

export default function AdminNotificationsPage() {
    const router = useRouter();

    const [selectedCategory, setSelectedCategory] = useState<string>('all');
    const [searchQuery, setSearchQuery] = useState<string>('');
    const [feedItems, setFeedItems] = useState<InboxItem[]>([]);
    const [loading, setLoading] = useState<boolean>(true);
    const [isMarkingAll, setIsMarkingAll] = useState<boolean>(false);
    const [actionInProgressId, setActionInProgressId] = useState<number | null>(null);

    // Pagination state
    const [currentPage, setCurrentPage] = useState<number>(1);
    const [pageSize, setPageSize] = useState<number>(15);

    // Initial and refreshed fetch
    const loadNotifications = useCallback(async () => {
        setLoading(true);
        try {
            const res = await fetchInbox(200);
            setFeedItems(res.items);
            announceUnread(res.unread);
        } catch (err) {
            console.error('Failed to load the admin inbox:', err);
            notify.error(err, "Notifications couldn’t be loaded.");
            setFeedItems([]);
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        loadNotifications();
    }, [loadNotifications]);

    // Reset pagination to page 1 whenever category or search filter changes
    useEffect(() => {
        setCurrentPage(1);
    }, [selectedCategory, searchQuery]);

    // Calculate unread system notifications count
    const unreadSystemCount = useMemo(() => {
        return feedItems.filter((item) => !item.read).length;
    }, [feedItems]);

    // Handle Mark All As Read
    const handleMarkAllRead = async () => {
        if (isMarkingAll || unreadSystemCount === 0) return;
        setIsMarkingAll(true);
        try {
            setFeedItems((prev) => prev.map((item) => ({ ...item, read: true })));
            await markInboxAllRead();
        } catch (err) {
            console.error('Failed to mark all as read:', err);
            notify.error(err, "Couldn't mark them as read.");
            void loadNotifications();
        } finally {
            setIsMarkingAll(false);
        }
    };

    // Handle Single Mark as Read
    const handleMarkSingleRead = async (e: React.MouseEvent, id: number) => {
        e.stopPropagation();
        setActionInProgressId(id);
        try {
            setFeedItems((prev) =>
                prev.map((item) => (item.id === id ? { ...item, read: true } : item))
            );
            await markInboxRead(id);
        } catch (err) {
            console.error('Failed to mark notification as read:', err);
        } finally {
            setActionInProgressId(null);
        }
    };

    // Delete: removes it from this staff member's inbox only; the rest of the team still sees it
    const handleDelete = async (e: React.MouseEvent, id: number) => {
        e.stopPropagation();
        setActionInProgressId(id);
        try {
            setFeedItems((prev) => prev.filter((item) => item.id !== id));
            await dismissInboxItem(id);
        } catch (err) {
            console.error('Failed to delete notification:', err);
            notify.error(err, "Couldn't delete it.");
            void loadNotifications();
        } finally {
            setActionInProgressId(null);
        }
    };

    // Card click navigation
    const handleCardClick = async (item: InboxItem) => {
        if (!item.read) {
            setFeedItems((prev) =>
                prev.map((n) => (n.id === item.id ? { ...n, read: true } : n))
            );
            markInboxRead(item.id).catch(() => {});
        }
        // Alerts only ever link to admin pages
        if (item.link.startsWith('/admin')) {
            router.push(item.link);
        }
    };

    // Filter by selected category and client search query
    const filteredFeedItems = useMemo(() => {
        return feedItems.filter((item) => {
            if (!matchesCategory(item, selectedCategory)) return false;
            if (!searchQuery.trim()) return true;
            const q = searchQuery.toLowerCase().trim();
            const title = item.title.toLowerCase();
            const msg = item.body.toLowerCase();
            const cat = (CATEGORIES.find((c) => c.id !== 'all' && matchesCategory(item, c.id))?.label || '').toLowerCase();
            return title.includes(q) || msg.includes(q) || cat.includes(q);
        });
    }, [feedItems, selectedCategory, searchQuery]);

    // Paginated subset
    const totalPages = Math.max(1, Math.ceil(filteredFeedItems.length / pageSize));

    useEffect(() => {
        if (currentPage > totalPages && totalPages > 0) {
            setCurrentPage(totalPages);
        }
    }, [currentPage, totalPages]);

    const paginatedFeedItems = useMemo(() => {
        const startIndex = (currentPage - 1) * pageSize;
        return filteredFeedItems.slice(startIndex, startIndex + pageSize);
    }, [filteredFeedItems, currentPage, pageSize]);

    // Relative timestamp helper
    const formatTime = (dateStr: string) => {
        if (!dateStr) return '';
        try {
            const now = new Date();
            const date = new Date(dateStr);
            const diffSec = Math.floor((now.getTime() - date.getTime()) / 1000);
            if (diffSec < 60) return 'Just now';
            const diffMin = Math.floor(diffSec / 60);
            if (diffMin < 60) return `${diffMin}m ago`;
            const diffHr = Math.floor(diffMin / 60);
            if (diffHr < 24) return `${diffHr}h ago`;
            const diffDay = Math.floor(diffHr / 24);
            if (diffDay === 1) return 'Yesterday';
            if (diffDay < 7) return `${diffDay}d ago`;
            return date.toLocaleDateString('en-IN', { month: 'short', day: 'numeric', year: 'numeric' });
        } catch {
            return '';
        }
    };

    // The first category (after "All") an item falls in, for its icon and label
    // An alert kind with no tab of its own gets the bell and no category label
    const categoryOf = (item: InboxItem): { label: string; icon: typeof BellIcon } =>
        CATEGORIES.find((c) => c.id !== 'all' && matchesCategory(item, c.id)) ?? { label: '', icon: BellIcon };

    return (
        <div>
            <AdminPageHeader
                title="Notifications"
                description="Team inbox: new work in the queues your role looks after"
                actions={
                    <>
                        <button type="button" onClick={loadNotifications} disabled={loading} className={btn.icon} aria-label="Refresh">
                            <ArrowsClockwiseIcon size={18} className={loading ? 'animate-spin' : ''} aria-hidden="true" />
                        </button>
                        <button type="button" onClick={handleMarkAllRead} disabled={isMarkingAll || unreadSystemCount === 0} className={btn.secondary}>
                            <ChecksIcon size={16} aria-hidden="true" />
                            Mark all as read
                        </button>
                    </>
                }
            />

            <AdminPanel>
                <div className="flex flex-col gap-3 px-5 py-4 border-b border-km-border-subtle">
                    <div className="flex items-center justify-between gap-3">
                        <SearchInput value={searchQuery} onChange={setSearchQuery} placeholder="Search notifications" className="w-full sm:max-w-sm" />
                        {!loading && (
                            <span className="hidden sm:inline shrink-0 text-sm text-km-text-secondary font-inter">
                                {unreadSystemCount > 0 ? `${unreadSystemCount} unread` : 'All read'}
                            </span>
                        )}
                    </div>
                    <div className="overflow-x-auto -mx-1 px-1">
                        <FilterTabs
                            value={selectedCategory}
                            onChange={setSelectedCategory}
                            options={CATEGORIES.map((c) => ({ value: c.id as string, label: c.label }))}
                        />
                    </div>
                </div>

                {loading ? (
                    <SkeletonRows rows={6} />
                ) : filteredFeedItems.length === 0 ? (
                    <EmptyState
                        icon={BellIcon}
                        title={searchQuery || selectedCategory !== 'all' ? 'No matching notifications' : 'No notifications'}
                        description={searchQuery || selectedCategory !== 'all' ? 'Try a different search or category.' : 'New ID checks, reports, payout requests and other work for your role show up here.'}
                    />
                ) : (
                    <>
                        <ul className="divide-y divide-km-border-subtle">
                            {paginatedFeedItems.map((item) => {
                                const cat = categoryOf(item);
                                const CatIcon = cat.icon;
                                const isBusy = actionInProgressId === item.id;
                                const clickable = item.link.startsWith('/admin');

                                return (
                                    <li key={item.id} className={cx('relative flex items-start gap-3 px-5 py-4 transition-colors hover:bg-km-surface', !item.read && 'bg-blue-50/40')}>
                                        {!item.read && <span className="absolute left-0 top-0 bottom-0 w-[3px] bg-km-accent" aria-hidden="true" />}
                                        <CatIcon size={22} className="mt-0.5 shrink-0 text-km-text-secondary" aria-hidden="true" />

                                        <button
                                            type="button"
                                            onClick={() => handleCardClick(item)}
                                            className={cx('flex-1 min-w-0 text-left', clickable ? 'cursor-pointer' : 'cursor-default')}
                                        >
                                            <p className={cx('text-sm break-words line-clamp-2', item.read ? 'font-medium text-km-text-primary' : 'font-semibold text-km-heading')}>
                                                {!item.read && <span className="sr-only">Unread: </span>}
                                                {item.title}
                                            </p>
                                            {item.body && <p className="mt-0.5 text-sm text-km-text-secondary line-clamp-2">{item.body}</p>}
                                            <p className="mt-1 text-xs text-km-text-muted">
                                                {[cat.label, formatTime(item.created_at)].filter(Boolean).join(' · ')}
                                            </p>
                                        </button>

                                        <div className="flex items-center shrink-0">
                                            {!item.read && (
                                                <button
                                                    type="button"
                                                    onClick={(e) => handleMarkSingleRead(e, item.id)}
                                                    disabled={isBusy}
                                                    className={btn.icon}
                                                    aria-label="Mark as read"
                                                    title="Mark as read"
                                                >
                                                    <CheckIcon size={18} aria-hidden="true" />
                                                </button>
                                            )}
                                            <button
                                                type="button"
                                                onClick={(e) => handleDelete(e, item.id)}
                                                disabled={isBusy}
                                                className={`${btn.icon} hover:text-red-600`}
                                                aria-label="Delete notification"
                                                title="Delete"
                                            >
                                                <TrashIcon size={18} aria-hidden="true" />
                                            </button>
                                        </div>
                                    </li>
                                );
                            })}
                        </ul>

                        <div className="flex flex-col sm:flex-row items-center justify-between gap-3 px-5 py-4 border-t border-km-border-subtle">
                            <div className="flex items-center gap-3 text-sm text-km-text-secondary">
                                <span className="font-inter">
                                    {(currentPage - 1) * pageSize + 1}–{Math.min(currentPage * pageSize, filteredFeedItems.length)} of {filteredFeedItems.length}
                                </span>
                                <label className="flex items-center gap-1.5">
                                    <span className="sr-only sm:not-sr-only">Per page</span>
                                    <select
                                        value={pageSize}
                                        onChange={(e) => {
                                            setPageSize(Number(e.target.value));
                                            setCurrentPage(1);
                                        }}
                                        className="h-8 px-2 rounded-lg border border-km-border bg-km-surface-card text-sm text-km-text-primary cursor-pointer outline-none focus:border-km-blue"
                                    >
                                        <option value={15}>15</option>
                                        <option value={25}>25</option>
                                        <option value={50}>50</option>
                                    </select>
                                </label>
                            </div>
                            {totalPages > 1 && (
                                <Pagination current={currentPage} total={totalPages} onPageChange={setCurrentPage} />
                            )}
                        </div>
                    </>
                )}
            </AdminPanel>
        </div>
    );
}
