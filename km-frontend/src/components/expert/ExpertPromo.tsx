'use client';

import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { ArrowRightIcon, BookOpenTextIcon, CalendarPlusIcon, CaretRightIcon, ChalkboardTeacherIcon, HourglassMediumIcon, MedalIcon } from '@phosphor-icons/react';
import { useExpertStatus } from '@/lib/useExpertStatus';

const TOOLS = [
    { key: 'mentorships', href: '/expert/mentorship', Icon: ChalkboardTeacherIcon },
    { key: 'createEvent', href: '/user/events/create', Icon: CalendarPlusIcon },
    { key: 'courses', href: '/courses', Icon: BookOpenTextIcon },
] as const;

/**
 * Side-column box about the Expert programme. Members who are not experts are invited to apply;
 * approved experts get their expert shortcuts instead, and applicants see that they are under review.
 */
export default function ExpertPromo({ className = '' }: { className?: string }) {
    const t = useTranslations('expertPromo');
    const status = useExpertStatus();
    // Nothing until we know, so an expert never sees the invite flash up
    if (status === null) return null;

    const shell = `rounded-2xl bg-[#071A4D] p-5 text-white dark:bg-km-primary ${className}`;
    const eyebrow = (
        <p className="flex items-center gap-2 text-[13px] font-semibold text-[#C4B5FD]">
            <MedalIcon size={16} aria-hidden="true" />
            {t('eyebrow')}
        </p>
    );

    if (status === 'approved') {
        return (
            <section className={shell} aria-labelledby="expert-tools-title">
                {eyebrow}
                <h2 id="expert-tools-title" className="mt-2 text-base font-semibold leading-snug">{t('toolsTitle')}</h2>
                <ul className="mt-3 divide-y divide-[#1E3370]">
                    {TOOLS.map(({ key, href, Icon }) => (
                        <li key={key}>
                            <Link href={href} className="group flex items-center gap-3 py-2.5 text-sm text-slate-200 hover:text-white">
                                <Icon size={18} className="shrink-0 text-[#FDBA74]" aria-hidden="true" />
                                <span className="flex-1">{t(`tools.${key}`)}</span>
                                <CaretRightIcon size={14} weight="bold" className="text-slate-400 group-hover:text-white" aria-hidden="true" />
                            </Link>
                        </li>
                    ))}
                </ul>
            </section>
        );
    }

    if (status === 'pending') {
        return (
            <section className={shell}>
                {eyebrow}
                <p className="mt-2 flex items-start gap-2 text-base font-semibold leading-snug">
                    <HourglassMediumIcon size={20} className="mt-0.5 shrink-0 text-[#FDBA74]" aria-hidden="true" />
                    {t('pendingTitle')}
                </p>
                <p className="mt-1.5 text-[13px] leading-relaxed text-slate-300">{t('pendingText')}</p>
                <Link href="/expert/apply" className="mt-3 inline-flex items-center gap-1.5 text-sm font-semibold text-white hover:underline">
                    {t('pendingAction')}
                    <ArrowRightIcon size={14} weight="bold" aria-hidden="true" />
                </Link>
            </section>
        );
    }

    return (
        <section className={shell}>
            {eyebrow}
            <h2 className="mt-2 text-base font-semibold leading-snug">{t('title')}</h2>
            <p className="mt-1.5 text-[13px] leading-relaxed text-slate-300">{t('text')}</p>
            <Link href="/expert/apply" className="btn-accent mt-4 inline-flex h-10 items-center gap-1.5 px-4 text-sm">
                {t('action')}
                <ArrowRightIcon size={14} weight="bold" aria-hidden="true" />
            </Link>
        </section>
    );
}
