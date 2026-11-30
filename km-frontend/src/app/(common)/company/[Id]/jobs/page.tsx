'use client';
import React, { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import { BriefcaseIcon, WarningCircleIcon } from '@phosphor-icons/react';
import { useCompany } from "../CompanyContext";
import { useRouter } from 'next/navigation';
import JobCard, { tagHref } from '@/components/jobs/JobCard';
import { useSeekerJobs } from '@/components/jobs/useSeekerJobs';
import { seekerApi, type SeekerJob } from '@/lib/api/seeker';

const LIMIT = 20;

/** The company's open jobs, listed under the same rules as the main jobs page */
export default function CompanyJobsPage() {
    const t = useTranslations('company');
    const ts = useTranslations('seekerJobs');
    const { company } = useCompany();
    const router = useRouter();
    const { saved, applied, toggleSave } = useSeekerJobs();
    const [jobs, setJobs] = useState<SeekerJob[] | null>(null);
    const [total, setTotal] = useState(0);
    const [page, setPage] = useState(1);
    const [failed, setFailed] = useState(false);
    const [loading, setLoading] = useState(false);
    const [reload, setReload] = useState(0);

    useEffect(() => {
        if (!company?.id) return;
        let alive = true;
        seekerApi.companyJobs(company.id, page, LIMIT)
            .then((res) => {
                if (!alive) return;
                const list = res?.jobs || [];
                setJobs((prev) => (page === 1 ? list : [...(prev || []), ...list]));
                setTotal(res?.total || 0);
                setFailed(false);
            })
            .catch(() => alive && setFailed(true))
            .finally(() => alive && setLoading(false));
        return () => { alive = false; };
    }, [company?.id, page, reload]);

    if (failed && !jobs) {
        return (
            <section role="alert" className="flex flex-col items-center rounded-2xl border border-km-border bg-km-surface-card p-10 text-center">
                <WarningCircleIcon size={32} weight="duotone" className="mb-2 text-red-500" aria-hidden="true" />
                <p className="font-semibold text-km-heading">{ts('loadFailed')}</p>
                <button type="button" onClick={() => { setFailed(false); setLoading(true); setReload((n) => n + 1); }} className="btn-outline mt-4 min-h-10 px-5 text-sm">{ts('retry')}</button>
            </section>
        );
    }

    if (jobs === null) {
        return (
            <div className="space-y-4" aria-busy="true">
                {[1, 2, 3].map((n) => <div key={n} className="h-40 animate-pulse rounded-2xl border border-km-border bg-km-surface-card" />)}
            </div>
        );
    }

    if (jobs.length === 0) {
        return (
            <section className="rounded-2xl border border-km-border bg-km-surface-card p-10 text-center">
                <BriefcaseIcon size={32} weight="duotone" className="mx-auto mb-3 text-km-heading" aria-hidden="true" />
                <h2 className="text-base font-bold text-km-text-primary">{t('noJobs')}</h2>
                <p className="mt-1 text-sm text-km-text-secondary">{t('noJobsText')}</p>
            </section>
        );
    }

    return (
        <section className="space-y-3">
            {jobs.map((job) => (
                <JobCard key={job.id} job={job} applied={applied.get(job.id)} saved={saved.has(job.id)} onToggleSave={() => toggleSave(job.id)} onTag={(tag) => router.push(tagHref(tag))} />
            ))}
            {jobs.length < total && (
                <button type="button" disabled={loading} onClick={() => { setLoading(true); setPage((p) => p + 1); }} className="btn-outline h-11 w-full text-sm font-semibold disabled:opacity-60">
                    {loading ? ts('loading') : ts('showMore', { count: total - jobs.length })}
                </button>
            )}
        </section>
    );
}
