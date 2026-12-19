'use client';

import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import type { Icon } from '@phosphor-icons/react';
import {
    ArrowCounterClockwiseIcon,
    ArrowsClockwiseIcon,
    BankIcon,
    BuildingOfficeIcon,
    CaretRightIcon,
    CertificateIcon,
    ChatCircleTextIcon,
    ChatsCircleIcon,
    CheckCircleIcon,
    FilmStripIcon,
    FlagIcon,
    HandshakeIcon,
    IdentificationBadgeIcon,
    IdentificationCardIcon,
    LightningIcon,
    PoliceCarIcon,
    ProhibitIcon,
    ScrollIcon,
    ShieldWarningIcon,
    StorefrontIcon,
    UserCircleCheckIcon,
    UsersThreeIcon,
    WarningCircleIcon,
} from '@phosphor-icons/react';
import api from '@/lib/axios';
import { errorText } from '@/lib/notify';
import { AdminPageHeader, AdminPanel, btn, cx } from '@/components/admin/ui';
import { FEATURES } from '@/config/features';
import { allowed, ruleFor, type StaffMe } from '@/lib/adminNav';

// Role home pages (admin platform phase A03). The server sends a count only for the queues the
// staff member's role may open, so each role (custom ones too) sees its own work. Instant live
// ops and support cases add their cards in later phases.

type Card = { label: string; href: string; icon: Icon; hint: string; alertAbove?: number };

const CARDS: Record<string, Card & { section: string }> = {
    companies_pending: { section: 'Verification', label: 'Companies to verify', href: '/admin/companies', icon: BuildingOfficeIcon, hint: 'Waiting for a check' },
    certifications_pending: { section: 'Verification', label: 'Certificates to check', href: '/admin/certifications', icon: CertificateIcon, hint: 'Waiting for review' },
    police_pending: { section: 'Verification', label: 'Police verifications', href: '/admin/police-verifications', icon: PoliceCarIcon, hint: 'Waiting for review' },
    experts_pending: { section: 'Verification', label: 'Expert requests', href: '/admin/expert-requests', icon: IdentificationBadgeIcon, hint: 'Waiting for approval' },
    worker_kyc_pending: { section: 'Verification', label: 'Worker KYC', href: '/admin/worker-kyc', icon: IdentificationCardIcon, hint: 'New or being reviewed' },
    post_reports_open: { section: 'Reports', label: 'Post reports', href: '/admin/post-reports', icon: FlagIcon, hint: 'Reported posts not decided' },
    story_reports_open: { section: 'Reports', label: 'Story reports', href: '/admin/story-reports', icon: FilmStripIcon, hint: 'Reported stories not decided' },
    chat_reports_open: { section: 'Reports', label: 'Chat reports', href: '/admin/chat-reports', icon: ChatCircleTextIcon, hint: 'New or being reviewed' },
    session_reports_open: { section: 'Reports', label: 'Session reports', href: '/admin/session-reports', icon: ChatsCircleIcon, hint: 'Mentorship sessions reported' },
    recruiter_ads_review: { section: 'Reports', label: 'Recruiter ads to approve', href: '/admin/recruiter-ads', icon: StorefrontIcon, hint: 'New ads and changes' },
    withdrawals_waiting: { section: 'Money', label: 'Withdrawals', href: '/admin/payouts', icon: BankIcon, hint: 'Requested or processing' },
    topup_refunds_waiting: { section: 'Money', label: 'Top-up refunds', href: '/admin/topup-refunds', icon: ArrowCounterClockwiseIcon, hint: 'Requested' },
    referral_payouts_owed: { section: 'Money', label: 'Referral payouts owed', href: '/admin/referrals', icon: HandshakeIcon, hint: 'Cash not paid yet' },
    disputes_open: { section: 'Money', label: 'Wallet disputes', href: '/admin/disputes', icon: ShieldWarningIcon, hint: 'Open or being reviewed', alertAbove: 0 },
    bookings_dispatching: { section: 'Instant bookings now', label: 'Finding a worker', href: '', icon: LightningIcon, hint: 'Waiting for a worker to accept' },
    bookings_accepted: { section: 'Instant bookings now', label: 'Worker on the way', href: '', icon: UserCircleCheckIcon, hint: 'Accepted, not started' },
    bookings_in_progress: { section: 'Instant bookings now', label: 'Work in progress', href: '', icon: CheckCircleIcon, hint: 'Started, not finished' },
    staff_online: { section: 'Team', label: 'Staff signed in now', href: '/admin/staff', icon: UsersThreeIcon, hint: 'Used admin in the last 30 minutes' },
    staff_active: { section: 'Team', label: 'Active staff', href: '/admin/staff', icon: UsersThreeIcon, hint: 'Everyone who can sign in' },
    denied_today: { section: 'Team', label: 'Refused attempts', href: '/admin/audit', icon: ProhibitIcon, hint: 'Last 24 hours', alertAbove: 4 },
};
const SECTIONS = ['Verification', 'Reports', 'Money', 'Instant bookings now', 'Team'];

interface HomeResponse {
    role_key: string;
    counts: { key: string; count: number }[];
    recent_audit?: { id: number; at: string; action: string; staff_name?: string; target_type?: string }[];
}

