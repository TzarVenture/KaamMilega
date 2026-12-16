'use client';

import { useState } from 'react';
import Link from 'next/link';
import {
    ArrowUpRightIcon, BookmarkSimpleIcon, BriefcaseIcon, CheckCircleIcon, ClockIcon, GraduationCapIcon,
    MapPinIcon, SealCheckIcon, UsersIcon, WalletIcon,
} from '@phosphor-icons/react';
import CompanyLogo from '@/components/ui/CompanyLogo';
import ChatWithHRButton from '@/components/jobs/ChatWithHRButton';
import { useJobText } from '@/components/jobs/useJobText';
import { EDUCATION_LEVELS, writeSearch, type AppStatus, type JobSearch, type SeekerJob } from '@/lib/api/seeker';
import { jobPlace } from '@/lib/api/locations';

/** Which filter a tag on the card applies when clicked */
export interface JobTag {
    kind: 'type' | 'exp' | 'city' | 'edu';
    value: string;
}

/** The jobs page with just this tag's filter on (for lists outside the jobs page) */
export function tagHref(tag: JobTag): string {
    const search: JobSearch =
        tag.kind === 'type' ? { types: [tag.value] }
        : tag.kind === 'exp' ? { exp: Number(tag.value) }
        : tag.kind === 'city' ? { city: tag.value }
        : { edu: tag.value };
    return `/jobs?${writeSearch(search)}`;
}

interface Props {
    job: SeekerJob;
    /** The job seeker's application status for this job, if they applied */
    applied?: AppStatus;
    saved?: boolean;
    /** Leave out to hide the save button */
    onToggleSave?: () => void;
    /** Leave out and the tags are plain labels */
    onTag?: (tag: JobTag) => void;
    isTagActive?: (tag: JobTag) => boolean;
}

const NEW_FOR = 2 * 24 * 60 * 60 * 1000;

/**
 * One job in a list, the same everywhere (jobs, company jobs, saved jobs).
 * The whole card opens the job; save, tags, Chat with HR and Apply sit above that link.
 */
