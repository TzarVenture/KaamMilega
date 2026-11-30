'use client';

import { useState } from 'react';
import Link from 'next/link';
import { useFormatter, useTranslations } from 'next-intl';
import {
    ArrowLeftIcon, ArrowSquareOutIcon, CalendarCheckIcon, CheckIcon, FileTextIcon, InfoIcon, MagnifyingGlassIcon,
    MapPinIcon, ProhibitIcon, SealCheckIcon, WarningCircleIcon, XIcon,
} from '@phosphor-icons/react';
import CompanyLogo from '@/components/ui/CompanyLogo';
import ChatWithHRButton from '@/components/jobs/ChatWithHRButton';
import ApplicationMatch from '@/components/jobs/ApplicationMatch';
import { STATUS_CHIP, useJobText } from '@/components/jobs/useJobText';
import { notify } from '@/lib/notify';
import { isActiveStatus, seekerApi, type AppStatus, type MatchProfile, type MyApplication } from '@/lib/api/seeker';

/** The stages an application moves through, in order */
export const PATH: AppStatus[] = ['Applied', 'Shortlisted', 'Interviewing', 'Hired'];
const ended = (s: AppStatus) => s === 'Rejected' || s === 'Withdrawn';

/** How far along the path the application got (index into PATH) */
function reachedIndex(app: MyApplication) {
    const reached = new Set(app.timeline.map((e) => e.status));
    return Math.max(0, ...PATH.map((s, i) => (reached.has(s) || s === app.status ? i : 0)));
}

/** Four short bars: how far the application has moved. Grey once it has ended. */
function ProgressBars({ app }: { app: MyApplication }) {
    const last = reachedIndex(app);
    const stopped = ended(app.status);
    return (
        <span className="flex gap-1" aria-hidden="true">
            {PATH.map((s, i) => (
                <span
                    key={s}
                    className={`h-1.5 flex-1 rounded-full ${
                        i > last ? 'bg-km-border' : stopped ? 'bg-slate-400 dark:bg-slate-600' : app.status === 'Hired' ? 'bg-emerald-500' : 'bg-km-link'
                    }`}
                />
            ))}
        </span>
    );
}

/** One application in the list: job, status, how far it has got, when it last moved */
export function ApplicationListItem({ app, active, onOpen }: { app: MyApplication; active: boolean; onOpen: () => void }) {
    const t = useTranslations('seekerJobs');
    const { date } = useJobText();
    const job = app.job;
    const moved = app.updated_at && new Date(app.updated_at).getTime() - new Date(app.created_at).getTime() > 60_000;

    return (
        <button
            type="button"
            onClick={onOpen}
            aria-current={active ? 'true' : undefined}
            className={`block w-full rounded-2xl border bg-km-surface-card p-4 text-left transition-colors hover:border-km-link/40 ${
                active ? 'border-km-link ring-1 ring-km-link' : 'border-km-border'
            }`}
        >
            <span className="flex items-start gap-3">
                <CompanyLogo src={job?.company_logo} name={job?.company || '?'} className="h-11 w-11 rounded-xl" textClass="text-base" />
                <span className="min-w-0 flex-1">
                    <span className="block truncate text-[15px] font-semibold text-km-heading">{job?.title || t('apps.jobRemoved')}</span>
                    <span className="flex min-w-0 items-center gap-1 text-sm text-km-text-secondary">
                        <span className="truncate">{job?.company || ''}</span>
                        {job?.employer_verified && <SealCheckIcon weight="fill" size={14} className="shrink-0 text-km-link" aria-label={t('verified')} />}
                    </span>
                </span>
                <span className={`shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold ${STATUS_CHIP[app.status]}`}>{t(`status.${app.status}`)}</span>
            </span>
            <span className="mt-3.5 block">
                <ProgressBars app={app} />
            </span>
            <span className="mt-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs text-km-text-secondary">
                <span>{t('apps.appliedOn', { date: date(app.created_at) })}</span>
                {job && !job.open && isActiveStatus(app.status) ? (
                    <span className="font-medium text-amber-700 dark:text-amber-400">{t('apps.jobClosed')}</span>
                ) : moved ? (
                    <span>{t('apps.updated', { date: date(app.updated_at) })}</span>
                ) : null}
            </span>
        </button>
    );
}

