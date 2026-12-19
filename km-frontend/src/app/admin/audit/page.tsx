'use client';

import React, { useCallback, useEffect, useState } from 'react';
import {
    ArrowClockwiseIcon,
    CaretLeftIcon,
    CaretRightIcon,
    DownloadSimpleIcon,
    FunnelSimpleIcon,
    ScrollIcon,
    WarningCircleIcon,
    XIcon,
} from '@phosphor-icons/react';
import {
    AdminPageHeader,
    AdminPanel,
    EmptyState,
    SkeletonRows,
    StatusBadge,
    btn,
    cx,
    field,
    table,
} from '@/components/admin/ui';
import api from '@/lib/axios';
import { errorText, notify } from '@/lib/notify';

// The audit log (admin platform phase A03): read-only, Super admins only. Every admin change,
// refused attempt and sensitive view, newest first. The server masks secrets and long numbers.

interface Entry {
    id: number;
    at: string;
    staff_id?: string;
    staff_name?: string;
    user_id?: string;
    role_key?: string;
    action: string;
    permission?: string;
    method?: string;
    path?: string;
    target_type?: string;
    target_id?: string;
    before?: unknown;
    after?: unknown;
    reason?: string;
    ip?: string;
    user_agent?: string;
}
interface ListResponse {
    entries: Entry[];
    next_before_id: number;
    has_more: boolean;
    staff?: { id: string; name: string; role_name: string }[];
    actions?: string[];
}
type Filters = { staff_id: string; action: string; target_type: string; target_id: string; from: string; to: string };
const EMPTY: Filters = { staff_id: '', action: '', target_type: '', target_id: '', from: '', to: '' };
const PAGE = 50;

const when = (iso: string) => new Date(iso).toLocaleString('en-IN', {
    day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit',
});

function actionTone(action: string) {
    if (action === 'access.denied') return 'red' as const;
    if (action.startsWith('staff.') || action.startsWith('role.')) return 'blue' as const;
    if (action.includes('view') || action.includes('export') || action.includes('reveal')) return 'amber' as const;
    return 'neutral' as const;
}

function query(f: Filters, beforeId?: number) {
    const p = new URLSearchParams();
    (Object.keys(f) as (keyof Filters)[]).forEach((k) => { if (f[k].trim()) p.set(k, f[k].trim()); });
    if (beforeId) p.set('before_id', String(beforeId));
    return p;
}

