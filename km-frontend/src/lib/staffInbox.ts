'use client';

// The admin team inbox: alerts from the work queues (a new worker ID check, a report, a payout
// request...) for the queues the staff member's role can act on. It replaces the member
// notifications the admin area used to show; a staff member's own member notifications never
// appear in the admin area.

import { useEffect, useState } from 'react';
import api from '@/lib/axios';

export interface InboxItem {
    id: number;
    created_at: string;
    kind: string;
    title: string;
    body: string;
    /** An admin page, such as /admin/worker-kyc */
    link: string;
    read: boolean;
}

export interface InboxPage {
    items: InboxItem[];
    unread: number;
    has_more: boolean;
}

/** Sent on window when the unread count changed on one page, so the bell catches up */
const UNREAD_EVENT = 'km-staff-inbox-unread';

export function announceUnread(unread: number) {
    if (typeof window !== 'undefined') window.dispatchEvent(new CustomEvent(UNREAD_EVENT, { detail: unread }));
}

export async function fetchInbox(limit = 200): Promise<InboxPage> {
    const res = await api.get<unknown, InboxPage>('/admin/inbox', { params: { limit } });
    return { items: res?.items ?? [], unread: res?.unread ?? 0, has_more: Boolean(res?.has_more) };
}

export async function markInboxRead(id: number): Promise<number> {
    const res = await api.post<unknown, { unread: number }>(`/admin/inbox/${id}/read`);
    announceUnread(res.unread);
    return res.unread;
}

export async function markInboxAllRead(): Promise<void> {
    await api.post('/admin/inbox/read-all');
    announceUnread(0);
}

/** Removes an alert from this staff member's inbox only; the rest of the team still sees it */
export async function dismissInboxItem(id: number): Promise<number> {
    const res = await api.delete<unknown, { unread: number }>(`/admin/inbox/${id}`);
    announceUnread(res.unread);
    return res.unread;
}

/**
 * The bell's unread count. It is fetched when the admin page changes (refreshKey), never on a
 * timer: a timer would keep the staff session alive while nobody is at the screen, and the
 * session must end after 30 minutes without use.
 */
export function useInboxUnread(enabled: boolean, refreshKey: string): number {
    const [unread, setUnread] = useState(0);

    useEffect(() => {
        if (!enabled) return;
        let stale = false;
        api.get<unknown, { unread: number }>('/admin/inbox/unread-count')
            .then((res) => { if (!stale) setUnread(res?.unread ?? 0); })
            .catch(() => { /* the bell just keeps its last count */ });
        return () => { stale = true; };
    }, [enabled, refreshKey]);

    useEffect(() => {
        const onChange = (e: Event) => setUnread(Number((e as CustomEvent<number>).detail) || 0);
        window.addEventListener(UNREAD_EVENT, onChange);
        return () => window.removeEventListener(UNREAD_EVENT, onChange);
    }, []);

    return enabled ? unread : 0;
}