/** The stages with dates, left to right; an ended application stops where it ended */
function Stepper({ app }: { app: MyApplication }) {
    const t = useTranslations('seekerJobs');
    // Short dates ("20 Nov") so four steps fit side by side on a phone
    const format = useFormatter();
    const date = (iso: string) => format.dateTime(new Date(iso), { day: 'numeric', month: 'short', timeZone: 'Asia/Kolkata' });
    const at = new Map(app.timeline.map((e) => [e.status, e.at]));
    const last = reachedIndex(app);
    const stop = ended(app.status);
    const steps: { key: string; label: string; when?: string; state: 'done' | 'now' | 'todo' | 'end' }[] = (stop ? PATH.slice(0, last + 1) : PATH).map((s, i) => ({
        key: s,
        label: t(`apps.step.${s}`),
        when: at.get(s),
        state: i < last || (stop && i === last) || (s === 'Hired' && app.status === 'Hired') ? 'done' : i === last ? 'now' : 'todo',
    }));
    if (stop) steps.push({ key: app.status, label: t(`apps.step.${app.status}`), when: at.get(app.status), state: 'end' });

    return (
        <ol className="grid" style={{ gridTemplateColumns: `repeat(${steps.length}, minmax(0, 1fr))` }}>
            {steps.map((s, i) => (
                <li key={s.key} className="relative flex flex-col items-center text-center">
                    {/* line to the next step */}
                    {i < steps.length - 1 && (
                        <span className={`absolute left-1/2 top-3.5 h-0.5 w-full ${s.state === 'done' ? 'bg-km-link' : 'bg-km-border'}`} aria-hidden="true" />
                    )}
                    <span
                        className={`relative z-10 flex h-7 w-7 items-center justify-center rounded-full border-2 ${
                            s.state === 'done'
                                ? 'border-km-link bg-km-link text-white'
                                : s.state === 'now'
                                  ? 'border-[#FF6B00] bg-km-surface-card'
                                  : s.state === 'end'
                                    ? 'border-slate-400 bg-slate-400 text-white dark:border-slate-600 dark:bg-slate-600'
                                    : 'border-km-border bg-km-surface-card'
                        }`}
                    >
                        {s.state === 'done' && <CheckIcon size={14} weight="bold" aria-hidden="true" />}
                        {s.state === 'now' && <span className="h-2.5 w-2.5 rounded-full bg-[#FF6B00]" aria-hidden="true" />}
                        {s.state === 'end' && (app.status === 'Withdrawn' ? <XIcon size={14} weight="bold" aria-hidden="true" /> : <ProhibitIcon size={14} weight="bold" aria-hidden="true" />)}
                    </span>
                    <span className={`mt-2 px-0.5 text-xs font-semibold leading-tight ${s.state === 'todo' ? 'text-km-text-secondary' : 'text-km-heading'}`}>
                        {s.label}
                        {s.state === 'now' && <span className="sr-only"> ({t('apps.now')})</span>}
                    </span>
                    {s.when && <span className="mt-0.5 text-xs text-km-text-secondary">{date(s.when)}</span>}
                </li>
            ))}
        </ol>
    );
}