export default function AuditPage() {
    const [draft, setDraft] = useState<Filters>(EMPTY);
    const [filters, setFilters] = useState<Filters>(EMPTY);
    // Paging: the before_id of each page seen so far (page 1 has none)
    const [cursors, setCursors] = useState<number[]>([0]);
    const [data, setData] = useState<ListResponse | null>(null);
    const [choices, setChoices] = useState<Pick<ListResponse, 'staff' | 'actions'>>({});
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [open, setOpen] = useState<Entry | null>(null);
    const [exporting, setExporting] = useState(false);
    const [showFilters, setShowFilters] = useState(false);

    const cursor = cursors[cursors.length - 1];

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const p = query(filters, cursor || undefined);
            p.set('limit', String(PAGE));
            const res = await api.get<unknown, ListResponse>(`/admin/audit-log?${p}`);
            setData(res);
            if (res.staff || res.actions) setChoices({ staff: res.staff, actions: res.actions });
        } catch (err) {
            setError(errorText(err, "Couldn't load the audit log."));
        } finally {
            setLoading(false);
        }
    }, [filters, cursor]);

    useEffect(() => { load(); }, [load]);

    const apply = (e?: React.FormEvent) => {
        e?.preventDefault();
        setFilters(draft);
        setCursors([0]);
    };
    const clear = () => { setDraft(EMPTY); setFilters(EMPTY); setCursors([0]); };
    const activeCount = (Object.keys(filters) as (keyof Filters)[]).filter((k) => filters[k].trim()).length;

    const download = async () => {
        setExporting(true);
        try {
            const blob = await api.get<unknown, Blob>(`/admin/audit-log/export?${query(filters)}`, { responseType: 'blob', timeout: 60000 });
            const url = URL.createObjectURL(blob);
            const a = document.createElement('a');
            a.href = url;
            a.download = `audit-log-${new Date().toISOString().slice(0, 10)}.csv`;
            a.click();
            URL.revokeObjectURL(url);
            notify.success('Download started (up to 5,000 rows, newest first)');
        } catch (err) {
            notify.error(err, "Couldn't download the audit log.");
        } finally {
            setExporting(false);
        }
    };

    const entries = data?.entries ?? [];

    return (
        <div>
            <AdminPageHeader
                title="Audit log"
                description="Every admin change, refused attempt and sensitive view. Read-only, kept for one year."
                actions={
                    <>
                        <button type="button" onClick={() => load()} className={btn.secondary} disabled={loading}>
                            <ArrowClockwiseIcon size={16} aria-hidden="true" />
                            Refresh
                        </button>
                        <button type="button" onClick={download} className={btn.secondary} disabled={exporting}>
                            <DownloadSimpleIcon size={16} aria-hidden="true" />
                            {exporting ? 'Preparing' : 'Download CSV'}
                        </button>
                    </>
                }
            />

            <AdminPanel className="mb-4" bodyClassName="p-4">
                <button type="button" onClick={() => setShowFilters((v) => !v)} aria-expanded={showFilters}
                    className="md:hidden flex w-full items-center justify-between text-sm font-semibold text-km-heading cursor-pointer">
                    <span className="flex items-center gap-2"><FunnelSimpleIcon size={18} aria-hidden="true" />Filters{activeCount > 0 ? ` (${activeCount})` : ''}</span>
                    <CaretRightIcon size={16} className={cx('transition-transform', showFilters && 'rotate-90')} aria-hidden="true" />
                </button>
                <form onSubmit={apply} className={cx('gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6 md:mt-0', showFilters ? 'grid mt-4' : 'hidden md:grid')}>
                    <div>
                        <label htmlFor="f-staff" className={field.label}>Staff member</label>
                        <select id="f-staff" className={field.input} value={draft.staff_id} onChange={(e) => setDraft({ ...draft, staff_id: e.target.value })}>
                            <option value="">Anyone</option>
                            {choices.staff?.map((s) => <option key={s.id} value={s.id}>{s.name || 'No name'} ({s.role_name})</option>)}
                        </select>
                    </div>
                    <div>
                        <label htmlFor="f-action" className={field.label}>Action</label>
                        <select id="f-action" className={field.input} value={draft.action} onChange={(e) => setDraft({ ...draft, action: e.target.value })}>
                            <option value="">Any action</option>
                            {choices.actions?.map((a) => <option key={a} value={a}>{a}</option>)}
                        </select>
                    </div>
                    <div>
                        <label htmlFor="f-type" className={field.label}>Target type</label>
                        <input id="f-type" className={field.input} value={draft.target_type} placeholder="For example users"
                            onChange={(e) => setDraft({ ...draft, target_type: e.target.value })} />
                    </div>
                    <div>
                        <label htmlFor="f-target" className={field.label}>Target ID</label>
                        <input id="f-target" className={field.input} value={draft.target_id}
                            onChange={(e) => setDraft({ ...draft, target_id: e.target.value })} />
                    </div>
                    <div>
                        <label htmlFor="f-from" className={field.label}>From</label>
                        <input id="f-from" type="date" className={field.input} value={draft.from} max={draft.to || undefined}
                            onChange={(e) => setDraft({ ...draft, from: e.target.value })} />
                    </div>
                    <div>
                        <label htmlFor="f-to" className={field.label}>To</label>
                        <input id="f-to" type="date" className={field.input} value={draft.to} min={draft.from || undefined}
                            onChange={(e) => setDraft({ ...draft, to: e.target.value })} />
                    </div>
                    <div className="sm:col-span-2 lg:col-span-3 xl:col-span-6 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
                        {activeCount > 0 && <button type="button" onClick={clear} className={btn.ghost}>Clear filters</button>}
                        <button type="submit" className={btn.primary}>Apply filters</button>
                    </div>
                </form>
            </AdminPanel>

            {error && (
                <div role="alert" className="mb-4 flex items-center gap-2 px-4 py-3 rounded-xl bg-red-50 border border-red-200 text-sm text-red-700">
                    <WarningCircleIcon size={18} className="shrink-0" aria-hidden="true" />
                    {error}
                </div>
            )}

            <AdminPanel>
                {loading && !data ? <SkeletonRows rows={8} /> : entries.length === 0 ? (
                    <EmptyState icon={ScrollIcon} title={activeCount ? 'Nothing matches these filters' : 'Nothing logged yet'}
                        description={activeCount ? 'Try a wider date range or fewer filters.' : undefined}
                        action={activeCount ? <button type="button" onClick={clear} className={btn.secondary}>Clear filters</button> : undefined} />
                ) : (
                    <>
                        {/* Phones: cards */}
                        <ul className="md:hidden divide-y divide-km-border-subtle" aria-busy={loading}>
                            {entries.map((e) => (
                                <li key={e.id}>
                                    <button type="button" onClick={() => setOpen(e)} className="w-full text-left px-4 py-3.5 hover:bg-km-surface cursor-pointer">
                                        <span className="flex items-center justify-between gap-3">
                                            <StatusBadge tone={actionTone(e.action)}>{e.action}</StatusBadge>
                                            <span className="text-xs text-km-text-muted whitespace-nowrap">{when(e.at)}</span>
                                        </span>
                                        <span className="block mt-1.5 text-sm text-km-text-primary truncate">{e.staff_name || 'Unknown staff'}</span>
                                        {(e.target_type || e.target_id) && (
                                            <span className="block text-xs text-km-text-secondary truncate font-inter">{e.target_type}{e.target_id ? ` / ${e.target_id}` : ''}</span>
                                        )}
                                    </button>
                                </li>
                            ))}
                        </ul>
                        {/* Wider screens: table */}
                        <div className={cx(table.wrap, 'hidden md:block')} aria-busy={loading}>
                            <table className={table.table}>
                                <thead>
                                    <tr>
                                        <th scope="col" className={table.th}>When</th>
                                        <th scope="col" className={table.th}>Staff</th>
                                        <th scope="col" className={table.th}>Action</th>
                                        <th scope="col" className={table.th}>Target</th>
                                        <th scope="col" className={table.th}>IP address</th>
                                        <th scope="col" className={table.th}><span className="sr-only">Details</span></th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {entries.map((e) => (
                                        <tr key={e.id} className={cx(table.row, 'cursor-pointer')} onClick={() => setOpen(e)}>
                                            <td className={cx(table.td, 'whitespace-nowrap text-km-text-secondary')}>{when(e.at)}</td>
                                            <td className={table.td}>
                                                <span className="block truncate max-w-[14rem]">{e.staff_name || 'Unknown staff'}</span>
                                                {e.role_key && <span className="block text-xs text-km-text-muted">{e.role_key}</span>}
                                            </td>
                                            <td className={table.td}><StatusBadge tone={actionTone(e.action)}>{e.action}</StatusBadge></td>
                                            <td className={cx(table.td, 'font-inter text-xs')}>
                                                <span className="block truncate max-w-[16rem]">{e.target_type}{e.target_id ? ` / ${e.target_id}` : ''}</span>
                                            </td>
                                            <td className={cx(table.td, 'font-inter text-xs text-km-text-secondary')}>{e.ip}</td>
                                            <td className={cx(table.td, 'text-right')}>
                                                <button type="button" onClick={(ev) => { ev.stopPropagation(); setOpen(e); }} className="text-sm font-semibold text-km-link hover:underline cursor-pointer">
                                                    Details
                                                </button>
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                        <div className="flex items-center justify-between gap-3 px-4 py-3 border-t border-km-border-subtle">
                            <button type="button" className={btn.secondary} disabled={cursors.length <= 1 || loading}
                                onClick={() => setCursors((c) => c.slice(0, -1))}>
                                <CaretLeftIcon size={16} aria-hidden="true" />
                                Newer
                            </button>
                            <span className="text-xs text-km-text-secondary">Page {cursors.length}</span>
                            <button type="button" className={btn.secondary} disabled={!data?.has_more || loading}
                                onClick={() => data && setCursors((c) => [...c, data.next_before_id])}>
                                Older
                                <CaretRightIcon size={16} aria-hidden="true" />
                            </button>
                        </div>
                    </>
                )}
            </AdminPanel>

            {open && <Details entry={open} onClose={() => setOpen(null)} />}
        </div>
    );
}

/** One entry: who, what, where from, and before/after side by side. A full-screen sheet on phones. */
function Details({ entry, onClose }: { entry: Entry; onClose: () => void }) {
    useEffect(() => {
        const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
        document.addEventListener('keydown', onKey);
        return () => document.removeEventListener('keydown', onKey);
    }, [onClose]);
    const rows: [string, React.ReactNode][] = [
        ['When', when(entry.at)],
        ['Staff', entry.staff_name || 'Unknown staff'],
        ['Role', entry.role_key],
        ['Action', entry.action],
        ['Permission used', entry.permission],
        ['Request', entry.method && entry.path ? `${entry.method} ${entry.path}` : undefined],
        ['Target', entry.target_type ? `${entry.target_type}${entry.target_id ? ` / ${entry.target_id}` : ''}` : undefined],
        ['Reason', entry.reason],
        ['IP address', entry.ip],
        ['Browser', entry.user_agent],
    ];
    return (
        <div className="fixed inset-0 z-50 flex justify-end bg-black/50" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
            <aside role="dialog" aria-modal="true" aria-labelledby="audit-detail-title"
                className="w-full md:max-w-xl h-full flex flex-col bg-km-surface-raised border-l border-km-border shadow-lg">
                <div className="flex items-center justify-between gap-3 px-5 h-16 border-b border-km-border-subtle shrink-0">
                    <h2 id="audit-detail-title" className="text-base font-semibold text-km-heading truncate">Entry {entry.id}</h2>
                    <button type="button" onClick={onClose} className={btn.icon} aria-label="Close">
                        <XIcon size={18} aria-hidden="true" />
                    </button>
                </div>
                <div className="flex-1 overflow-y-auto p-5 space-y-5">
                    <dl className="grid grid-cols-[8rem_minmax(0,1fr)] gap-x-3 gap-y-2 text-sm">
                        {rows.filter(([, v]) => v).map(([k, v]) => (
                            <React.Fragment key={k}>
                                <dt className="text-km-text-secondary">{k}</dt>
                                <dd className="text-km-text-primary break-words">{v}</dd>
                            </React.Fragment>
                        ))}
                    </dl>
                    <div className="grid gap-3 lg:grid-cols-2">
                        <JsonBlock title="Before" value={entry.before} />
                        <JsonBlock title="After" value={entry.after} />
                    </div>
                    <p className="text-xs text-km-text-muted">Secrets, bank, ID and phone numbers are shown with only their last 4 characters.</p>
                </div>
            </aside>
        </div>
    );
}

function JsonBlock({ title, value }: { title: string; value: unknown }) {
    return (
        <div className="min-w-0">
            <p className="text-xs font-semibold text-km-text-secondary mb-1.5">{title}</p>
            {value === undefined || value === null ? (
                <p className="text-sm text-km-text-muted">Nothing recorded</p>
            ) : (
                <pre className="text-xs font-mono bg-km-surface border border-km-border-subtle rounded-xl p-3 overflow-auto max-h-80 whitespace-pre-wrap break-all">
                    {JSON.stringify(value, null, 2)}
                </pre>
            )}
        </div>
    );
}