export default function RoleHome({ me, embedded }: { me: StaffMe | null; embedded?: boolean }) {
    const [data, setData] = useState<HomeResponse | null>(null);
    const [error, setError] = useState('');
    const [loading, setLoading] = useState(true);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            setData(await api.get<unknown, HomeResponse>('/admin/home'));
        } catch (err) {
            // A role without the dashboard permission: an empty home, not an error
            if ((err as { status?: number }).status === 403) {
                setData({ role_key: me?.staff.role_key ?? '', counts: [] });
                return;
            }
            setError(errorText(err, "Couldn't load your home page."));
        } finally {
            setLoading(false);
        }
    }, [me?.staff.role_key]);

    useEffect(() => { load(); }, [load]);

    const counts = (data?.counts ?? []).filter((c) => CARDS[c.key] && (c.key !== 'story_reports_open' || FEATURES.STORIES));
    const sections = SECTIONS
        .map((s) => ({ title: s, items: counts.filter((c) => CARDS[c.key].section === s) }))
        .filter((s) => s.items.length > 0);
    const firstName = (me?.staff.name || '').split(/\s+/)[0];

    return (
        <div className="space-y-6">
            {!embedded && (
                <AdminPageHeader
                    title={firstName ? `Welcome, ${firstName}` : 'Welcome'}
                    description={me ? `${me.staff.role_name} home: the work waiting for you` : 'The work waiting for you'}
                    actions={
                        <button type="button" onClick={load} disabled={loading} className={btn.secondary}>
                            <ArrowsClockwiseIcon size={16} className={loading ? 'animate-spin' : ''} aria-hidden="true" />
                            {loading ? 'Refreshing' : 'Refresh'}
                        </button>
                    }
                />
            )}

            {error && (
                <div role="alert" className="flex items-center gap-2 px-4 py-3 rounded-xl bg-amber-50 border border-amber-200 text-sm text-amber-800">
                    <WarningCircleIcon size={18} className="text-amber-600 shrink-0" aria-hidden="true" />
                    {error}
                </div>
            )}

            {loading && !data && (
                <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4" aria-busy="true">
                    {Array.from({ length: 4 }, (_, i) => <div key={i} className="h-28 rounded-2xl bg-km-border-subtle animate-pulse" />)}
                </div>
            )}

            {data && sections.length === 0 && !embedded && (
                <AdminPanel bodyClassName="p-6">
                    <p className="text-sm font-semibold text-km-heading">Nothing is waiting for you</p>
                    <p className="mt-1 text-sm text-km-text-secondary">Your role has no queues to work through yet. Use the menu to open the pages you can use.</p>
                </AdminPanel>
            )}

            {sections.map((s) => (
                <section key={s.title} aria-labelledby={`home-${s.title}`}>
                    <h2 id={`home-${s.title}`} className="text-sm font-semibold text-km-text-secondary mb-2">{s.title}</h2>
                    <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
                        {s.items.map((c) => <CountCard key={c.key} card={CARDS[c.key]} count={c.count} me={me} />)}
                    </div>
                </section>
            ))}

            {data?.recent_audit && (
                <AdminPanel title="Recent audit entries" actions={<Link href="/admin/audit" className="text-sm font-medium text-km-link hover:underline">Open the audit log</Link>}>
                    {data.recent_audit.length === 0 ? (
                        <p className="px-5 py-4 text-sm text-km-text-secondary">Nothing logged yet.</p>
                    ) : (
                        <ul className="divide-y divide-km-border-subtle">
                            {data.recent_audit.map((a) => (
                                <li key={a.id} className="flex items-start gap-3 px-5 py-3">
                                    <ScrollIcon size={18} className="mt-0.5 shrink-0 text-km-text-secondary" aria-hidden="true" />
                                    <div className="min-w-0 flex-1">
                                        <p className="text-sm text-km-text-primary truncate">{a.action}{a.target_type ? ` on ${a.target_type}` : ''}</p>
                                        <p className="text-xs text-km-text-secondary truncate">{a.staff_name || 'Unknown staff'}</p>
                                    </div>
                                    <span className="text-xs text-km-text-secondary shrink-0 font-inter">
                                        {new Date(a.at).toLocaleString('en-IN', { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' })}
                                    </span>
                                </li>
                            ))}
                        </ul>
                    )}
                </AdminPanel>
            )}
        </div>
    );
}

function CountCard({ card, count, me }: { card: Card; count: number; me: StaffMe | null }) {
    // Link only to pages this role may open
    const rule = card.href ? ruleFor(card.href) : undefined;
    const href = card.href && (!rule || allowed(rule, me ? { permissions: me.permissions, role_key: me.staff.role_key } : null)) ? card.href : '';
    const alert = card.alertAbove !== undefined && count > card.alertAbove;
    const body = (
        <>
            <div className="flex items-center justify-between gap-2">
                <p className="text-sm font-medium text-km-text-secondary">{card.label}</p>
                <card.icon size={22} weight="duotone" className={cx('shrink-0', alert ? 'text-red-600' : 'text-km-link')} aria-hidden="true" />
            </div>
            <p className={cx('mt-2 text-2xl font-bold font-inter tabular-nums', alert ? 'text-red-600' : 'text-km-heading')}>
                {count.toLocaleString('en-IN')}
            </p>
            <p className="mt-1 text-xs text-km-text-secondary flex items-center gap-1">
                {card.hint}
                {href && <CaretRightIcon size={12} className="ml-auto text-km-text-muted group-hover:text-km-link" aria-hidden="true" />}
            </p>
        </>
    );
    const cls = 'group block bg-km-surface-card border border-km-border rounded-2xl p-5';
    return href
        ? <Link href={href} className={cx(cls, 'transition-colors hover:border-km-blue/40')}>{body}</Link>
        : <div className={cls}>{body}</div>;
}
