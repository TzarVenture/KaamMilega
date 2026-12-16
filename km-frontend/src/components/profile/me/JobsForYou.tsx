'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { CaretRightIcon, MapPinIcon, WalletIcon } from '@phosphor-icons/react';
import CompanyLogo from '@/components/ui/CompanyLogo';
import { useJobText } from '@/components/jobs/useJobText';
import { seekerApi, writeSearch, type JobSearch, type SeekerJob } from '@/lib/api/seeker';
import { jobPlace, type PreferredArea } from '@/lib/api/locations';
import { SectionCard } from './ProfileSections';

const SHOW = 3;

/**
 * Open jobs that fit the profile: first in the areas they chose, then the first skill in the member's city, then the city alone, then
 * the skill anywhere. With nothing to match on (or no match), the newest jobs, and the card says so.
 */
export default function JobsForYou({ city, skills, areas }: { city?: string; skills?: string[]; areas?: PreferredArea[] }) {
    const t = useTranslations('myProfile.jobs');
    const { salary } = useJobText();
    const [state, setState] = useState<{ jobs: SeekerJob[]; search: JobSearch; matched: boolean } | null>(null);
    const skill = skills?.find(Boolean);
    const areaKey = (areas || []).map((a) => a.area_id).join(',');

    useEffect(() => {
        let live = true;
        const tries: JobSearch[] = [];
        if (areaKey) {
            // When every chosen area is in one city, the search names it so the filters can show the areas
            const names = new Set((areas || []).map((a) => a.city_name));
            const where: JobSearch = { areas: areaKey.split(','), city: names.size === 1 ? [...names][0] : undefined };
            if (skill) tries.push({ q: skill, ...where });
            tries.push(where);
        }
        if (skill && city) tries.push({ q: skill, city });
        if (city) tries.push({ city });
        if (skill) tries.push({ q: skill });
        tries.push({});
        (async () => {
            for (const search of tries) {
                try {
                    const res = await seekerApi.jobs(search, SHOW);
                    const jobs = (res?.jobs || []).filter((j) => j.open !== false);
                    if (jobs.length || !Object.keys(search).length) {
                        if (live) setState({ jobs: jobs.slice(0, SHOW), search, matched: Object.keys(search).length > 0 });
                        return;
                    }
                } catch {
                    // try the next, wider search
                }
            }
            if (live) setState({ jobs: [], search: {}, matched: false });
        })();
        return () => {
            live = false;
        };
        // areaKey stands for areas
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [city, skill, areaKey]);

    const all = state ? `/jobs${writeSearch(state.search) ? `?${writeSearch(state.search)}` : ''}` : '/jobs';

    return (
        <SectionCard
            id="jobs-for-you"
            title={t('title')}
            action={<Link href={all} className="shrink-0 text-sm font-semibold text-km-link hover:underline">{t('viewAll')}</Link>}
        >
            {state === null ? (
                <div className="space-y-3" aria-hidden="true">
                    {[0, 1, 2].map((i) => <div key={i} className="h-16 rounded-xl bg-km-surface animate-shimmer" />)}
                </div>
            ) : state.jobs.length === 0 ? (
                <p className="text-sm text-km-text-secondary">{t('empty')}</p>
            ) : (
                <>
                    <p className="-mt-2 mb-3 text-[13px] text-km-text-secondary">{state.matched ? t('matched') : t('latest')}</p>
                    <ul className="divide-y divide-km-border rounded-xl border border-km-border">
                        {state.jobs.map((job) => (
                            <li key={job.id}>
                                <Link href={`/jobs/${job.id}`} className="group flex items-center gap-3 px-4 py-3 hover:bg-km-surface">
                                    <CompanyLogo src={job.company_logo} name={job.company} className="h-10 w-10" />
                                    <div className="min-w-0 flex-1">
                                        <p className="truncate text-sm font-semibold text-km-heading group-hover:text-km-link">{job.title}</p>
                                        <p className="truncate text-[13px] text-km-text-secondary">{job.company}</p>
                                        <p className="mt-0.5 flex flex-wrap items-center gap-x-3 text-[13px] text-km-text-secondary">
                                            {job.city_name && (
                                                <span className="inline-flex items-center gap-1"><MapPinIcon size={14} aria-hidden="true" />{jobPlace(job)}</span>
                                            )}
                                            <span className="inline-flex items-center gap-1"><WalletIcon size={14} aria-hidden="true" />{salary(job.salary_min, job.salary_max)}</span>
                                        </p>
                                    </div>
                                    <CaretRightIcon size={16} className="shrink-0 text-km-text-secondary group-hover:text-km-link" aria-hidden="true" />
                                </Link>
                            </li>
                        ))}
                    </ul>
                </>
            )}
        </SectionCard>
    );
}
