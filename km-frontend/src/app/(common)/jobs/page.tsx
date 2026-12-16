'use client';

import React, { Suspense, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useTranslations } from 'next-intl';
import {
    ArrowRightIcon, BookmarkSimpleIcon, BriefcaseIcon, CaretLeftIcon, CaretRightIcon, ChatCircleIcon, CheckCircleIcon,
    MagnifyingGlassIcon, MapPinIcon, ShieldCheckIcon, SlidersHorizontalIcon, WarningCircleIcon, XIcon,
} from '@phosphor-icons/react';
import PageHero, { HERO_SHELL, HeroAccent } from '@/components/km/PageHero';
import AdSlot from '@/components/ads/AdSlot';
import JobCard, { type JobTag } from '@/components/jobs/JobCard';
import JobFilters from '@/components/jobs/JobFilters';
import { findCity, useAreas, useCities } from '@/lib/api/locations';
import { useJobText } from '@/components/jobs/useJobText';
import { useSeekerJobs } from '@/components/jobs/useSeekerJobs';
import {
    PAGE_SIZE, filterCount, readSearch, seekerApi, writeSearch,
    type JobSearch, type JobsPage,
} from '@/lib/api/seeker';

/** One sponsored card per page of results, after this many jobs */
const AD_AFTER = 4;
/** Popular searches: the label is translated, the search words stay English (job titles are written in English) */
const POPULAR = { delivery: 'Delivery', driver: 'Driver', salesExecutive: 'Sales Executive', telecaller: 'Telecaller', electrician: 'Electrician', warehouse: 'Warehouse' } as const;

function CardSkeleton() {
    return (
        <div className="space-y-3 rounded-2xl border border-km-border bg-km-surface-card p-4 sm:p-5" aria-hidden="true">
            <div className="flex gap-3">
                <div className="h-11 w-11 shrink-0 animate-shimmer rounded-full bg-km-surface" />
                <div className="flex-1 space-y-2">
                    <div className="h-4 w-2/3 animate-shimmer rounded bg-km-surface" />
                    <div className="h-3 w-1/3 animate-shimmer rounded bg-km-surface" />
                </div>
            </div>
            <div className="h-4 w-1/2 animate-shimmer rounded bg-km-surface" />
            <div className="flex gap-2">
                <div className="h-6 w-20 animate-shimmer rounded-lg bg-km-surface" />
                <div className="h-6 w-16 animate-shimmer rounded-lg bg-km-surface" />
                <div className="h-6 w-24 animate-shimmer rounded-lg bg-km-surface" />
            </div>
        </div>
    );
}

