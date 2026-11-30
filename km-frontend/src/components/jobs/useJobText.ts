'use client';

import { useFormatter, useTranslations } from 'next-intl';
import type { AppStatus } from '@/lib/api/seeker';

const rupees = (n: number) => `₹${n.toLocaleString('en-IN')}`;
const DAY = 24 * 60 * 60 * 1000;

/** Keys for job types, qualifications and genders in the seekerJobs messages */
const TYPE_KEY: Record<string, string> = {
    'full-time': 'fullTime', 'part-time': 'partTime', contract: 'contract', freelance: 'freelance', internship: 'internship',
};
const EDU_KEY: Record<string, string> = {
    '10th pass': 'tenth', '12th pass': 'twelfth', diploma: 'diploma', graduation: 'graduation', 'post graduation': 'postGraduation',
};

/** Shared wording for job seeker pages: salary, experience, dates, statuses, in the reader's language */
export function useJobText() {
    const t = useTranslations('seekerJobs');
    const format = useFormatter();

    const salary = (min?: number, max?: number) => {
        if (!min && !max) return t('salaryHidden');
        if (!max || min === max) return t('salaryOne', { amount: rupees((min || max) as number) });
        if (!min) return t('salaryUpTo', { amount: rupees(max) });
        return t('salaryRange', { min: rupees(min), max: rupees(max) });
    };

    const experience = (min?: number, max?: number) => {
        if (!min && !max) return t('fresher');
        if (!min) return t('expUpTo', { max: max as number });
        if (!max || max <= min) return t('expPlus', { min });
        return t('expRange', { min, max });
    };

    const posted = (createdAt: string, now = Date.now()) => {
        const days = Math.floor((now - new Date(createdAt).getTime()) / DAY);
        if (Number.isNaN(days)) return '';
        if (days <= 0) return t('postedToday');
        if (days === 1) return t('postedYesterday');
        if (days < 30) return t('postedDays', { days });
        return t('postedLongAgo');
    };

    const applicants = (count?: number) => {
        if (count === undefined) return '';
        return count === 0 ? t('firstToApply') : t('applicants', { count });
    };

    const jobType = (v?: string) => {
        const key = TYPE_KEY[(v || '').trim().toLowerCase()];
        return key ? t(`type.${key}`) : v || '';
    };

    const education = (v?: string) => {
        const key = EDU_KEY[(v || '').trim().toLowerCase()];
        return key ? t(`edu.${key}`) : v || '';
    };

    const gender = (v?: string) => {
        const g = (v || '').trim().toLowerCase();
        if (g === 'male') return t('gender.male');
        if (g === 'female') return t('gender.female');
        return '';
    };

    const status = (s: AppStatus) => t(`status.${s}`);

    /** "2 Dec 2026", in India time */
    const date = (iso: string) => format.dateTime(new Date(iso), { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'Asia/Kolkata' });

    return { t, salary, experience, posted, applicants, jobType, education, gender, status, date };
}

/** Colours for each application status (light and dark) */
export const STATUS_CHIP: Record<AppStatus, string> = {
    Applied: 'bg-blue-50 text-blue-700 dark:bg-[#14357F] dark:text-[#93C5FD]',
    Shortlisted: 'bg-violet-50 text-violet-700 dark:bg-[#24164A] dark:text-[#C4B5FD]',
    Interviewing: 'bg-orange-50 text-orange-700 dark:bg-[#3A1F0B] dark:text-[#FDBA74]',
    Hired: 'bg-emerald-50 text-emerald-700 dark:bg-[#0B2E22] dark:text-emerald-300',
    Rejected: 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300',
    Withdrawn: 'bg-km-surface text-km-text-secondary border border-km-border',
};
