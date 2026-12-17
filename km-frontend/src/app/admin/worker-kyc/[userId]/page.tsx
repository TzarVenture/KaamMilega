'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { useParams, useRouter } from 'next/navigation';
import { ArrowCounterClockwiseIcon, ArrowLeftIcon, ArrowSquareOutIcon, CheckIcon, FilePdfIcon, IdentificationCardIcon, LockKeyIcon, WarningCircleIcon, XIcon } from '@phosphor-icons/react';
import { AdminModal, AdminPageHeader, AdminPanel, ConfirmDialog, EmptyState, SkeletonRows, StatusBadge, btn, cx, field } from '@/components/admin/ui';
import api from '@/lib/axios';
import { errorText, notify } from '@/lib/notify';
import { KYC_PATH, KYC_STATUS, canDecide, idTypeName, kycDay, workerName, type WorkerKyc } from '@/lib/workerKyc';

interface DocumentLink {
    name: string;
    url: string;
    expires_at: string;
}

type Detail = WorkerKyc & { documents: DocumentLink[] };
type AskAction = 'reject' | 'resubmit';

const MIN_REASON = 5;
const MAX_REASON = 500;

const isPdf = (url: string) => {
    try {
        return new URL(url, window.location.origin).pathname.toLowerCase().endsWith('.pdf');
    } catch {
        return false;
    }
};

/** The photos the worker sent that came back without a link: staff must not approve unseen ones */
function missingPhotos(k: Detail): string[] {
    const sent = ['ID front', k.id_back_file && 'ID back', 'Selfie', k.dl_front_file && 'Driving licence front', k.dl_back_file && 'Driving licence back'];
    return sent.filter((name): name is string => !!name && !k.documents.some((d) => d.name === name));
}

/** One photo. The link works for 10 minutes; after that it asks for new links instead of opening a dead one. */
function Photo({ doc, onReload }: { doc: DocumentLink; onReload: () => void }) {
    const [failed, setFailed] = useState(false);
    const pdf = isPdf(doc.url);

    const openFull = (e: React.MouseEvent) => {
        if (Date.now() < new Date(doc.expires_at).getTime()) return;
        e.preventDefault();
        notify.info('That link ran out, so the photos are loading again. Then open it once more.');
        onReload();
    };

    return (
        <figure className="min-w-0">
            <figcaption className="flex items-center justify-between gap-2 mb-1.5">
                <span className="text-sm font-medium text-km-heading">{doc.name}</span>
                <a href={doc.url} target="_blank" rel="noopener noreferrer" onClick={openFull} className="inline-flex items-center gap-1 py-1 text-xs font-semibold text-km-link hover:underline">
                    <ArrowSquareOutIcon size={14} aria-hidden="true" /> Open full size
                </a>
            </figcaption>
            <div className="h-64 rounded-xl border border-km-border bg-km-surface overflow-hidden flex items-center justify-center">
                {pdf ? (
                    <div className="text-center px-4">
                        <FilePdfIcon size={36} weight="duotone" className="mx-auto mb-2 text-km-text-muted" aria-hidden="true" />
                        <p className="text-sm text-km-text-secondary">This is a PDF. Open it to check it.</p>
                    </div>
                ) : failed ? (
                    <div className="text-center px-4">
                        <p className="text-sm text-km-text-secondary mb-3">This photo couldn&apos;t be loaded.</p>
                        <button type="button" onClick={onReload} className={cx(btn.secondary, 'h-9 px-3')}>Load photos again</button>
                    </div>
                ) : (
                    // A signed link on a private host: next/image can't serve it and must not cache it
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={doc.url} alt={doc.name} referrerPolicy="no-referrer" className="w-full h-full object-contain" onError={() => setFailed(true)} />
                )}
            </div>
        </figure>
    );
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="min-w-0">
            <dt className="text-xs text-km-text-secondary">{label}</dt>
            <dd className="mt-0.5 text-sm text-km-heading break-words">{children}</dd>
        </div>
    );
}