function JobsPageContent() {
    const t = useTranslations('seekerJobs');
    const { jobType, education, gender } = useJobText();
    const router = useRouter();
    const pathname = usePathname();
    const params = useSearchParams();
    const search = useMemo(() => readSearch(new URLSearchParams(params.toString())), [params]);

    const ta = useTranslations('areas');
    const { list: cities } = useCities();
    const { list: areas } = useAreas(findCity(cities, search.city)?.id);

    const [data, setData] = useState<JobsPage | null>(null);
    const [failed, setFailed] = useState(false);
    const [loading, setLoading] = useState(true);
    const [reload, setReload] = useState(0);
    const { saved, applied, toggleSave } = useSeekerJobs();
    const [sheetOpen, setSheetOpen] = useState(false);
    const [draft, setDraft] = useState<JobSearch>(search);

    const [q, setQ] = useState(search.q || '');
    const [city, setCity] = useState(search.city || '');
    useEffect(() => { setQ(search.q || ''); setCity(search.city || ''); }, [search.q, search.city]);

    const go = (next: JobSearch, scroll = true) => {
        // Areas belong to a city: another city starts without them
        if (next.city !== search.city && next.areas === search.areas) next = { ...next, areas: undefined };
        const qs = writeSearch(next);
        router.push(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
        if (scroll) window.scrollTo({ top: 0, behavior: 'smooth' });
    };
    /** Any filter change starts again from page 1 */
    const change = (patch: Partial<JobSearch>) => go({ ...search, ...patch, page: 1 }, false);

    const key = writeSearch(search);
    useEffect(() => {
        let alive = true;
        setLoading(true);
        seekerApi.jobs(search)
            .then((res) => { if (alive) { setData({ jobs: res?.jobs || [], total: res?.total || 0 }); setFailed(false); } })
            .catch(() => { if (alive) setFailed(true); })
            .finally(() => { if (alive) setLoading(false); });
        return () => { alive = false; };
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [key, reload]);

    // Emptying a box (its X or deleting the text) drops that filter at once, without pressing Find
    const changeQ = (v: string) => { setQ(v); if (!v.trim() && search.q) go({ ...search, q: undefined, page: 1 }, false); };
    const changeCity = (v: string) => { setCity(v); if (!v.trim() && search.city) go({ ...search, city: undefined, page: 1 }, false); };

    // A tag on a job card turns the same filter on or off
    const isTagActive = (tag: JobTag) => {
        switch (tag.kind) {
            case 'type': return (search.types || []).includes(tag.value);
            case 'exp': return search.exp === Number(tag.value);
            case 'city': return (search.city || '').toLowerCase() === tag.value.toLowerCase();
            case 'edu': return search.edu === tag.value;
        }
    };
    const onTag = (tag: JobTag) => {
        const on = isTagActive(tag);
        if (tag.kind === 'type') {
            const types = search.types || [];
            go({ ...search, types: on ? types.filter((x) => x !== tag.value) : [...types, tag.value], page: 1 });
        } else if (tag.kind === 'exp') go({ ...search, exp: on ? undefined : Number(tag.value), page: 1 });
        else if (tag.kind === 'city') { setCity(on ? '' : tag.value); go({ ...search, city: on ? undefined : tag.value, page: 1 }); }
        else go({ ...search, edu: on ? undefined : tag.value, page: 1 });
    };

    // Most applicants sorts the page that is shown (the count is worked out per job)
    const shown = useMemo(() => {
        const list = data?.jobs || [];
        return search.sort === 'applicants' ? [...list].sort((a, b) => (b.applicant_count || 0) - (a.applicant_count || 0)) : list;
    }, [data, search.sort]);

    const searchPopular = (p: keyof typeof POPULAR) => { setQ(POPULAR[p]); go({ ...search, q: POPULAR[p], page: 1 }); };

    // Numbered pages: first, last, and the ones next to the current page
    const pageButtons = (current: number, last: number) => {
        const out: (number | 'gap')[] = [];
        for (let n = 1; n <= last; n++) {
            if (n === 1 || n === last || Math.abs(n - current) <= 1) out.push(n);
            else if (out[out.length - 1] !== 'gap') out.push('gap');
        }
        return out;
    };

    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        go({ ...search, q: q.trim() || undefined, city: city.trim() || undefined, page: 1 });
    };

    const count = filterCount(search);
    const total = data?.total || 0;
    const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
    const page = search.page || 1;
    const anything = count > 0 || !!search.q || !!search.city;

    // Removable chips for what is on
    const rupees = (n: number) => `₹${n.toLocaleString('en-IN')}`;
    const chips: { label: string; clear: Partial<JobSearch> }[] = [];
    if (search.q) chips.push({ label: `"${search.q}"`, clear: { q: undefined } });
    if (search.city) chips.push({ label: search.city, clear: { city: undefined } });
    if (search.areas) {
        const name = search.areas.length === 1 ? areas.find((a) => a.id === search.areas?.[0])?.name : undefined;
        chips.push({ label: name || ta('count', { count: search.areas.length }), clear: { areas: undefined } });
    }
    (search.types || []).forEach((jt) => chips.push({ label: jobType(jt), clear: { types: (search.types || []).filter((x) => x !== jt) } }));
    if (search.salary) chips.push({ label: t('filters.salaryAtLeast', { amount: rupees(search.salary) }), clear: { salary: undefined } });
    if (search.exp !== undefined) chips.push({ label: search.exp === 0 ? t('filters.fresher') : t('filters.years', { count: search.exp }), clear: { exp: undefined } });
    if (search.posted) chips.push({ label: search.posted === 1 ? t('filters.last24h') : t('filters.lastDays', { count: search.posted }), clear: { posted: undefined } });
    if (search.edu) chips.push({ label: education(search.edu), clear: { edu: undefined } });
    if (search.gender) chips.push({ label: gender(search.gender), clear: { gender: undefined } });

    const clearAll = () => { setQ(''); setCity(''); go({ sort: search.sort }); };

    const openSheet = () => { setDraft(search); setSheetOpen(true); };
    useEffect(() => {
        if (!sheetOpen) return;
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setSheetOpen(false);
        window.addEventListener('keydown', onKey);
        document.body.style.overflow = 'hidden';
        return () => { window.removeEventListener('keydown', onKey); document.body.style.overflow = ''; };
    }, [sheetOpen]);

    const savedLink = (
        <Link href="/jobs/saved" className="inline-flex min-h-10 items-center gap-2 rounded-xl border border-white/30 px-4 text-sm font-semibold text-white hover:bg-white/10">
            <BookmarkSimpleIcon weight="fill" size={16} className="text-[#FF6B00]" aria-hidden="true" />
            {t('savedCount', { count: saved.size })}
        </Link>
    );

    return (
        <div className="min-h-screen bg-km-surface pb-24 font-sans text-km-text-primary">
            {/* Phones: a short header so the search is on the first screen */}
            <header className={`${HERO_SHELL} px-4 pb-14 pt-5 md:hidden`}>
                <h1 className="text-2xl font-extrabold tracking-tight">{t('heroTitle')} <HeroAccent>{t('heroAccent')}</HeroAccent></h1>
                <p className="mt-1 text-sm text-white/80">{t('heroShort')}</p>
                <div className="mt-3 flex flex-wrap gap-2">
                    {savedLink}
                    <Link href="/applications" className="inline-flex min-h-10 items-center gap-2 rounded-xl border border-white/20 px-4 text-sm font-semibold text-white/90 hover:bg-white/10">
                        <CheckCircleIcon size={16} aria-hidden="true" />
                        {t('myApplications')}
                    </Link>
                </div>
            </header>
            <div className="hidden md:block">
                <PageHero
                    overlap
                    kicker={{ label: t('heroKicker'), Icon: BriefcaseIcon, tone: 'jobs' }}
                    title={<>{t('heroTitle')} <HeroAccent>{t('heroAccent')}</HeroAccent></>}
                    description={t('heroText')}
                    highlights={[
                        { Icon: ShieldCheckIcon, label: t('highlightChecked') },
                        { Icon: CheckCircleIcon, label: t('highlightFree') },
                        { Icon: ChatCircleIcon, label: t('highlightChat') },
                    ]}
                    art={{ src: '/jobs-page-hero-art.png', alt: '', wide: true }}
                >
                    <div className="flex flex-wrap items-center gap-3">
                        {savedLink}
                        <Link href="/recruiter" className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-white/20 px-4 text-sm font-semibold text-white/90 hover:bg-white/10">
                            {t('postJob')}
                            <ArrowRightIcon weight="bold" size={14} aria-hidden="true" />
                        </Link>
                    </div>
                </PageHero>
            </div>

            {/* Search */}
            <div className="relative z-20 mx-auto -mt-10 max-w-7xl px-4 sm:px-6 lg:px-8">
                <div className="rounded-2xl border border-km-border bg-km-surface-card p-3 shadow-sm sm:p-4">
                <form onSubmit={submit} role="search" className="flex flex-col gap-2.5 md:flex-row">
                    <label className="flex h-12 shrink-0 items-center gap-2.5 md:flex-1 rounded-xl border border-km-border px-3.5 focus-within:border-km-link focus-within:ring-2 focus-within:ring-km-link/10">
                        <MagnifyingGlassIcon weight="bold" size={18} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
                        <span className="sr-only">{t('searchLabel')}</span>
                        <input type="search" enterKeyHint="search" value={q} onChange={(e) => changeQ(e.target.value)} placeholder={t('searchPlaceholder')} className="min-w-0 flex-1 bg-transparent text-base text-km-heading placeholder:text-km-text-secondary/70 focus:outline-hidden" />
                    </label>
                    <label className="flex h-12 items-center gap-2.5 rounded-xl border border-km-border px-3.5 focus-within:border-km-link focus-within:ring-2 focus-within:ring-km-link/10 md:w-60">
                        <MapPinIcon weight="bold" size={18} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
                        <span className="sr-only">{t('cityLabel')}</span>
                        <input type="search" enterKeyHint="search" value={city} onChange={(e) => changeCity(e.target.value)} placeholder={t('cityPlaceholder')} className="min-w-0 flex-1 bg-transparent text-base text-km-heading placeholder:text-km-text-secondary/70 focus:outline-hidden" />
                    </label>
                    <button type="submit" className="btn-accent flex h-12 items-center justify-center gap-2 px-6 text-sm font-semibold">
                        <MagnifyingGlassIcon weight="bold" size={16} aria-hidden="true" />
                        {t('find')}
                    </button>
                </form>
                {/* Popular searches */}
                <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-km-border pt-3">
                    <span className="mr-1 text-xs font-semibold text-km-text-secondary">{t('popularShort')}</span>
                    {(Object.keys(POPULAR) as (keyof typeof POPULAR)[]).map((p) => (
                        <button key={p} type="button" onClick={() => searchPopular(p)} className="min-h-8 cursor-pointer rounded-lg border border-km-border bg-km-surface px-2.5 text-xs font-medium text-km-text-secondary transition-colors hover:bg-[#EBF3FE] hover:text-km-link dark:hover:bg-[#172A50]">
                            {t(`popularTerm.${p}`)}
                        </button>
                    ))}
                </div>
                </div>
            </div>

            <div className="mx-auto max-w-7xl px-4 pt-5 sm:px-6 lg:px-8">
                <div className="flex items-start gap-8">
                    {/* Desktop filters */}
                    <aside className="sticky top-20 hidden max-h-[calc(100vh-6rem)] w-72 shrink-0 overflow-y-auto rounded-2xl border border-km-border bg-km-surface-card p-5 lg:block" aria-label={t('filters.title')}>
                        <div className="mb-4 flex items-center justify-between">
                            <h2 className="text-base font-bold text-km-heading">{t('filters.title')}</h2>
                            {count > 0 && (
                                <button type="button" onClick={() => change({ areas: undefined, types: undefined, salary: undefined, exp: undefined, gender: undefined, edu: undefined, posted: undefined })} className="text-sm font-semibold text-km-link hover:underline">
                                    {t('filters.clear')}
                                </button>
                            )}
                        </div>
                        <JobFilters value={search} onChange={change} />
                    </aside>

                    <main className="min-w-0 flex-1">
                        {/* Count, sort and the phone filter button */}
                        <div className="mb-3 flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
                            <h2 className="text-base font-bold text-km-heading" aria-live="polite">
                                {loading && !data ? t('searching') : t('found', { count: total })}
                            </h2>
                            <div className="flex items-center gap-2">
                                <label className="flex h-10 items-center gap-1.5 rounded-xl border border-km-border bg-km-surface-card px-3 text-sm">
                                    <span className="text-km-text-secondary">{t('sortLabel')}</span>
                                    <select value={search.sort || 'newest'} onChange={(e) => change({ sort: e.target.value === 'salary' || e.target.value === 'applicants' ? e.target.value : undefined })} className="cursor-pointer bg-transparent font-semibold text-km-heading outline-hidden">
                                        <option value="newest">{t('sortNewest')}</option>
                                        <option value="salary">{t('sortSalary')}</option>
                                        <option value="applicants">{t('sortApplicants')}</option>
                                    </select>
                                </label>
                                <button type="button" onClick={openSheet} className="flex h-10 items-center gap-1.5 rounded-xl border border-km-border bg-km-surface-card px-3 text-sm font-semibold text-km-heading lg:hidden">
                                    <SlidersHorizontalIcon weight="bold" size={16} aria-hidden="true" />
                                    {t('filters.title')}
                                    {count > 0 && <span className="flex h-5 min-w-5 items-center justify-center rounded-full bg-km-link px-1 text-xs text-white">{count}</span>}
                                </button>
                            </div>
                        </div>

                        {chips.length > 0 && (
                            <div className="mb-3 flex flex-wrap items-center gap-2">
                                {chips.map((c) => (
                                    <button key={c.label} type="button" onClick={() => { if ('q' in c.clear) setQ(''); if ('city' in c.clear) setCity(''); change(c.clear); }} className="inline-flex min-h-9 items-center gap-1.5 rounded-full border border-km-link/40 bg-[#EBF3FE] pl-3 pr-2 text-sm font-medium text-km-link dark:bg-[#172A50]" aria-label={t('removeFilter', { name: c.label })}>
                                        <span className="max-w-[14rem] truncate">{c.label}</span>
                                        <XIcon size={14} weight="bold" aria-hidden="true" />
                                    </button>
                                ))}
                                <button type="button" onClick={clearAll} className="min-h-9 px-2 text-sm font-semibold text-km-text-secondary hover:text-km-heading">{t('clearAll')}</button>
                            </div>
                        )}

                        <div className={`space-y-3 ${loading && data ? 'opacity-60' : ''}`} aria-busy={loading}>
                            {loading && !data ? (
                                [0, 1, 2].map((n) => <CardSkeleton key={n} />)
                            ) : failed ? (
                                <div role="alert" className="flex flex-col items-center rounded-2xl border border-km-border bg-km-surface-card px-6 py-12 text-center">
                                    <WarningCircleIcon size={32} weight="duotone" className="mb-2 text-red-500" aria-hidden="true" />
                                    <p className="font-semibold text-km-heading">{t('loadFailed')}</p>
                                    <button type="button" onClick={() => setReload((n) => n + 1)} className="btn-outline mt-4 min-h-10 px-5 text-sm">{t('retry')}</button>
                                </div>
                            ) : !data?.jobs.length ? (
                                <div className="rounded-2xl border border-km-border bg-km-surface-card px-6 py-12 text-center">
                                    <MagnifyingGlassIcon size={32} weight="duotone" className="mx-auto mb-3 text-[#F59E0B]" aria-hidden="true" />
                                    <h3 className="text-lg font-bold text-km-heading">{t('emptyTitle')}</h3>
                                    <p className="mx-auto mt-1 max-w-md text-sm text-km-text-secondary">{anything ? t('emptyFiltered') : t('emptyText')}</p>
                                    {anything && <button type="button" onClick={clearAll} className="btn-outline mt-5 min-h-10 px-5 text-sm">{t('clearAll')}</button>}
                                    <p className="mt-6 text-sm font-semibold text-km-text-secondary">{t('popular')}</p>
                                    <div className="mt-2 flex flex-wrap justify-center gap-2">
                                        {(Object.keys(POPULAR) as (keyof typeof POPULAR)[]).map((p) => (
                                            <button key={p} type="button" onClick={() => { setQ(POPULAR[p]); go({ q: POPULAR[p] }); }} className="min-h-9 rounded-full border border-km-border bg-km-surface px-3.5 text-sm text-km-text-secondary hover:border-km-link hover:text-km-link">
                                                {t(`popularTerm.${p}`)}
                                            </button>
                                        ))}
                                    </div>
                                </div>
                            ) : (
                                shown.map((job, i) => (
                                    <React.Fragment key={job.id}>
                                        <JobCard job={job} applied={applied.get(job.id)} saved={saved.has(job.id)} onToggleSave={() => toggleSave(job.id)} onTag={onTag} isTagActive={isTagActive} />
                                        {i === Math.min(AD_AFTER, shown.length) - 1 && <AdSlot placement="jobs_inline" />}
                                    </React.Fragment>
                                ))
                            )}
                        </div>

                        {data && pages > 1 && (
                            <nav aria-label={t('pages')} className="mt-8 flex flex-wrap items-center justify-center gap-1.5 sm:gap-2">
                                <button type="button" aria-label={t('prev')} disabled={page <= 1 || loading} onClick={() => go({ ...search, page: page - 1 })} className="flex h-10 w-10 cursor-pointer items-center justify-center rounded-xl border border-km-border bg-km-surface-card text-km-text-secondary hover:border-km-link disabled:cursor-not-allowed disabled:opacity-30">
                                    <CaretLeftIcon size={16} weight="bold" aria-hidden="true" />
                                </button>
                                {pageButtons(page, pages).map((n, i) => n === 'gap' ? (
                                    <span key={`gap-${i}`} className="px-1 font-bold text-km-text-secondary" aria-hidden="true">…</span>
                                ) : (
                                    <button
                                        key={n}
                                        type="button"
                                        onClick={() => go({ ...search, page: n })}
                                        aria-current={n === page ? 'page' : undefined}
                                        className={`h-10 min-w-10 cursor-pointer rounded-xl px-2 text-sm font-bold ${n === page ? 'bg-[#071A4D] text-white dark:bg-km-primary' : 'border border-km-border bg-km-surface-card text-km-text-secondary hover:border-km-link'}`}
                                    >
                                        {n}
                                    </button>
                                ))}
                                <button type="button" aria-label={t('next')} disabled={page >= pages || loading} onClick={() => go({ ...search, page: page + 1 })} className="flex h-10 w-10 cursor-pointer items-center justify-center rounded-xl border border-km-border bg-km-surface-card text-km-text-secondary hover:border-km-link disabled:cursor-not-allowed disabled:opacity-30">
                                    <CaretRightIcon size={16} weight="bold" aria-hidden="true" />
                                </button>
                            </nav>
                        )}
                    </main>
                </div>
            </div>

            {/* Phone filter sheet: choices apply when "Show jobs" is pressed */}
            {sheetOpen && (
                <div className="fixed inset-0 z-50 lg:hidden" role="dialog" aria-modal="true" aria-label={t('filters.title')}>
                    <button type="button" aria-label={t('close')} className="absolute inset-0 bg-black/40" onClick={() => setSheetOpen(false)} />
                    <div className="absolute inset-x-0 bottom-0 flex max-h-[88vh] flex-col rounded-t-3xl bg-km-surface-card">
                        <div className="flex items-center justify-between border-b border-km-border px-4 py-3">
                            <h2 className="text-base font-bold text-km-heading">{t('filters.title')}</h2>
                            <button type="button" onClick={() => setSheetOpen(false)} aria-label={t('close')} className="flex h-10 w-10 items-center justify-center rounded-xl text-km-text-secondary hover:bg-km-surface">
                                <XIcon size={20} aria-hidden="true" />
                            </button>
                        </div>
                        <div className="flex-1 overflow-y-auto px-4 py-4">
                            <JobFilters value={draft} onChange={(p) => setDraft((d) => ({ ...d, ...p }))} />
                        </div>
                        <div className="flex gap-2 border-t border-km-border px-4 pb-[max(0.75rem,env(safe-area-inset-bottom))] pt-3">
                            <button type="button" onClick={() => setDraft((d) => ({ q: d.q, city: d.city, sort: d.sort }))} className="btn-outline h-12 flex-1 text-sm">{t('filters.clear')}</button>
                            <button type="button" onClick={() => { setSheetOpen(false); go({ ...draft, page: 1 }); }} className="btn-primary h-12 flex-[2] text-sm font-semibold">{t('filters.show')}</button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

export default function JobsPage() {
    return (
        <Suspense fallback={<div className="min-h-screen bg-km-surface" />}>
            <JobsPageContent />
        </Suspense>
    );
}
