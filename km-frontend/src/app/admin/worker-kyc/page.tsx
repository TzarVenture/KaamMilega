'use client';

import React, { Suspense, useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { IdentificationCardIcon, LockKeyIcon, WarningCircleIcon } from '@phosphor-icons/react';
import { AdminPageHeader, AdminPanel, EmptyState, SkeletonRows, StatusBadge, btn, cx } from '@/components/admin/ui';
import api from '@/lib/axios';
import { errorText } from '@/lib/notify';
import { KYC_PATH, KYC_STATUS, canDecide, idTypeName, kycDay, workerName, type KycStatus, type WorkerKyc } from '@/lib/workerKyc';

type Tab = KycStatus | 'all';

interface QueuePage {
    items: WorkerKyc[];
    total: number;
}

const LIMIT = 20;

const TABS: { value: Tab; label: string }[] = [
    ...(Object.keys(KYC_STATUS) as KycStatus[]).map((value) => ({ value, label: KYC_STATUS[value].label })),
    { value: 'all', label: 'All' },
];

function WorkerKycQueue() {
    const router = useRouter();
    const params = useSearchParams();
    // The filter and page live in the address, so Back from a worker returns to the same list
    const tab = TABS.find((t) => t.value === params.get('status'))?.value ?? 'pending';
    const page = Math.max(1, Math.floor(Number(params.get('page'))) || 1);
    const key = `${tab}:${page}`;

    const [result, setResult] = useState<{ key: string; data?: QueuePage; error?: { status?: number; text: string } } | null>(null);

    const load = useCallback(async () => {
        try {
            const data = await api.get<unknown, QueuePage>(KYC_PATH, { params: { status: tab === 'all' ? undefined : tab, page, limit: LIMIT } });
            return { key, data };
        } catch (err) {
            return { key, error: { status: (err as { status?: number })?.status, text: errorText(err) } };
        }
    }, [tab, page, key]);

    useEffect(() => {
        let alive = true;
        void load().then((r) => { if (alive) setResult(r); });
        return () => { alive = false; };
    }, [load]);

    const retry = () => {
        setResult(null);
        void load().then(setResult);
    };

    const go = (nextTab: Tab, nextPage: number) => router.replace(`/admin/worker-kyc?status=${nextTab}&page=${nextPage}`, { scroll: false });

    // A result for another filter or page is stale: show the placeholder rows until the new one lands
    const current = result?.key === key ? result : null;
    const data = current?.data;
    const pages = data ? Math.max(1, Math.ceil(data.total / LIMIT)) : 1;

    if (current?.error?.status === 403) {
        return <AdminPanel><EmptyState icon={LockKeyIcon} title="Your role can't review worker KYC" description="Ask a Super admin if you need this." /></AdminPanel>;
    }

    return (
        <AdminPanel>
            <div className="px-4 sm:px-5 py-4 border-b border-km-border-subtle">
                {/* Seven filters don't fit one line on most screens, so they are separate chips that wrap cleanly */}
                <div role="group" aria-label="Filter by status" className="flex flex-wrap gap-2">
                    {TABS.map((t) => (
                        <button
                            key={t.value}
                            type="button"
                            aria-pressed={t.value === tab}
                            onClick={() => go(t.value, 1)}
                            className={cx(
                                'h-9 px-3.5 rounded-full border text-sm font-medium whitespace-nowrap transition-colors cursor-pointer',
                                t.value === tab
                                    ? 'bg-km-primary border-km-primary text-white'
                                    : 'border-km-border bg-km-surface-card text-km-text-secondary hover:text-km-heading hover:bg-km-surface',
                            )}
                        >
                            {t.label}
                        </button>
                    ))}
                </div>
            </div>

            {!current ? (
                <SkeletonRows rows={5} />
            ) : current.error ? (
                <EmptyState
                    icon={WarningCircleIcon}
                    title="The KYC list couldn't be loaded"
                    description={current.error.text}
                    action={<button type="button" onClick={retry} className={btn.secondary}>Try again</button>}
                />
            ) : !data?.items.length ? (
                page > 1 ? (
                    <EmptyState icon={IdentificationCardIcon} title="Nothing on this page" action={<button type="button" onClick={() => go(tab, 1)} className={btn.secondary}>Go to the first page</button>} />
                ) : (
                    <EmptyState
                        icon={IdentificationCardIcon}
                        title={tab === 'pending' ? 'No KYC waiting' : 'No KYC here'}
                        description={tab === 'pending' ? 'KYC someone has already opened is under Being checked.' : undefined}
                    />
                )
            ) : (
                <ul className="divide-y divide-km-border-subtle">
                    {data.items.map((k) => {
                        const status = KYC_STATUS[k.effective_status];
                        const open = canDecide(k.effective_status);
                        return (
                            <li key={k.user_id} className="flex flex-col sm:flex-row sm:items-center gap-3 sm:gap-4 px-5 py-4">
                                <div className="flex-1 min-w-0">
                                    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                                        <p className="text-sm font-medium text-km-heading break-words min-w-0">{workerName(k)}</p>
                                        <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
                                    </div>
                                    <p className="mt-1 text-sm text-km-text-primary">
                                        {idTypeName(k.id_type)} ending <span className="font-inter tabular-nums">{k.id_last4}</span>
                                        {k.dl_last4 && ', with driving licence'}
                                    </p>
                                    <p className="mt-0.5 text-xs text-km-text-secondary font-inter">
                                        {k.mobile && `${k.mobile}, `}sent {kycDay(k.submitted_at)}
                                    </p>
                                </div>
                                {/* Opening a waiting KYC marks it as being checked, so it must never be prefetched */}
                                <Link
                                    href={`/admin/worker-kyc/${k.user_id}`}
                                    prefetch={false}
                                    aria-label={`${open ? 'Review' : 'View'} ${workerName(k)}'s KYC`}
                                    className={cx(open ? btn.primary : btn.secondary, 'shrink-0')}
                                >
                                    {open ? 'Review' : 'View'}
                                </Link>
                            </li>
                        );
                    })}
                </ul>
            )}

            {data && data.items.length > 0 && pages > 1 && (
                <div className="flex items-center justify-between gap-3 px-5 py-3 border-t border-km-border-subtle text-sm">
                    <span className="text-km-text-secondary font-inter">Page {page} of {pages}</span>
                    <div className="flex gap-2">
                        <button type="button" onClick={() => go(tab, page - 1)} disabled={page <= 1} className={cx(btn.secondary, 'h-9 px-3')}>Previous</button>
                        <button type="button" onClick={() => go(tab, page + 1)} disabled={page >= pages} className={cx(btn.secondary, 'h-9 px-3')}>Next</button>
                    </div>
                </div>
            )}
        </AdminPanel>
    );
}

/** Instant Milega workers' ID checks. Until one is approved, the worker can't go online for kaam. */
export default function WorkerKycPage() {
    return (
        <div>
            <AdminPageHeader title="Worker KYC" description="Instant Milega workers can't take kaam until their ID is approved. Oldest first." />
            <Suspense fallback={<AdminPanel><SkeletonRows rows={5} /></AdminPanel>}>
                <WorkerKycQueue />
            </Suspense>
        </div>
    );
}
