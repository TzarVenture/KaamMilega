'use client';

import { useFormatter, useTranslations } from 'next-intl';
import { ArrowSquareOutIcon, ClockIcon, MapPinIcon, NavigationArrowIcon, NoteIcon, PhoneIcon, VideoCameraIcon } from '@phosphor-icons/react';
import ChatWithHRButton from '@/components/jobs/ChatWithHRButton';
import type { MyInterview } from '@/lib/api/seeker';

export const IST = 'Asia/Kolkata';
const DAY = 24 * 60 * 60 * 1000;
const isLink = (s: string) => /^https?:\/\/\S+$/i.test(s.trim());

/** Calendar days from today to the interview, counted in India time */
function daysAway(at: Date, now: number) {
    const day = (d: Date) => {
        const [y, m, dd] = new Intl.DateTimeFormat('en-CA', { timeZone: IST, year: 'numeric', month: '2-digit', day: '2-digit' }).format(d).split('-').map(Number);
        return Date.UTC(y, m - 1, dd);
    };
    return Math.round((day(at) - day(new Date(now))) / DAY);
}

const STATUS_CHIP = {
    scheduled: 'bg-blue-50 text-blue-700 dark:bg-[#14357F] dark:text-[#93C5FD]',
    completed: 'bg-emerald-50 text-emerald-700 dark:bg-[#0B2E22] dark:text-emerald-300',
    cancelled: 'bg-red-50 text-red-700 dark:bg-[#2A1215] dark:text-red-300',
    over: 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300',
};

/**
 * One interview: date, time, how and where, the employer's notes and the actions.
 * `featured` is the next interview, shown larger at the top with how soon it is.
 */
export default function InterviewCard({ iv, past, featured, now }: { iv: MyInterview; past: boolean; featured?: boolean; now: number }) {
    const t = useTranslations('seekerJobs.interviews');
    const format = useFormatter();
    const at = new Date(iv.scheduled_at);
    const type = (iv.type || '').toLowerCase();
    const typeKey = type.includes('video') ? 'video' : type.includes('phone') ? 'phone' : 'inPerson';
    const TypeIcon = typeKey === 'video' ? VideoCameraIcon : typeKey === 'phone' ? PhoneIcon : MapPinIcon;
    const place = (iv.location || '').trim();
    const cancelled = iv.status === 'Cancelled';
    const changed = iv.status === 'Scheduled' && new Date(iv.updated_at).getTime() - new Date(iv.created_at).getTime() > 60_000;
    const statusKey = cancelled ? 'cancelled' : iv.status === 'Completed' ? 'completed' : past ? 'over' : 'scheduled';
    const live = !past && !cancelled;
    const days = daysAway(at, now);
    const soon = days <= 0 ? t('today') : days === 1 ? t('tomorrow') : t('inDays', { count: days });
    const time = format.dateTime(at, { hour: 'numeric', minute: '2-digit', timeZone: IST });

    const button = 'flex h-11 items-center justify-center gap-1.5 px-4 text-sm font-semibold';

    return (
        <article className={`overflow-hidden rounded-2xl border bg-km-surface-card ${featured ? 'border-km-link' : 'border-km-border'}`}>
            {featured && (
                <p className="flex items-center justify-between gap-2 bg-[#071A4D] px-4 py-2.5 text-sm text-white sm:px-5">
                    <span className="font-semibold">{t('nextUp')}</span>
                    <span className="font-semibold text-[#FDBA74]">{soon}</span>
                </p>
            )}
            <div className="flex gap-4 p-4 sm:p-5">
                {/* Date tile */}
                <div className={`flex w-16 shrink-0 flex-col items-center justify-center rounded-xl py-2 ${live ? 'bg-[#EBF3FE] text-km-link dark:bg-[#172A50] dark:text-[#93C5FD]' : 'bg-km-surface text-km-text-secondary'}`}>
                    <span className="text-xs font-semibold">{format.dateTime(at, { month: 'short', timeZone: IST })}</span>
                    <span className="text-2xl font-bold leading-tight">{format.dateTime(at, { day: 'numeric', timeZone: IST })}</span>
                    <span className="text-xs">{format.dateTime(at, { weekday: 'short', timeZone: IST })}</span>
                </div>

                <div className="min-w-0 flex-1">
                    <h3 className="font-semibold leading-snug text-km-heading">{iv.job?.title || t('interview')}</h3>
                    {iv.job?.company && <p className="truncate text-sm text-km-text-secondary">{iv.job.company}</p>}
                    <p className="mt-2 flex flex-wrap items-center gap-2">
                        <span className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${STATUS_CHIP[statusKey]}`}>{t(`status.${statusKey}`)}</span>
                        {changed && <span className="rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-800 dark:bg-[#2B1D08] dark:text-amber-300">{t('changed')}</span>}
                    </p>
                </div>
            </div>

            <ul className="space-y-2.5 border-t border-km-border px-4 py-3.5 text-sm sm:px-5">
                <li className={`flex items-center gap-2.5 ${cancelled ? 'text-km-text-secondary line-through' : 'text-km-heading'}`}>
                    <ClockIcon size={18} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
                    <span className="font-semibold">{t('time', { time })}</span>
                </li>
                <li className="flex items-start gap-2.5 text-km-text-primary">
                    <TypeIcon size={18} className="mt-px shrink-0 text-km-text-secondary" aria-hidden="true" />
                    <span className="min-w-0 break-words">
                        <span className="font-semibold">{t(`type.${typeKey}`)}</span>
                        {place && !isLink(place) && <span className="text-km-text-secondary"> · {place}</span>}
                        {typeKey === 'phone' && !place && <span className="text-km-text-secondary"> · {t('phoneHint')}</span>}
                    </span>
                </li>
                {iv.notes && (
                    <li className="flex items-start gap-2.5">
                        <NoteIcon size={18} className="mt-px shrink-0 text-km-text-secondary" aria-hidden="true" />
                        <span className="min-w-0">
                            <span className="block text-xs font-semibold text-km-text-secondary">{t('notes')}</span>
                            <span className="block whitespace-pre-wrap break-words text-km-text-primary">{iv.notes}</span>
                        </span>
                    </li>
                )}
            </ul>

            {live && (
                <div className="flex flex-col gap-2 border-t border-km-border bg-km-surface px-4 py-3.5 sm:flex-row sm:px-5">
                    {place && isLink(place) && (
                        <a href={place} target="_blank" rel="noopener noreferrer" className={`btn-accent ${button}`}>
                            <ArrowSquareOutIcon size={16} aria-hidden="true" />{t('join')}
                        </a>
                    )}
                    {place && !isLink(place) && typeKey === 'inPerson' && (
                        <a href={`https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(place)}`} target="_blank" rel="noopener noreferrer" className={`btn-primary ${button}`}>
                            <NavigationArrowIcon size={16} aria-hidden="true" />{t('directions')}
                        </a>
                    )}
                    <ChatWithHRButton recruiterId={iv.recruiter?.id} jobTitle={iv.job?.title} className={`btn-outline cursor-pointer bg-km-surface-card ${button}`} />
                </div>
            )}
        </article>
    );
}
