'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { useRouter } from 'next/navigation';
import { ArrowLeftIcon, BookmarkSimpleIcon, MagnifyingGlassIcon, WarningCircleIcon } from '@phosphor-icons/react';
import { HERO_SHELL } from '@/components/km/PageHero';
import JobCard, { tagHref } from '@/components/jobs/JobCard';
import { useSeekerJobs } from '@/components/jobs/useSeekerJobs';
import { useSignedIn } from '@/lib/useSignedIn';
import { seekerApi, type SeekerJob } from '@/lib/api/seeker';

/** The member's saved jobs, newest saved first. Jobs that stopped hiring stay, marked as such. */
export default function SavedJobsPage() {
    const t = useTranslations('seekerJobs');
    const { saved, applied, toggleSave } = useSeekerJobs();
    const signedIn = useSignedIn();
    const router = useRouter();
    const [query, setQuery] = useState('');
    const [jobs, setJobs] = useState<SeekerJob[] | null>(null);
    const [order, setOrder] = useState<string[]>([]);
    const [failed, setFailed] = useState(false);
    const [reload, setReload] = useState(0);

    // Load the saved list once; un-saving here keeps the card until the page is reopened (so it can be undone)
    useEffect(() => {
        if (!signedIn) return;
        let alive = true;
        seekerApi.savedIds()
            .then((ids) => {
                // Saved in this order; newest saved first
                const newest = [...ids].reverse();
                if (alive) setOrder(newest);
                return seekerApi.savedJobs(newest);
            })
            .then((res) => {
                if (!alive) return;
                setJobs(res.jobs || []);
                setFailed(false);
            })
            .catch(() => alive && setFailed(true));
        return () => { alive = false; };
    }, [signedIn, reload]);

    const sorted = jobs ? [...jobs].sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id)) : null;
    const openCount = (sorted || []).filter((j) => j.open !== false).length;

    let body: React.ReactNode;
    if (!signedIn) {
        body = (
            <div className="rounded-2xl border border-km-border bg-km-surface-card px-6 py-12 text-center">
                <BookmarkSimpleIcon size={32} weight="duotone" className="mx-auto mb-3 text-km-link" aria-hidden="true" />
                <h2 className="text-lg font-bold text-km-heading">{t('saved.signInTitle')}</h2>
                <p className="mt-1 text-sm text-km-text-secondary">{t('saved.signInText')}</p>
                <Link href="/login?redirect=/jobs/saved" className="btn-primary mt-5 inline-flex min-h-11 items-center px-5 text-sm">{t('signIn')}</Link>
            </div>
        );
    } else if (failed) {
        body = (
            <div role="alert" className="flex flex-col items-center rounded-2xl border border-km-border bg-km-surface-card px-6 py-12 text-center">
                <WarningCircleIcon size={32} weight="duotone" className="mb-2 text-red-500" aria-hidden="true" />
                <p className="font-semibold text-km-heading">{t('loadFailed')}</p>
                <button type="button" onClick={() => { setFailed(false); setJobs(null); setReload((n) => n + 1); }} className="btn-outline mt-4 min-h-10 px-5 text-sm">{t('retry')}</button>
            </div>
        );
    } else if (sorted === null) {
        body = (
            <div className="space-y-3" aria-busy="true">
                {[0, 1, 2].map((n) => <div key={n} className="h-40 animate-shimmer rounded-2xl border border-km-border bg-km-surface-card" />)}
            </div>
        );
    } else if (sorted.length === 0) {
        body = (
            <div className="rounded-2xl border border-km-border bg-km-surface-card px-6 py-12 text-center">
                <BookmarkSimpleIcon size={32} weight="duotone" className="mx-auto mb-3 text-km-link" aria-hidden="true" />
                <h2 className="text-lg font-bold text-km-heading">{t('saved.emptyTitle')}</h2>
                <p className="mt-1 text-sm text-km-text-secondary">{t('saved.emptyText')}</p>
                <Link href="/jobs" className="btn-accent mt-5 inline-flex min-h-11 items-center px-5 text-sm font-semibold">{t('apps.findJobs')}</Link>
            </div>
        );
    } else {
        const words = query.trim().toLowerCase();
        const shown = words
            ? sorted.filter((j) => [j.title, j.company, j.city_name, j.location].some((v) => (v || '').toLowerCase().includes(words)))
            : sorted;
        body = (
            <div className="space-y-3">
                {/* Search within saved jobs */}
                <label className="flex h-12 items-center gap-2.5 rounded-xl border border-km-border bg-km-surface-card px-3.5 focus-within:border-km-link focus-within:ring-2 focus-within:ring-km-link/10">
                    <MagnifyingGlassIcon weight="bold" size={18} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
                    <span className="sr-only">{t('saved.search')}</span>
                    <input type="search" value={query} onChange={(e) => setQuery(e.target.value)} placeholder={t('saved.search')} className="min-w-0 flex-1 bg-transparent text-base text-km-heading placeholder:text-km-text-secondary/70 focus:outline-hidden" />
                </label>
                {shown.length === 0 ? (
                    <p className="rounded-2xl border border-km-border bg-km-surface-card px-6 py-10 text-center text-sm text-km-text-secondary">{t('saved.noMatch')}</p>
                ) : shown.map((job) => (
                    <JobCard key={job.id} job={job} applied={applied.get(job.id)} saved={saved.has(job.id)} onToggleSave={() => toggleSave(job.id)} onTag={(tag) => router.push(tagHref(tag))} />
                ))}
            </div>
        );
    }

    return (
        <div className="min-h-screen bg-km-surface pb-24 font-sans">
            <header className={`${HERO_SHELL} pb-6 pt-5 sm:pb-8 sm:pt-8`}>
                <div className="mx-auto max-w-3xl px-4 sm:px-6">
                    <Link href="/jobs" className="mb-3 inline-flex min-h-10 items-center gap-1.5 text-sm font-semibold text-white/80 hover:text-white">
                        <ArrowLeftIcon size={16} weight="bold" aria-hidden="true" />
                        {t('saved.back')}
                    </Link>
                    <h1 className="text-2xl font-extrabold tracking-tight sm:text-3xl">{t('saved.title')}</h1>
                    {sorted && sorted.length > 0 && <p className="mt-1 text-sm text-white/80">{t('saved.summary', { count: sorted.length, open: openCount })}</p>}
                </div>
            </header>
            <div className="mx-auto max-w-3xl px-4 py-5 sm:px-6">{body}</div>
        </div>
    );
}