export default function JobCard({ job, applied, saved, onToggleSave, onTag, isTagActive }: Props) {
    const { t, salary, experience, posted, applicants, jobType, education } = useJobText();
    // Read the clock once per card, not on every render
    const [now] = useState(Date.now);
    const closed = job.open === false;
    const isNew = !closed && now - new Date(job.created_at).getTime() < NEW_FOR;
    const address = job.location && job.location !== job.city_name ? job.location : '';
    // Chat with HR shows only when the job has a real poster (same rule as the button itself)
    const hasChat = !!job.recruiter_id && job.recruiter_id !== '000000000000000000000000';

    const tags: { tag: JobTag; label: string; Icon?: typeof MapPinIcon }[] = [];
    if (job.job_type) tags.push({ tag: { kind: 'type', value: job.job_type }, label: jobType(job.job_type) });
    tags.push({ tag: { kind: 'exp', value: String(job.experience_min || 0) }, label: experience(job.experience_min, job.experience_max), Icon: BriefcaseIcon });
    if (job.city_name) tags.push({ tag: { kind: 'city', value: job.city_name }, label: jobPlace(job), Icon: MapPinIcon });
    if (job.education && (EDUCATION_LEVELS as readonly string[]).includes(job.education)) {
        tags.push({ tag: { kind: 'edu', value: job.education }, label: education(job.education), Icon: GraduationCapIcon });
    }

    const tagBase = 'inline-flex min-h-8 max-w-full items-center gap-1 rounded-full border px-3 text-xs font-medium';
    const button = 'flex h-11 min-w-0 items-center justify-center gap-1.5 rounded-xl px-4 text-sm font-semibold whitespace-nowrap transition-colors';

    return (
        <article className="relative overflow-hidden rounded-2xl border border-km-border bg-km-surface-card transition-shadow hover:border-km-link/40 hover:shadow-md">
            {closed && (
                <p className="flex items-center gap-1.5 border-b border-red-100 bg-red-50 px-4 py-2 text-xs font-semibold text-red-700 dark:border-red-900/60 dark:bg-[#2A1215] dark:text-red-400 sm:px-5">
                    <ClockIcon weight="bold" size={14} aria-hidden="true" />
                    {t('notHiring')}
                </p>
            )}

            <div className="p-4 sm:p-5">
                {/* Company and title */}
                <div className="flex items-start gap-3">
                    <CompanyLogo src={job.company_logo} name={job.company} className="h-12 w-12 rounded-xl" textClass="text-lg" />
                    <div className="min-w-0 flex-1">
                        <h3 className="line-clamp-2 text-base font-bold leading-snug text-km-heading sm:text-lg">
                            {/* The link stretches over the whole card */}
                            <Link href={`/jobs/${job.id}`} className="after:absolute after:inset-0 hover:text-km-link">
                                {job.title}
                            </Link>
                        </h3>
                        <p className="mt-0.5 flex min-w-0 items-center gap-1 text-sm text-km-text-secondary">
                            <span className="truncate">{job.company}</span>
                            {job.employer_verified && (
                                <SealCheckIcon weight="fill" size={16} className="shrink-0 text-km-link" aria-label={t('verified')} />
                            )}
                        </p>
                    </div>
                    {onToggleSave && (
                        <button
                            type="button"
                            onClick={onToggleSave}
                            aria-label={saved ? t('unsave') : t('save')}
                            aria-pressed={saved}
                            className={`relative z-10 -mr-2 -mt-2 flex h-11 w-11 shrink-0 cursor-pointer items-center justify-center rounded-xl transition-colors hover:bg-km-surface ${saved ? 'text-km-link' : 'text-km-text-secondary'}`}
                        >
                            <BookmarkSimpleIcon weight={saved ? 'fill' : 'regular'} size={22} aria-hidden="true" />
                        </button>
                    )}
                </div>

                {/* Pay and address */}
                <div className="mt-3 space-y-1">
                    <p className="flex items-center gap-2 text-[15px] font-bold text-km-heading">
                        <WalletIcon weight="bold" size={17} className="shrink-0 text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
                        {salary(job.salary_min, job.salary_max)}
                    </p>
                    {address && (
                        <p className="flex items-start gap-2 text-sm text-km-text-secondary">
                            <MapPinIcon size={17} className="mt-0.5 shrink-0" aria-hidden="true" />
                            <span className="line-clamp-1">{address}</span>
                        </p>
                    )}
                </div>

                {/* Tags: tap one to filter jobs by it */}
                <div className="relative z-10 mt-3 flex flex-wrap gap-2">
                    {tags.map(({ tag, label, Icon }) => {
                        const content = (
                            <>
                                {Icon && <Icon size={13} className="shrink-0" aria-hidden="true" />}
                                <span className="truncate">{label}</span>
                            </>
                        );
                        if (!onTag) {
                            return <span key={tag.kind} className={`${tagBase} border-km-border bg-km-surface text-km-text-secondary`}>{content}</span>;
                        }
                        const active = !!isTagActive?.(tag);
                        return (
                            <button
                                key={tag.kind}
                                type="button"
                                onClick={() => onTag(tag)}
                                title={active ? t('tagRemove') : t('tagShow')}
                                aria-pressed={active}
                                className={`${tagBase} cursor-pointer transition-colors ${
                                    active
                                        ? 'border-km-link bg-[#EBF3FE] text-km-link dark:bg-[#172A50]'
                                        : 'border-km-border bg-km-surface text-km-text-secondary hover:border-km-link/50 hover:text-km-link'
                                }`}
                            >
                                {content}
                            </button>
                        );
                    })}
                </div>
            </div>

            {/* When, how many applied, and the actions */}
            <div className="flex flex-col gap-3 border-t border-km-border bg-km-surface px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5">
                <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-km-text-secondary">
                    {isNew && (
                        <span className="rounded-md bg-emerald-50 px-1.5 py-0.5 font-bold text-emerald-700 dark:bg-[#0B2E22] dark:text-emerald-400">{t('new')}</span>
                    )}
                    <span className="inline-flex items-center gap-1">
                        <ClockIcon size={14} aria-hidden="true" />
                        {posted(job.created_at, now)}
                    </span>
                    {!closed && (
                        <span className="inline-flex items-center gap-1">
                            <UsersIcon size={14} aria-hidden="true" />
                            {applicants(job.applicant_count)}
                        </span>
                    )}
                </p>

                <div className={`relative z-10 grid gap-2 sm:flex sm:items-center ${hasChat ? 'grid-cols-2' : 'grid-cols-1'}`}>
                    <ChatWithHRButton
                        recruiterId={job.recruiter_id}
                        jobTitle={job.title}
                        className={`${button} cursor-pointer border border-km-border bg-km-surface-card text-km-heading hover:bg-km-surface`}
                    />
                    {applied ? (
                        <Link
                            href="/applications"
                            className={`${button} border border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100 dark:border-emerald-900 dark:bg-[#0B2E22] dark:text-emerald-400`}
                        >
                            <CheckCircleIcon weight="bold" size={16} className="shrink-0" aria-hidden="true" />
                            <span className="truncate">{t('track', { status: applied === 'Applied' ? t('applied') : t(`status.${applied}`) })}</span>
                        </Link>
                    ) : (
                        <Link
                            href={`/jobs/${job.id}`}
                            className={`${button} ${closed ? 'btn-outline' : 'btn-primary'}`}
                        >
                            {closed ? t('viewJob') : t('viewApply')}
                            <ArrowUpRightIcon weight="bold" size={15} className="shrink-0" aria-hidden="true" />
                        </Link>
                    )}
                </div>
            </div>
        </article>
    );
}