/** Everything about one application: progress, what comes next, the match, what was sent, and the actions */
export function ApplicationDetail({
    app, profile, onBack, onWithdrawn,
}: { app: MyApplication; profile: MatchProfile | null; onBack: () => void; onWithdrawn: (a: MyApplication) => void }) {
    const t = useTranslations('seekerJobs');
    const { salary, jobType, date } = useJobText();
    const [confirm, setConfirm] = useState(false);
    const [busy, setBusy] = useState(false);
    const job = app.job;

    const withdraw = async () => {
        setBusy(true);
        try {
            const res = await seekerApi.withdraw(app.id);
            onWithdrawn({ ...app, status: res.status || 'Withdrawn', updated_at: res.updated_at || app.updated_at, timeline: res.timeline || app.timeline, can_withdraw: false });
            setConfirm(false);
            notify.success(t('apps.withdrawDone'));
        } catch (err) {
            notify.error(err, t('apps.withdrawFailed'));
        } finally {
            setBusy(false);
        }
    };

    const showSimilar = !!job && (ended(app.status) || !job.open);

    return (
        <article className="overflow-hidden rounded-2xl border border-km-border bg-km-surface-card">
            {/* Job */}
            <header className="p-4 sm:p-6">
                <button type="button" onClick={onBack} className="-ml-1 mb-3 inline-flex min-h-10 items-center gap-1.5 text-sm font-semibold text-km-link lg:hidden">
                    <ArrowLeftIcon size={16} weight="bold" aria-hidden="true" />
                    {t('apps.backToList')}
                </button>
                <div className="flex items-start gap-3.5">
                    <CompanyLogo src={job?.company_logo} name={job?.company || '?'} className="h-12 w-12 rounded-xl" textClass="text-lg" />
                    <div className="min-w-0 flex-1">
                        <h2 className="text-lg font-semibold leading-snug text-km-heading sm:text-xl">{job?.title || t('apps.jobRemoved')}</h2>
                        {job && (
                            <p className="flex min-w-0 items-center gap-1 text-sm text-km-text-secondary">
                                <span className="truncate">{job.company}</span>
                                {job.employer_verified && <SealCheckIcon weight="fill" size={15} className="shrink-0 text-km-link" aria-label={t('verified')} />}
                            </p>
                        )}
                    </div>
                    <span className={`shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold ${STATUS_CHIP[app.status]}`}>{t(`status.${app.status}`)}</span>
                </div>
                {job && (
                    <p className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-km-text-secondary">
                        <span className="font-semibold text-km-heading">{salary(job.salary_min, job.salary_max)}</span>
                        {(job.city_name || job.location) && (
                            <span className="inline-flex items-center gap-1"><MapPinIcon size={15} aria-hidden="true" />{job.city_name || job.location}</span>
                        )}
                        {job.job_type && <span>{jobType(job.job_type)}</span>}
                    </p>
                )}
                {!job && <p className="mt-3 rounded-xl bg-km-surface p-3 text-sm text-km-text-secondary">{t('apps.removedNote')}</p>}
                {job && !job.open && isActiveStatus(app.status) && (
                    <p className="mt-3 flex items-start gap-2 rounded-xl bg-amber-50 p-3 text-sm text-amber-800 dark:bg-[#2B1D08] dark:text-amber-300">
                        <WarningCircleIcon size={18} className="mt-px shrink-0" aria-hidden="true" />
                        {t('apps.closedNote')}
                    </p>
                )}
            </header>

            {/* Progress */}
            <section className="border-t border-km-border px-4 py-5 sm:px-6" aria-label={t('apps.progress')}>
                <Stepper app={app} />
                <div className="mt-5 flex items-start gap-2.5 rounded-xl bg-km-surface p-3.5">
                    <InfoIcon size={20} className="mt-px shrink-0 text-km-link" aria-hidden="true" />
                    <div className="min-w-0">
                        <p className="text-sm font-semibold text-km-heading">{t('apps.whatNext')}</p>
                        <p className="mt-0.5 text-sm text-km-text-secondary">{t(`apps.next.${app.status}`)}</p>
                        {(app.status === 'Interviewing' || showSimilar) && (
                            <p className="mt-2 flex flex-wrap gap-x-4 gap-y-1">
                                {app.status === 'Interviewing' && (
                                    <Link href="/interviews" className="inline-flex min-h-8 items-center gap-1 text-sm font-semibold text-km-link hover:underline">
                                        <CalendarCheckIcon size={16} aria-hidden="true" />{t('apps.seeInterviews')}
                                    </Link>
                                )}
                                {showSimilar && (
                                    <Link href={`/jobs?q=${encodeURIComponent(job!.title)}`} className="inline-flex min-h-8 items-center gap-1 text-sm font-semibold text-km-link hover:underline">
                                        <MagnifyingGlassIcon size={16} aria-hidden="true" />{t('apps.similar')}
                                    </Link>
                                )}
                            </p>
                        )}
                    </div>
                </div>
            </section>

            {/* How the profile matches */}
            {job && (
                <div className="border-t border-km-border px-4 py-5 sm:px-6">
                    <ApplicationMatch app={app} profile={profile} />
                </div>
            )}

            {/* What was sent */}
            <section className="border-t border-km-border px-4 py-5 sm:px-6">
                <h3 className="text-sm font-semibold text-km-heading">{t('apps.yourApplication')}</h3>
                <ul className="mt-2 grid gap-1.5 text-sm">
                    <li className="flex items-center gap-2 text-km-text-secondary">
                        <CalendarCheckIcon size={16} className="shrink-0" aria-hidden="true" />
                        <span>{t('apps.sentOn', { date: date(app.created_at) })}</span>
                    </li>
                    <li className="flex items-center gap-2 text-km-text-secondary">
                        <FileTextIcon size={16} className="shrink-0" aria-hidden="true" />
                        <span>{app.resume_url ? t('apps.resumeSent') : t('apps.noResume')}</span>
                    </li>
                </ul>
                {app.cover_letter && (
                    <p className="mt-3 whitespace-pre-wrap break-words rounded-xl border border-km-border p-3 text-sm text-km-text-primary">{app.cover_letter}</p>
                )}
            </section>

            {/* Actions */}
            <footer className="flex flex-col gap-2 border-t border-km-border bg-km-surface p-4 sm:flex-row sm:items-center sm:px-6">
                {app.status !== 'Withdrawn' && (
                    <ChatWithHRButton recruiterId={app.recruiter_id} jobTitle={job?.title} className="btn-primary flex h-11 cursor-pointer items-center justify-center gap-1.5 px-5 text-sm font-semibold" />
                )}
                {job && (
                    <Link href={`/jobs/${job.id}`} className="btn-outline flex h-11 items-center justify-center gap-1.5 bg-km-surface-card px-4 text-sm font-semibold">
                        <ArrowSquareOutIcon size={16} aria-hidden="true" />{t('apps.viewJob')}
                    </Link>
                )}
                {app.can_withdraw && !confirm && (
                    <button type="button" onClick={() => setConfirm(true)} className="flex h-11 cursor-pointer items-center justify-center px-4 text-sm font-semibold text-red-600 hover:underline sm:ml-auto dark:text-red-400">
                        {t('apps.withdraw')}
                    </button>
                )}
            </footer>
            {confirm && (
                <div className="border-t border-red-200 bg-red-50 p-4 dark:border-red-900/60 dark:bg-[#2A1215] sm:px-6" role="alertdialog" aria-labelledby={`wd-${app.id}`}>
                    <p id={`wd-${app.id}`} className="text-sm text-km-heading">{t('apps.withdrawConfirm')}</p>
                    <div className="mt-3 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
                        <button type="button" onClick={() => setConfirm(false)} disabled={busy} className="btn-outline h-11 bg-km-surface-card px-4 text-sm">{t('apps.keep')}</button>
                        <button type="button" onClick={withdraw} disabled={busy} className="h-11 cursor-pointer rounded-xl bg-red-600 px-4 text-sm font-semibold text-white hover:bg-red-700 disabled:opacity-60">
                            {busy ? t('apps.withdrawing') : t('apps.withdrawYes')}
                        </button>
                    </div>
                </div>
            )}
        </article>
    );
}