/** One worker's KYC: the photos, what they sent, and the decision. Opening a waiting one marks it as being checked. */
export default function WorkerKycDetailPage() {
    const { userId } = useParams<{ userId: string }>();
    const router = useRouter();
    const [detail, setDetail] = useState<Detail | null>(null);
    const [error, setError] = useState<{ status?: number; code?: string; text: string } | null>(null);
    const [asking, setAsking] = useState<AskAction | null>(null);
    const [approving, setApproving] = useState(false);
    const [confirmReject, setConfirmReject] = useState(false);
    const [reason, setReason] = useState('');
    const [busy, setBusy] = useState(false);

    const fetchDetail = useCallback(
        () => api.get<unknown, Detail>(`${KYC_PATH}/${userId}`)
            .then((d) => { setDetail(d); setError(null); })
            .catch((err) => {
                const e = err as { status?: number; code?: string };
                setDetail(null);
                setError({ status: e?.status, code: e?.code, text: errorText(err) });
            }),
        [userId],
    );

    useEffect(() => { void fetchDetail(); }, [fetchDetail]);

    const reload = () => {
        setDetail(null);
        setError(null);
        void fetchDetail();
    };

    // Back to the list the reviewer came from, or to the queue when this page was opened directly
    const back = () => (window.history.length > 1 ? router.back() : router.push('/admin/worker-kyc'));

    const closeDialogs = () => {
        setAsking(null);
        setApproving(false);
        setConfirmReject(false);
    };

    const decide = async (action: 'approve' | AskAction) => {
        if (!detail) return;
        setBusy(true);
        const name = workerName(detail);
        try {
            await api.put(`${KYC_PATH}/${userId}/decision`, { action, reason: action === 'approve' ? '' : reason.trim() });
            notify.success({ approve: `${name} approved`, reject: `${name} rejected`, resubmit: `${name} asked to send KYC again` }[action]);
            back();
        } catch (err) {
            notify.error(err, "Couldn't save the decision");
            // Someone else decided it first: show what they decided
            if ((err as { code?: string })?.code === 'KYC_WRONG_STATE') {
                closeDialogs();
                reload();
            } else {
                setConfirmReject(false);
            }
        } finally {
            setBusy(false);
        }
    };

    const name = detail ? workerName(detail) : '';
    const status = detail && KYC_STATUS[detail.effective_status];
    const open = !!detail && canDecide(detail.effective_status);
    const missing = detail ? missingPhotos(detail) : [];
    const reasonOk = reason.trim().length >= MIN_REASON;

    return (
        <div>
            <button type="button" onClick={back} className="mb-3 inline-flex items-center gap-1.5 py-1 text-sm font-medium text-km-text-secondary hover:text-km-heading cursor-pointer">
                <ArrowLeftIcon size={16} aria-hidden="true" /> Back to Worker KYC
            </button>
            <AdminPageHeader title={name || 'Worker KYC'} />

            {error ? (
                <AdminPanel>
                    {error.code === 'KYC_SELF_REVIEW' ? (
                        <EmptyState icon={LockKeyIcon} title="You can't review your own KYC" description="Another staff member has to check it." />
                    ) : error.status === 403 ? (
                        <EmptyState icon={LockKeyIcon} title="Your role can't review worker KYC" description="Ask a Super admin if you need this." />
                    ) : error.status === 404 ? (
                        <EmptyState icon={IdentificationCardIcon} title="This worker hasn't sent KYC" />
                    ) : (
                        <EmptyState icon={WarningCircleIcon} title="This KYC couldn't be loaded" description={error.text} action={<button type="button" onClick={reload} className={btn.secondary}>Try again</button>} />
                    )}
                </AdminPanel>
            ) : !detail || !status ? (
                <AdminPanel><SkeletonRows rows={4} /></AdminPanel>
            ) : (
                <div className="space-y-4">
                    <AdminPanel title="Details" actions={<StatusBadge tone={status.tone}>{status.label}</StatusBadge>} bodyClassName="p-5">
                        <dl className="grid grid-cols-2 lg:grid-cols-4 gap-x-4 gap-y-4">
                            <Fact label="Mobile">{detail.mobile ? <a href={`tel:${detail.mobile}`} className="font-inter hover:text-km-link hover:underline">{detail.mobile}</a> : 'Not added'}</Fact>
                            <Fact label="ID type">{idTypeName(detail.id_type)}</Fact>
                            <Fact label="Last 4 characters"><span className="font-inter tabular-nums">{detail.id_last4}</span></Fact>
                            <Fact label="Sent on">{kycDay(detail.submitted_at)}</Fact>
                            {detail.dl_last4 && <Fact label="Driving licence, last 4"><span className="font-inter tabular-nums">{detail.dl_last4}</span></Fact>}
                            {detail.dl_expires_on && <Fact label="Licence valid until">{kycDay(detail.dl_expires_on)}</Fact>}
                            {/* reviewed_at is also set when someone opens a waiting KYC, so it only means a decision once decided */}
                            {!open && detail.reviewed_at && <Fact label="Decided on">{kycDay(detail.reviewed_at)}</Fact>}
                            {detail.expires_at && <Fact label={detail.effective_status === 'expired' ? 'Expired on' : 'Approved until'}>{kycDay(detail.expires_at)}</Fact>}
                        </dl>
                        {!open && detail.reason && <p className="mt-4 text-sm text-km-text-primary break-words"><span className="text-km-text-secondary">Reason given: </span>{detail.reason}</p>}
                    </AdminPanel>

                    <AdminPanel title="Photos" description="Check the name and last 4 characters match, and the selfie is the same person as the ID." bodyClassName="p-5">
                        {missing.length > 0 && (
                            <p role="alert" className="mb-4 text-sm text-red-600 dark:text-red-400">
                                {missing.join(', ')} couldn&apos;t be found. Ask the worker to send it again instead of approving.
                            </p>
                        )}
                        <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-5">
                            {detail.documents.map((d) => <Photo key={d.url} doc={d} onReload={reload} />)}
                        </div>
                    </AdminPanel>

                    {open && (
                        <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
                            <button type="button" onClick={() => { setReason(''); setAsking('reject'); }} disabled={busy} className={cx(btn.secondary, 'text-red-600 dark:text-red-400')}>
                                <XIcon size={16} aria-hidden="true" /> Reject
                            </button>
                            <button type="button" onClick={() => { setReason(''); setAsking('resubmit'); }} disabled={busy} className={btn.secondary}>
                                <ArrowCounterClockwiseIcon size={16} aria-hidden="true" /> Ask to send again
                            </button>
                            <button type="button" onClick={() => setApproving(true)} disabled={busy || missing.length > 0} className={btn.primary}>
                                <CheckIcon size={16} aria-hidden="true" /> Approve
                            </button>
                        </div>
                    )}
                </div>
            )}

            <AdminModal
                isOpen={!!asking && !confirmReject}
                onClose={() => !busy && setAsking(null)}
                title={asking === 'reject' ? `Reject ${name}'s KYC` : `Ask ${name} to send KYC again`}
            >
                <form
                    onSubmit={(e) => {
                        e.preventDefault();
                        if (!reasonOk) return;
                        if (asking === 'reject') setConfirmReject(true);
                        else void decide('resubmit');
                    }}
                    className="space-y-4"
                >
                    <div>
                        <label htmlFor="kyc-reason" className={field.label}>Reason the worker will see</label>
                        <textarea
                            id="kyc-reason"
                            autoFocus
                            rows={3}
                            maxLength={MAX_REASON}
                            value={reason}
                            onChange={(e) => setReason(e.target.value)}
                            placeholder={asking === 'reject' ? 'For example: the selfie is not the person on the ID' : 'For example: the photo of the ID is blurred'}
                            className={field.textarea}
                        />
                        <p className={field.hint}>At least {MIN_REASON} characters.</p>
                    </div>
                    <div className="flex justify-end gap-2">
                        <button type="button" onClick={() => setAsking(null)} disabled={busy} className={btn.secondary}>Cancel</button>
                        <button type="submit" disabled={busy || !reasonOk} className={asking === 'reject' ? btn.danger : btn.primary}>
                            {busy ? 'Working…' : asking === 'reject' ? 'Reject KYC' : 'Ask to send again'}
                        </button>
                    </div>
                </form>
            </AdminModal>

            {confirmReject && (
                <ConfirmDialog
                    title={`Reject ${name}'s KYC?`}
                    description={<>They can&apos;t take kaam that needs KYC, and will see: &ldquo;{reason.trim()}&rdquo;. They can send their ID again.</>}
                    confirmLabel="Reject KYC"
                    busy={busy}
                    onCancel={() => setConfirmReject(false)}
                    onConfirm={() => void decide('reject')}
                />
            )}
            {approving && (
                <ConfirmDialog
                    title={`Approve ${name}'s KYC?`}
                    description="Their ID counts as checked for 2 years. You can't undo this here."
                    confirmLabel="Approve KYC"
                    tone="primary"
                    busy={busy}
                    onCancel={() => setApproving(false)}
                    onConfirm={() => void decide('approve')}
                />
            )}
        </div>
    );
}
