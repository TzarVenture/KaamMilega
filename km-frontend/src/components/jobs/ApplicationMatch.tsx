'use client';

import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { CheckCircleIcon, MinusCircleIcon, QuestionIcon } from '@phosphor-icons/react';
import type { MatchProfile, MyApplication } from '@/lib/api/seeker';

type Result = 'yes' | 'no' | 'unknown';
interface Check { key: string; result: Result }

const DAY = 24 * 60 * 60 * 1000;
/** Applied within this long of the job going up counts as an early applicant */
const EARLY_WITHIN = 3 * DAY;

/** Years of experience from the profile's "Fresher", "6 Months", "2 Years", "3+ Years" */
export function profileYears(v?: string): number | null {
    if (!v) return null;
    const s = v.toLowerCase();
    if (s.includes('fresher')) return 0;
    const n = parseFloat(s);
    if (Number.isNaN(n)) return null;
    return s.includes('month') ? n / 12 : n;
}

/** Education as a level, for both the profile's and the job's wording (higher is more) */
export function educationRank(v?: string): number | null {
    if (!v) return null;
    const s = v.toLowerCase();
    if (s.includes('below')) return 0;
    if (s.includes('post')) return 5;
    if (s.includes('graduat')) return 4;
    if (s.includes('diploma') || s.includes('iti')) return 3;
    if (s.includes('12')) return 2;
    if (s.includes('10')) return 1;
    return null;
}

const lower = (v?: string) => (v || '').trim().toLowerCase();

/** How the member's profile compares with what the job asks for. Only checks the job has data for. */
export function matchChecks(app: MyApplication, p: MatchProfile | null): Check[] {
    const job = app.job;
    if (!job) return [];
    const checks: Check[] = [];

    if (job.posted_at) {
        const gap = new Date(app.created_at).getTime() - new Date(job.posted_at).getTime();
        checks.push({ key: 'early', result: gap <= EARLY_WITHIN ? 'yes' : 'no' });
    }

    if (job.city_name) {
        const city = lower(p?.city);
        const jobCity = lower(job.city_name);
        checks.push({ key: 'location', result: !city ? 'unknown' : city.includes(jobCity) || jobCity.includes(city) ? 'yes' : 'no' });
    }

    const years = profileYears(p?.work_experience);
    const min = job.experience_min || 0;
    const max = job.experience_max || 0;
    checks.push({ key: 'experience', result: years === null ? 'unknown' : years >= min && (max <= 0 || years <= max + 1) ? 'yes' : 'no' });

    const needs = educationRank(job.education);
    if (needs !== null) {
        const has = educationRank(p?.education_level);
        checks.push({ key: 'education', result: has === null ? 'unknown' : has >= needs ? 'yes' : 'no' });
    }

    const text = lower([job.title, ...(job.requirements || [])].join(' '));
    const skills = (p?.skills || []).map(lower).filter(Boolean);
    checks.push({ key: 'skills', result: !skills.length ? 'unknown' : skills.some((s) => text.includes(s)) ? 'yes' : 'no' });

    const g = lower(job.gender);
    if (g === 'male' || g === 'female') {
        checks.push({ key: 'gender', result: !p?.gender ? 'unknown' : lower(p.gender) === g ? 'yes' : 'no' });
    }
    return checks;
}

/** Icons sit directly in the row (icons.md: no icon containers) */
const ICON: Record<Result, { Icon: typeof CheckCircleIcon; cls: string; weight: 'fill' | 'regular' }> = {
    yes: { Icon: CheckCircleIcon, cls: 'text-emerald-600 dark:text-emerald-400', weight: 'fill' },
    no: { Icon: MinusCircleIcon, cls: 'text-km-text-secondary', weight: 'regular' },
    unknown: { Icon: QuestionIcon, cls: 'text-amber-600 dark:text-amber-400', weight: 'regular' },
};

/** "How you match": each thing the job asks for, ticked when the profile meets it */
export default function ApplicationMatch({ app, profile }: { app: MyApplication; profile: MatchProfile | null }) {
    const t = useTranslations('seekerJobs.apps.match');
    const checks = matchChecks(app, profile);
    if (!checks.length) return null;
    const met = checks.filter((c) => c.result === 'yes').length;
    const missing = checks.some((c) => c.result === 'unknown');

    return (
        <section>
            <div className="flex items-baseline justify-between gap-2">
                <h3 className="text-sm font-bold text-km-heading">{t('title')}</h3>
                <span className="text-xs font-semibold text-km-text-secondary">{t('score', { met, total: checks.length })}</span>
            </div>
            <ul className="mt-3 grid gap-2.5 sm:grid-cols-2">
                {checks.map(({ key, result }) => {
                    const { Icon, cls, weight } = ICON[result];
                    return (
                        <li key={key} className="flex items-center gap-2.5 text-sm">
                            <Icon size={18} weight={weight} className={`shrink-0 ${cls}`} aria-hidden="true" />
                            <span className={result === 'yes' ? 'text-km-heading' : 'text-km-text-secondary'}>
                                {t(`item.${key}`)}
                                <span className="sr-only">: {t(`result.${result}`)}</span>
                            </span>
                        </li>
                    );
                })}
            </ul>
            {missing && (
                <p className="mt-3 text-xs text-km-text-secondary">
                    {t('missing')}{' '}
                    <Link href="/profile" className="font-semibold text-km-link hover:underline">{t('completeProfile')}</Link>
                </p>
            )}
        </section>
    );
}
