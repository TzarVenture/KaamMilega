'use client';

import React, { useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { useParams, useRouter } from 'next/navigation';
import { useTranslations } from 'next-intl';
import {
    ArrowLeftIcon, BookmarkSimpleIcon, BriefcaseIcon, CheckCircleIcon, ClockIcon, CurrencyInrIcon, FileTextIcon,
    GenderIntersexIcon, GraduationCapIcon, MapPinIcon, ProhibitIcon, SealCheckIcon, ShareNetworkIcon, ShieldCheckIcon,
    UploadSimpleIcon, UsersIcon, WarningCircleIcon, XIcon,
} from '@phosphor-icons/react';
import CompanyLogo from '@/components/ui/CompanyLogo';
import { HERO_SHELL } from '@/components/km/PageHero';
import AdSlot from '@/components/ads/AdSlot';
import { isProfileIncomplete, useApplyGate } from '@/components/jobs/ApplyProfileGate';
import ChatWithHRButton from '@/components/jobs/ChatWithHRButton';
import { STATUS_CHIP, useJobText } from '@/components/jobs/useJobText';
import { useSeekerJobs } from '@/components/jobs/useSeekerJobs';
import api from '@/lib/axios';
import { isAuthenticated } from '@/lib/auth';
import { errorText, notify } from '@/lib/notify';
import { uploadFile } from '@/lib/upload';
import { seekerApi, type ApplyState, type SeekerJob } from '@/lib/api/seeker';
import { jobPlace } from '@/lib/api/locations';

const NOTE_MAX = 500;
const FILE_MAX = 5 * 1024 * 1024;

function Skeleton() {
    return (
        <div className="min-h-screen bg-km-surface pb-24" aria-busy="true">
            <div className={`${HERO_SHELL} px-4 pb-8 pt-6`}>
                <div className="mx-auto max-w-5xl space-y-3">
                    <div className="h-4 w-24 animate-shimmer rounded bg-[#14357F]" />
                    <div className="h-7 w-2/3 animate-shimmer rounded bg-[#14357F]" />
                    <div className="h-4 w-1/3 animate-shimmer rounded bg-[#14357F]" />
                </div>
            </div>
            <div className="mx-auto max-w-5xl space-y-4 px-4 py-6">
                <div className="h-40 animate-shimmer rounded-2xl border border-km-border bg-km-surface-card" />
                <div className="h-56 animate-shimmer rounded-2xl border border-km-border bg-km-surface-card" />
            </div>
        </div>
    );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
    return (
        <section className="rounded-2xl border border-km-border bg-km-surface-card p-4 sm:p-6">
            <h2 className="mb-3 text-base font-bold text-km-heading">{title}</h2>
            {children}
        </section>
    );
}

export default function JobDetailPage() {
    const t = useTranslations('seekerJobs');
    const { salary, experience, posted, applicants, jobType, education, gender, date } = useJobText();
    const params = useParams();
    const router = useRouter();
    const jobId = params.Id as string;
    const { ensureCanApply, sheet: applyGateSheet } = useApplyGate();
    const { saved, toggleSave } = useSeekerJobs();

    const [job, setJob] = useState<SeekerJob | null>(null);
    const [state, setState] = useState<'loading' | 'ready' | 'missing' | 'failed'>('loading');
    const [reload, setReload] = useState(0);
    const [apply, setApply] = useState<ApplyState>({ applied: false });
    const [me, setMe] = useState<{ id?: string; name?: string; first_name?: string; last_name?: string; mobile?: string; city?: string } | null>(null);

    const [sheetOpen, setSheetOpen] = useState(false);
    const [sending, setSending] = useState(false);
    const [note, setNote] = useState('');
    const [file, setFile] = useState<File | null>(null);
    const [savedResume, setSavedResume] = useState<{ url: string; name: string } | null>(null);
    const [useSaved, setUseSaved] = useState(true);
    const fileRef = useRef<HTMLInputElement>(null);

    useEffect(() => {
        if (!jobId) return;
        let alive = true;
        setState('loading');
        seekerApi.job(jobId)
            .then((j) => { if (alive) { setJob(j); setState('ready'); } })
            .catch((err: { status?: number }) => { if (alive) setState(err?.status === 404 || err?.status === 400 ? 'missing' : 'failed'); });
        if (isAuthenticated()) {
            seekerApi.applyState(jobId).then((s) => alive && s && setApply(s)).catch(() => {});
            api.get('/user/profile').then((u) => alive && setMe(u as typeof me)).catch(() => {});
        }
        return () => { alive = false; };
    }, [jobId, reload]);

    // Counts toward the employer's job views (once a day per person)
    useEffect(() => {
        if (jobId) api.post(`/jobs/${jobId}/view`).catch(() => {});
    }, [jobId]);

    // Close the apply sheet with Escape, and stop the page scrolling under it
    useEffect(() => {
        if (!sheetOpen) return;
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && !sending && setSheetOpen(false);
        window.addEventListener('keydown', onKey);
        document.body.style.overflow = 'hidden';
        return () => { window.removeEventListener('keydown', onKey); document.body.style.overflow = ''; };
    }, [sheetOpen, sending]);

    if (state === 'loading') return <Skeleton />;

    if (state === 'missing' || state === 'failed' || !job) {
        const missing = state === 'missing';
        return (
            <div className="mx-auto max-w-lg px-4 py-16 text-center" role="alert">
                <WarningCircleIcon size={36} weight="duotone" className="mx-auto mb-3 text-[#F59E0B]" aria-hidden="true" />
                <h1 className="text-lg font-bold text-km-heading">{missing ? t('detail.missingTitle') : t('loadFailed')}</h1>
                {missing && <p className="mt-1 text-sm text-km-text-secondary">{t('detail.missingText')}</p>}
                <div className="mt-5 flex justify-center gap-2">
                    {!missing && <button type="button" onClick={() => setReload((n) => n + 1)} className="btn-outline min-h-11 px-5 text-sm">{t('retry')}</button>}
                    <Link href="/jobs" className="btn-primary flex min-h-11 items-center px-5 text-sm">{t('detail.browse')}</Link>
                </div>
            </div>
        );
    }

    const open = job.open !== false;
    const isSaved = saved.has(job.id);
    const status = apply.applied ? apply.status || 'Applied' : null;
    const place = [job.location, jobPlace(job)].filter(Boolean).join(', ');
    const myName = me?.name || [me?.first_name, me?.last_name].filter(Boolean).join(' ');

    const startApply = async () => {
        if (!isAuthenticated()) {
            notify.info(t('detail.signInToApply'));
            router.push(`/login?redirect=${encodeURIComponent(`/jobs/${job.id}`)}`);
            return;
        }
        // Below the apply tier: ask for the missing profile details first, then the apply form
        if (!(await ensureCanApply())) return;
        api.get<unknown, { resume: { url: string; name: string } | null }>('/user/resume')
            .then((res) => setSavedResume(res?.resume ?? null))
            .catch(() => setSavedResume(null));
        setSheetOpen(true);
    };

    const pickFile = (e: React.ChangeEvent<HTMLInputElement>) => {
        const f = e.target.files?.[0];
        if (!f) return;
        if (f.size > FILE_MAX) { notify.error(t('detail.fileTooBig')); e.target.value = ''; return; }
        setFile(f);
    };
    const dropFile = () => { setFile(null); if (fileRef.current) fileRef.current.value = ''; };

    const submit = async () => {
        setSending(true);
        try {
            // The resume is private: only the candidate and this job's employer can open it
            const resumeUrl = file ? (await uploadFile(file, 'resume')).url : useSaved && savedResume ? savedResume.url : '';
            await api.post('/applications', { job_id: job.id, cover_letter: note.trim(), resume_url: resumeUrl });
            setApply({ applied: true, status: 'Applied', applied_at: new Date().toISOString(), can_withdraw: true });
            setSheetOpen(false);
            notify.success(t('detail.appliedDone'));
            seekerApi.applyState(job.id).then((s) => s && setApply(s)).catch(() => {});
        } catch (err) {
            const e = err as { status?: number; code?: string };
            if (isProfileIncomplete(err)) {
                notify.info(errorText(err));
            } else if (e?.status === 409) {
                setSheetOpen(false);
                seekerApi.applyState(job.id).then((s) => s && setApply(s)).catch(() => {});
                notify.info(t('detail.alreadyApplied'));
            } else if (e?.code === 'JOB_CLOSED') {
                setSheetOpen(false);
                setJob({ ...job, open: false });
                notify.info(t('detail.closedNow'));
            } else {
                notify.error(err, t('detail.applyFailed'));
            }
        } finally {
            setSending(false);
        }
    };

    const share = async () => {
        const url = window.location.href;
        const data = { title: job.title, text: t('detail.shareText', { title: job.title, company: job.company }), url };
        try {
            if (navigator.share) { await navigator.share(data); return; }
            await navigator.clipboard.writeText(url);
            notify.success(t('detail.linkCopied'));
        } catch {
            // The person closed the share menu
        }
    };

    const facts: { Icon: typeof MapPinIcon; label: string; value: string }[] = [
        { Icon: BriefcaseIcon, label: t('detail.jobType'), value: jobType(job.job_type) },
        { Icon: ClockIcon, label: t('detail.experience'), value: experience(job.experience_min, job.experience_max) },
    ];
    if (job.education) facts.push({ Icon: GraduationCapIcon, label: t('detail.education'), value: education(job.education) });
    if (gender(job.gender)) facts.push({ Icon: GenderIntersexIcon, label: t('detail.gender'), value: t('detail.genderOnly', { gender: gender(job.gender) }) });
    if (open) facts.push({ Icon: UsersIcon, label: t('detail.applicants'), value: applicants(job.applicant_count ?? 0) });

    // What the main button shows: apply, applied (with status), or closed
    const statusBox = status ? (
        <div className="rounded-xl border border-km-border bg-km-surface p-3">
            <p className="flex flex-wrap items-center gap-2 text-sm font-semibold text-km-heading">
                <CheckCircleIcon weight="fill" size={18} className="text-emerald-600" aria-hidden="true" />
                {status === 'Withdrawn' ? t('detail.youWithdrew') : t('detail.youApplied')}
                <span className={`rounded-full px-2.5 py-0.5 text-xs ${STATUS_CHIP[status]}`}>{t(`status.${status}`)}</span>
            </p>
            {apply.applied_at && <p className="mt-1 text-xs text-km-text-secondary">{t('detail.appliedOn', { date: date(apply.applied_at) })}</p>}
            <Link href={apply.application_id ? `/applications?id=${apply.application_id}` : '/applications'} className="mt-2 inline-block text-sm font-semibold text-km-link hover:underline">
                {t('detail.trackApplication')}
            </Link>
        </div>
    ) : null;

    // The employer looking at their own job manages it instead
    const own = !!me?.id && me.id === job.recruiter_id;
    const applyButton = own ? (
        <Link href={`/recruiter/jobs/${job.id}`} className="btn-primary flex h-12 w-full items-center justify-center text-base font-semibold">
            {t('detail.manage')}
        </Link>
    ) : !status && open ? (
        <button type="button" onClick={startApply} className="btn-accent flex h-12 w-full items-center justify-center text-base font-semibold">
            {t('detail.apply')}
        </button>
    ) : null;

    const closedBox = !open && !status ? (
        <div className="flex items-start gap-2 rounded-xl border border-red-200 bg-red-50 p-3 text-sm text-red-800 dark:border-red-900/60 dark:bg-[#2A1215] dark:text-red-300">
            <ProhibitIcon size={18} className="mt-0.5 shrink-0" aria-hidden="true" />
            <span>{t('detail.closed')}</span>
        </div>
    ) : null;

    const iconBtn = 'flex h-11 w-11 shrink-0 items-center justify-center rounded-xl border border-km-border bg-km-surface-card text-km-text-secondary hover:text-km-heading';

    return (
        <div className="min-h-screen bg-km-surface pb-40 font-sans text-km-text-primary md:pb-16">
            <header className={`${HERO_SHELL} pb-8 pt-5 sm:pt-8`}>
                <div className="mx-auto max-w-5xl px-4 sm:px-6">
                    <button type="button" onClick={() => (window.history.length > 1 ? router.back() : router.push('/jobs'))} className="mb-4 inline-flex min-h-10 items-center gap-1.5 text-sm font-semibold text-white/80 hover:text-white">
                        <ArrowLeftIcon weight="bold" size={16} aria-hidden="true" />
                        {t('detail.back')}
                    </button>
                    <div className="flex items-start gap-3">
                        <CompanyLogo src={job.company_logo} name={job.company} className="h-12 w-12 sm:h-14 sm:w-14" textClass="text-lg" />
                        <div className="min-w-0 flex-1">
                            <h1 className="text-xl font-bold leading-tight tracking-tight sm:text-3xl">{job.title}</h1>
                            <p className="mt-1 flex flex-wrap items-center gap-x-2 text-sm text-white/85">
                                <span className="font-semibold text-white">{job.company}</span>
                                {job.employer_verified && (
                                    <span className="inline-flex items-center gap-1 text-[#93C5FD]">
                                        <SealCheckIcon weight="fill" size={15} aria-hidden="true" />
                                        {t('detail.verifiedEmployer')}
                                    </span>
                                )}
                            </p>
                        </div>
                    </div>
                    <p className="mt-4 text-lg font-bold sm:text-xl">{salary(job.salary_min, job.salary_max)}</p>
                    <p className="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-sm text-white/80">
                        {place && <span className="inline-flex items-center gap-1"><MapPinIcon size={15} aria-hidden="true" />{place}</span>}
                        <span className="inline-flex items-center gap-1"><ClockIcon size={15} aria-hidden="true" />{posted(job.created_at)}</span>
                    </p>
                </div>
            </header>

            <div className="mx-auto grid max-w-5xl grid-cols-1 gap-4 px-4 py-5 sm:px-6 md:grid-cols-12 md:gap-6">
                <div className="space-y-4 md:col-span-8">
                    {(closedBox || statusBox) && <div className="md:hidden">{closedBox}{statusBox}</div>}

                    <section className="rounded-2xl border border-km-border bg-km-surface-card p-4 sm:p-6" aria-label={t('detail.keyFacts')}>
                        <dl className="grid grid-cols-2 gap-x-4 gap-y-4">
                            {facts.map(({ Icon, label, value }) => (
                                <div key={label} className="flex min-w-0 items-start gap-2.5">
                                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[#EBF3FE] text-km-link dark:bg-[#172A50]">
                                        <Icon size={18} aria-hidden="true" />
                                    </span>
                                    <div className="min-w-0">
                                        <dt className="text-xs text-km-text-secondary">{label}</dt>
                                        <dd className="text-sm font-semibold text-km-heading break-words">{value}</dd>
                                    </div>
                                </div>
                            ))}
                        </dl>
                    </section>

                    {job.description && (
                        <Section title={t('detail.about')}>
                            <p className="whitespace-pre-wrap break-words text-[15px] leading-relaxed text-km-text-primary">{job.description}</p>
                        </Section>
                    )}

                    {!!job.requirements?.length && (
                        <Section title={t('detail.requirements')}>
                            <ul className="space-y-2">
                                {job.requirements.map((r) => (
                                    <li key={r} className="flex items-start gap-2 text-[15px] text-km-text-primary">
                                        <CheckCircleIcon size={18} className="mt-0.5 shrink-0 text-km-link" aria-hidden="true" />
                                        <span className="break-words">{r}</span>
                                    </li>
                                ))}
                            </ul>
                        </Section>
                    )}

                    {!!job.we_offer?.length && (
                        <Section title={t('detail.benefits')}>
                            <ul className="space-y-2">
                                {job.we_offer.map((b) => (
                                    <li key={b} className="flex items-start gap-2 text-[15px] text-km-text-primary">
                                        <CurrencyInrIcon size={18} className="mt-0.5 shrink-0 text-emerald-600" aria-hidden="true" />
                                        <span className="break-words">{b}</span>
                                    </li>
                                ))}
                            </ul>
                        </Section>
                    )}

                    <Section title={t('detail.aboutCompany')}>
                        <div className="flex items-center gap-3">
                            <CompanyLogo src={job.company_logo} name={job.company} className="h-11 w-11" textClass="text-base" />
                            <div className="min-w-0 flex-1">
                                <p className="truncate font-semibold text-km-heading">{job.company}</p>
                                <p className={`text-sm ${job.employer_verified ? 'text-km-link' : 'text-km-text-secondary'}`}>
                                    {job.employer_verified ? t('detail.verifiedEmployer') : t('detail.notVerified')}
                                </p>
                            </div>
                            {job.recruiter_id && (
                                <Link href={`/company/${job.recruiter_id}`} className="shrink-0 text-sm font-semibold text-km-link hover:underline">{t('detail.viewCompany')}</Link>
                            )}
                        </div>
                    </Section>

                    {/* How hiring works on KaamMilega */}
                    <Section title={t('detail.howTitle')}>
                        <ol className="grid gap-4 sm:grid-cols-3">
                            {(['apply', 'review', 'offer'] as const).map((step, i) => (
                                <li key={step} className="flex gap-3 sm:flex-col sm:gap-2">
                                    <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[#EBF3FE] text-sm font-bold text-km-link dark:bg-[#172A50]">{i + 1}</span>
                                    <div>
                                        <p className="font-semibold text-km-heading">{t(`detail.how.${step}`)}</p>
                                        <p className="mt-0.5 text-sm text-km-text-secondary">{t(`detail.how.${step}Text`)}</p>
                                    </div>
                                </li>
                            ))}
                        </ol>
                    </Section>

                    {/* Our promise, with the safety warning */}
                    <section className="rounded-2xl border border-emerald-200 bg-emerald-50 p-4 dark:border-emerald-900 dark:bg-[#0B2E22] sm:p-6">
                        <h2 className="flex items-center gap-2 text-base font-bold text-km-heading">
                            <ShieldCheckIcon size={20} weight="fill" className="shrink-0 text-emerald-600" aria-hidden="true" />
                            {t('detail.promiseTitle')}
                        </h2>
                        <ul className="mt-3 space-y-2">
                            {(['noFees', 'liveStatus', 'direct'] as const).map((p) => (
                                <li key={p} className="flex items-start gap-2 text-sm text-km-text-primary">
                                    <CheckCircleIcon size={18} weight="fill" className="mt-0.5 shrink-0 text-emerald-600" aria-hidden="true" />
                                    {t(`detail.promise.${p}`)}
                                </li>
                            ))}
                        </ul>
                        <p className="mt-3 border-t border-emerald-200 pt-3 text-sm text-km-text-secondary dark:border-emerald-900">{t('detail.safety')}</p>
                    </section>
                </div>

                {/* Desktop: the apply box stays beside the details */}
                <aside className="hidden md:col-span-4 md:block">
                    <div className="sticky top-20 space-y-4">
                        <div className="space-y-3 rounded-2xl border border-km-border bg-km-surface-card p-5">
                            {closedBox}
                            {statusBox}
                            {applyButton}
                            <ChatWithHRButton recruiterId={job.recruiter_id} jobTitle={job.title} showHint className="btn-outline flex h-11 w-full items-center justify-center gap-1.5 text-sm font-semibold" />
                            <div className="flex gap-2">
                                <button type="button" onClick={() => toggleSave(job.id)} aria-pressed={isSaved} className="btn-outline flex h-11 flex-1 items-center justify-center gap-1.5 text-sm font-semibold">
                                    <BookmarkSimpleIcon weight={isSaved ? 'fill' : 'regular'} size={18} className={isSaved ? 'text-km-link' : ''} aria-hidden="true" />
                                    {isSaved ? t('savedLabel') : t('save')}
                                </button>
                                <button type="button" onClick={share} aria-label={t('detail.share')} className={iconBtn}>
                                    <ShareNetworkIcon size={18} aria-hidden="true" />
                                </button>
                            </div>
                        </div>
                        <AdSlot placement="job_detail_sidebar" />
                    </div>
                </aside>
            </div>

            {/* Phones: the apply bar stays above the bottom menu */}
            <div className="fixed inset-x-0 bottom-[calc(4rem+env(safe-area-inset-bottom))] z-30 border-t border-km-border bg-km-surface-card px-4 py-2.5 md:hidden">
                <div className="flex items-center gap-2">
                    <button type="button" onClick={() => toggleSave(job.id)} aria-label={isSaved ? t('unsave') : t('save')} aria-pressed={isSaved} className={iconBtn}>
                        <BookmarkSimpleIcon weight={isSaved ? 'fill' : 'regular'} size={20} className={isSaved ? 'text-km-link' : ''} aria-hidden="true" />
                    </button>
                    <button type="button" onClick={share} aria-label={t('detail.share')} className={iconBtn}>
                        <ShareNetworkIcon size={20} aria-hidden="true" />
                    </button>
                    <div className="min-w-0 flex-1">
                        {applyButton ?? (
                            <ChatWithHRButton recruiterId={job.recruiter_id} jobTitle={job.title} className="btn-outline flex h-12 w-full items-center justify-center gap-1.5 text-sm font-semibold" />
                        )}
                    </div>
                </div>
            </div>

            {/* Apply: a sheet from the bottom on phones, a dialog on larger screens */}
            {sheetOpen && (
                <div className="fixed inset-0 z-50 flex items-end justify-center sm:items-center sm:p-4" role="dialog" aria-modal="true" aria-labelledby="apply-title">
                    <button type="button" aria-label={t('close')} className="absolute inset-0 bg-black/50" onClick={() => !sending && setSheetOpen(false)} />
                    <div className="relative flex max-h-[92vh] w-full flex-col rounded-t-3xl bg-km-surface-card sm:max-w-lg sm:rounded-2xl">
                        <div className="flex items-start justify-between gap-3 border-b border-km-border px-4 py-3 sm:px-6">
                            <div className="min-w-0">
                                <h2 id="apply-title" className="text-lg font-bold text-km-heading">{t('detail.applyTitle')}</h2>
                                <p className="truncate text-sm text-km-text-secondary">{job.title} · {job.company}</p>
                            </div>
                            <button type="button" onClick={() => setSheetOpen(false)} disabled={sending} aria-label={t('close')} className="-mr-2 flex h-10 w-10 shrink-0 items-center justify-center rounded-xl text-km-text-secondary hover:bg-km-surface">
                                <XIcon size={20} aria-hidden="true" />
                            </button>
                        </div>

                        <div className="flex-1 space-y-5 overflow-y-auto px-4 py-4 sm:px-6">
                            <div className="flex items-center justify-between gap-3 rounded-xl bg-km-surface p-3">
                                <div className="min-w-0">
                                    <p className="truncate text-sm font-semibold text-km-heading">{myName || t('detail.yourProfile')}</p>
                                    <p className="text-xs text-km-text-secondary">{t('detail.profileShared')}</p>
                                </div>
                                <Link href="/profile" target="_blank" className="shrink-0 text-sm font-semibold text-km-link hover:underline">{t('detail.editProfile')}</Link>
                            </div>

                            <div>
                                <p className="mb-1.5 text-sm font-semibold text-km-heading">
                                    {t('detail.resume')} <span className="font-normal text-km-text-secondary">{t('detail.optional')}</span>
                                </p>
                                <input ref={fileRef} id="resume-file" type="file" accept=".pdf,.doc,.docx" onChange={pickFile} className="sr-only" />
                                {file || (useSaved && savedResume) ? (
                                    <div className="flex items-center gap-3 rounded-xl border border-km-border p-3">
                                        <FileTextIcon size={22} className="shrink-0 text-km-link" aria-hidden="true" />
                                        <div className="min-w-0 flex-1">
                                            <p className="truncate text-sm font-semibold text-km-heading">{file ? file.name : savedResume?.name}</p>
                                            <p className="text-xs text-km-text-secondary">{file ? t('detail.newFile') : t('detail.fromProfile')}</p>
                                        </div>
                                        <label htmlFor="resume-file" className="cursor-pointer px-2 py-2 text-sm font-semibold text-km-link">{t('detail.change')}</label>
                                        <button type="button" onClick={() => (file ? dropFile() : setUseSaved(false))} aria-label={t('detail.removeResume')} className="flex h-10 w-10 items-center justify-center rounded-lg text-km-text-secondary hover:bg-km-surface hover:text-red-600">
                                            <XIcon size={18} aria-hidden="true" />
                                        </button>
                                    </div>
                                ) : (
                                    <label htmlFor="resume-file" className="flex min-h-14 cursor-pointer items-center justify-center gap-2 rounded-xl border-2 border-dashed border-km-border text-sm font-semibold text-km-link hover:border-km-link">
                                        <UploadSimpleIcon size={18} aria-hidden="true" />
                                        {t('detail.upload')}
                                    </label>
                                )}
                                <p className="mt-1 text-xs text-km-text-secondary">{t('detail.fileHint')}</p>
                            </div>

                            <div>
                                <label htmlFor="apply-note" className="mb-1.5 flex items-center justify-between text-sm font-semibold text-km-heading">
                                    <span>{t('detail.note')} <span className="font-normal text-km-text-secondary">{t('detail.optional')}</span></span>
                                    <span className="text-xs font-normal text-km-text-secondary">{note.length}/{NOTE_MAX}</span>
                                </label>
                                <textarea id="apply-note" rows={4} value={note} maxLength={NOTE_MAX} onChange={(e) => setNote(e.target.value)} placeholder={t('detail.notePlaceholder')} className="w-full resize-none rounded-xl border border-km-border bg-km-surface-card p-3 text-base text-km-heading placeholder:text-km-text-secondary/70 focus:border-km-link focus:outline-hidden focus:ring-2 focus:ring-km-link/10" />
                            </div>
                        </div>

                        <div className="flex gap-2 border-t border-km-border px-4 pb-[max(0.75rem,env(safe-area-inset-bottom))] pt-3 sm:px-6">
                            <button type="button" onClick={() => setSheetOpen(false)} disabled={sending} className="btn-outline h-12 flex-1 text-sm">{t('cancel')}</button>
                            <button type="button" onClick={submit} disabled={sending} className="btn-accent flex h-12 flex-[2] items-center justify-center gap-2 text-sm font-semibold disabled:opacity-60">
                                {sending ? t('detail.sending') : t('detail.send')}
                            </button>
                        </div>
                    </div>
                </div>
            )}
            {applyGateSheet}
        </div>
    );
}
