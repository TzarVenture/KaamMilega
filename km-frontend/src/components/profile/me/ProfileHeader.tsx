'use client';

import { useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { useTranslations } from 'next-intl';
import {
    ArrowSquareOutIcon, BriefcaseIcon, CameraIcon, CaretDownIcon, CheckIcon, CopyIcon, DotsThreeIcon, EnvelopeSimpleIcon,
    FolderIcon, GlobeIcon, GraduationCapIcon, FactoryIcon, MapPinIcon, PencilSimpleIcon, PlusIcon, StarIcon, TextAlignLeftIcon, UsersIcon, WrenchIcon,
} from '@phosphor-icons/react';
import CustomImage from '@/components/ui/CustomImage';
import UserAvatar from '@/components/ui/UserAvatar';
import UserBadges from '@/components/ui/UserBadges';
import type { ProfileCompletion } from '@/lib/profileStrength';
import type { PreferredArea } from '@/lib/api/locations';
import ProgressRing from './ProgressRing';

/** Every dialog the header can open */
export type HeaderAction =
    | 'photo' | 'background' | 'intro' | 'contact' | 'emailVerify' | 'portfolioLink' | 'about' | 'skill'
    | 'experience' | 'education' | 'project' | 'openToWork' | 'services';

/* eslint-disable @typescript-eslint/no-explicit-any */
interface Props {
    user: any;
    completion: ProfileCompletion | null;
    onAction: (a: HeaderAction) => void;
    onOpenPanel: () => void;
}

/** Closes on an outside click or Escape */
function useMenu() {
    const [open, setOpen] = useState(false);
    const ref = useRef<HTMLDivElement>(null);
    useEffect(() => {
        if (!open) return;
        const onDown = (e: MouseEvent) => ref.current && !ref.current.contains(e.target as Node) && setOpen(false);
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
        document.addEventListener('mousedown', onDown);
        document.addEventListener('keydown', onKey);
        return () => {
            document.removeEventListener('mousedown', onDown);
            document.removeEventListener('keydown', onKey);
        };
    }, [open]);
    return { open, setOpen, ref };
}

// On phones the menus span the card (their wrapper is not positioned there), on larger screens they hang under their button
const MENU = 'absolute inset-x-4 z-40 mt-2 rounded-2xl border border-km-border bg-km-surface-card py-2 shadow-lg sm:inset-x-auto sm:left-0 sm:w-80';
const MENU_ITEM = 'flex w-full cursor-pointer items-center gap-3 px-4 py-2.5 text-left hover:bg-km-surface';

export const profileHandle = (user: any) => user?.username || user?.id || user?._id || '';

export default function ProfileHeader({ user, completion, onAction, onOpenPanel }: Props) {
    const t = useTranslations('myProfile');
    const { open: openToOpen, setOpen: setOpenToOpen, ref: openToRef } = useMenu();
    const { open: addOpen, setOpen: setAddOpen, ref: addRef } = useMenu();
    const { open: moreOpen, setOpen: setMoreOpen, ref: moreRef } = useMenu();
    const [copied, setCopied] = useState(false);

    const name = user.first_name ? `${user.first_name} ${user.last_name || ''}`.trim() : user.name;
    const ta = useTranslations('areas');
    const city = [user.city, user.state].filter(Boolean).join(', ');
    const handle = profileHandle(user);
    const portfolio = user.portfolio_url ? (user.portfolio_url.startsWith('http') ? user.portfolio_url : `https://${user.portfolio_url}`) : '';
    const otw = user.open_to_work?.is_open ? user.open_to_work : null;
    const svc = user.providing_services?.is_providing ? user.providing_services : null;

    const copyLink = () => {
        navigator.clipboard.writeText(`${window.location.origin}/profile/${handle}`).then(() => {
            setCopied(true);
            setTimeout(() => setCopied(false), 2500);
        });
    };

    const pick = (close: (v: boolean) => void, a: HeaderAction) => {
        close(false);
        onAction(a);
    };

    const sections: { key: HeaderAction; Icon: typeof BriefcaseIcon; label: string; text: string; count?: number; set?: boolean }[] = [
        { key: 'experience', Icon: BriefcaseIcon, label: t('addMenu.experience'), text: t('addMenu.experienceText'), count: user.experience?.length || 0 },
        { key: 'education', Icon: GraduationCapIcon, label: t('addMenu.education'), text: t('addMenu.educationText'), count: user.education?.length || 0 },
        { key: 'skill', Icon: StarIcon, label: t('addMenu.skills'), text: t('addMenu.skillsText'), count: user.skills?.length || 0 },
        { key: 'project', Icon: FolderIcon, label: t('addMenu.projects'), text: t('addMenu.projectsText'), count: user.projects?.length || 0 },
        { key: 'about', Icon: TextAlignLeftIcon, label: t('addMenu.about'), text: t('addMenu.aboutText'), set: Boolean(user.about) },
        { key: 'portfolioLink', Icon: GlobeIcon, label: t('addMenu.portfolio'), text: t('addMenu.portfolioText'), set: Boolean(user.portfolio_url) },
    ];

    return (
        <section className="relative z-20 rounded-2xl border border-km-border bg-km-surface-card">
            {/* Cover */}
            <div className="relative h-28 overflow-hidden rounded-t-2xl bg-[#071A4D] sm:h-44">
                {user.cover_image ? (
                    <CustomImage src={user.cover_image} alt="" className="h-full w-full object-cover" />
                ) : (
                    <div className="h-full w-full bg-[linear-gradient(120deg,#071A4D_0%,#0B1F52_55%,#14357F_100%)]" aria-hidden="true" />
                )}
                <button
                    type="button"
                    onClick={() => onAction('background')}
                    aria-label={t('header.changeCover')}
                    className="absolute right-3 top-3 flex h-9 w-9 cursor-pointer items-center justify-center rounded-full border border-km-border bg-km-surface-card text-km-heading hover:bg-km-surface"
                >
                    <CameraIcon size={18} aria-hidden="true" />
                </button>
            </div>

            <div className="px-4 pb-5 sm:px-6 sm:pb-6">
                {/* Photo, profile strength, edit */}
                <div className="flex items-end justify-between gap-3">
                    <div className="relative -mt-12 shrink-0 sm:-mt-16">
                        <button
                            type="button"
                            onClick={() => onAction('photo')}
                            aria-label={t('header.changePhoto')}
                            className="block h-24 w-24 cursor-pointer overflow-hidden rounded-full border-4 border-km-surface-card bg-km-surface sm:h-32 sm:w-32"
                        >
                            <UserAvatar src={user.profile_image} name={name} />
                        </button>
                        <span className="pointer-events-none absolute bottom-1 right-1 flex h-8 w-8 items-center justify-center rounded-full border border-km-border bg-km-surface-card text-km-heading" aria-hidden="true">
                            <CameraIcon size={16} />
                        </span>
                    </div>

                    <div className="flex items-center gap-1 pt-3">
                        {completion && (
                            <button
                                type="button"
                                onClick={onOpenPanel}
                                aria-label={t('progress.ring', { score: completion.score, tier: t(`progress.tier.${Math.max(0, Math.min(3, completion.tier))}`) })}
                                className="flex cursor-pointer items-center gap-2.5 rounded-xl py-1 pl-1 pr-2 hover:bg-km-surface"
                            >
                                <ProgressRing score={completion.score} size={48} stroke={4} />
                                <span className="hidden text-left sm:block">
                                    <span className="block text-xs text-km-text-secondary">{t('progress.strength')}</span>
                                    <span className="block text-sm font-semibold text-km-heading">{t(`progress.tier.${Math.max(0, Math.min(3, completion.tier))}`)}</span>
                                </span>
                            </button>
                        )}
                        <button
                            type="button"
                            onClick={() => onAction('intro')}
                            aria-label={t('header.editIntro')}
                            className="flex h-10 w-10 cursor-pointer items-center justify-center rounded-full text-km-text-secondary hover:bg-km-surface hover:text-km-heading"
                        >
                            <PencilSimpleIcon size={20} aria-hidden="true" />
                        </button>
                    </div>
                </div>

                {/* Name and details */}
                <div className="mt-3">
                    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                        <h1 className="text-xl font-semibold leading-tight text-km-heading sm:text-2xl">{name}</h1>
                        <UserBadges badges={user.badges} labelled />
                    </div>
                    {user.headline || user.designation ? (
                        <p className="mt-1 text-[15px] text-km-text-primary">{user.headline || user.designation}</p>
                    ) : (
                        <button type="button" onClick={() => onAction('intro')} className="mt-1 cursor-pointer text-[15px] font-medium text-km-link hover:underline">
                            {t('header.addHeadline')}
                        </button>
                    )}

                    <p className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-sm text-km-text-secondary">
                        {city ? (
                            <span className="inline-flex items-center gap-1.5">
                                <MapPinIcon size={16} aria-hidden="true" />
                                {city}
                            </span>
                        ) : (
                            <button type="button" onClick={() => onAction('intro')} className="inline-flex cursor-pointer items-center gap-1.5 font-medium text-km-link hover:underline">
                                <MapPinIcon size={16} aria-hidden="true" />
                                {t('header.addCity')}
                            </button>
                        )}
                        {user.preferred_areas?.length > 0 && (
                            <span className="inline-flex items-center gap-1.5">
                                <FactoryIcon size={16} className="shrink-0" aria-hidden="true" />
                                {ta(user.preferred_areas.length > 2 ? 'prefersMore' : 'prefers', {
                                    names: user.preferred_areas.slice(0, 2).map((a: PreferredArea) => a.name).join(', '),
                                    count: user.preferred_areas.length - 2,
                                })}
                            </span>
                        )}
                        <Link href="/network" className="inline-flex items-center gap-1.5 hover:text-km-heading hover:underline">
                            <UsersIcon size={16} aria-hidden="true" />
                            {t('header.connections', { count: user.connections_count || 0 })}
                        </Link>
                        <button type="button" onClick={() => onAction('contact')} className="inline-flex cursor-pointer items-center gap-1.5 font-medium text-km-link hover:underline">
                            <EnvelopeSimpleIcon size={16} aria-hidden="true" />
                            {t('header.contactInfo')}
                        </button>
                    </p>

                    <p className="mt-2 flex items-center gap-2 text-sm">
                        <GlobeIcon size={16} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
                        {portfolio ? (
                            <>
                                <a href={portfolio} target="_blank" rel="noopener noreferrer" className="inline-flex min-w-0 items-center gap-1 font-medium text-km-link hover:underline">
                                    <span className="truncate">{user.portfolio_label || t('header.portfolio')}</span>
                                    <ArrowSquareOutIcon size={14} className="shrink-0" aria-hidden="true" />
                                </a>
                                <button type="button" onClick={() => onAction('portfolioLink')} aria-label={t('header.editPortfolio')} className="cursor-pointer rounded p-1 text-km-text-secondary hover:text-km-heading">
                                    <PencilSimpleIcon size={14} aria-hidden="true" />
                                </button>
                            </>
                        ) : (
                            <button type="button" onClick={() => onAction('portfolioLink')} className="cursor-pointer font-medium text-km-link hover:underline">
                                {t('header.addPortfolio')}
                            </button>
                        )}
                    </p>

                    {/* Email: only when something needs doing. A verified email lives in Contact info. */}
                    {!user.is_email_verified && (
                        <div className="mt-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 dark:border-[#5A3B0B] dark:bg-[#2B1D08]">
                            <p className="flex items-center gap-2 text-sm text-amber-900">
                                <EnvelopeSimpleIcon size={18} className="shrink-0" aria-hidden="true" />
                                <span className="min-w-0 break-words">{user.email ? t('header.emailUnverified', { email: user.email }) : t('header.emailMissing')}</span>
                            </p>
                            <button
                                type="button"
                                onClick={() => onAction('emailVerify')}
                                className="h-9 shrink-0 cursor-pointer rounded-lg bg-[#B45309] px-4 text-xs font-semibold text-white hover:bg-[#92400E]"
                            >
                                {user.email ? t('header.verifyEmail') : t('header.addEmail')}
                            </button>
                        </div>
                    )}

                    {/* Actions */}
                    <div className="mt-5 grid grid-cols-[1fr_1fr_auto] items-center gap-2 sm:flex sm:flex-wrap">
                        <div className="sm:relative" ref={openToRef}>
                            <button
                                type="button"
                                onClick={() => setOpenToOpen(!openToOpen)}
                                aria-expanded={openToOpen}
                                aria-haspopup="menu"
                                className="btn-primary inline-flex h-10 w-full cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap px-4 text-sm sm:w-auto sm:px-5"
                            >
                                {t('header.openTo')}
                                <CaretDownIcon size={14} weight="bold" className={`transition-transform ${openToOpen ? 'rotate-180' : ''}`} aria-hidden="true" />
                            </button>
                            {openToOpen && (
                                <div className={MENU} role="menu">
                                    <p className="px-4 pb-1 pt-1 text-xs font-semibold text-km-text-secondary">{t('openTo.title')}</p>
                                    {([
                                        { key: 'openToWork', Icon: BriefcaseIcon, label: t('openTo.job'), text: t('openTo.jobText'), on: Boolean(otw) },
                                        { key: 'services', Icon: WrenchIcon, label: t('openTo.services'), text: t('openTo.servicesText'), on: Boolean(svc) },
                                    ] as const).map(({ key, Icon, label, text, on }) => (
                                        <button key={key} type="button" role="menuitem" onClick={() => pick(setOpenToOpen, key)} className={MENU_ITEM}>
                                            <Icon size={20} className="shrink-0 text-km-heading" aria-hidden="true" />
                                            <span className="min-w-0 flex-1">
                                                <span className="block text-sm font-semibold text-km-heading">{label}</span>
                                                <span className="block text-xs text-km-text-secondary">{text}</span>
                                            </span>
                                            {on && <span className="shrink-0 rounded-full bg-emerald-50 px-2 py-0.5 text-xs font-semibold text-emerald-700 dark:bg-[#0B2E22] dark:text-emerald-300">{t('openTo.on')}</span>}
                                        </button>
                                    ))}
                                </div>
                            )}
                        </div>

                        <div className="sm:relative" ref={addRef}>
                            <button
                                type="button"
                                onClick={() => setAddOpen(!addOpen)}
                                aria-expanded={addOpen}
                                aria-haspopup="menu"
                                className="btn-outline inline-flex h-10 w-full cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap px-3 text-sm sm:w-auto sm:px-4"
                            >
                                <PlusIcon size={16} weight="bold" className="hidden min-[400px]:block" aria-hidden="true" />
                                {t('header.addSection')}
                            </button>
                            {addOpen && (
                                <div className={MENU} role="menu">
                                    <p className="px-4 pb-1 pt-1 text-xs font-semibold text-km-text-secondary">{t('addMenu.title')}</p>
                                    {sections.map(({ key, Icon, label, text, count, set }) => (
                                        <button key={key} type="button" role="menuitem" onClick={() => pick(setAddOpen, key)} className={MENU_ITEM}>
                                            <Icon size={20} className="shrink-0 text-km-heading" aria-hidden="true" />
                                            <span className="min-w-0 flex-1">
                                                <span className="block text-sm font-semibold text-km-heading">{label}</span>
                                                <span className="block text-xs text-km-text-secondary">{text}</span>
                                            </span>
                                            <span className="shrink-0 text-xs font-medium text-km-text-secondary">
                                                {count !== undefined ? (count > 0 ? t('addMenu.count', { count }) : t('addMenu.add')) : set ? t('addMenu.done') : t('addMenu.add')}
                                            </span>
                                        </button>
                                    ))}
                                </div>
                            )}
                        </div>

                        <div className="sm:relative" ref={moreRef}>
                            <button
                                type="button"
                                onClick={() => setMoreOpen(!moreOpen)}
                                aria-expanded={moreOpen}
                                aria-haspopup="menu"
                                aria-label={t('header.more')}
                                className="flex h-10 w-10 cursor-pointer items-center justify-center rounded-xl border border-km-border text-km-heading hover:bg-km-surface"
                            >
                                <DotsThreeIcon size={20} weight="bold" aria-hidden="true" />
                            </button>
                            {moreOpen && (
                                <div className={`${MENU} sm:left-auto sm:right-0 sm:w-56`} role="menu">
                                    <button type="button" role="menuitem" onClick={() => { copyLink(); setMoreOpen(false); }} className={`${MENU_ITEM} text-sm text-km-heading`}>
                                        <CopyIcon size={18} aria-hidden="true" />
                                        {t('header.copyLink')}
                                    </button>
                                    <Link href={`/profile/${handle}`} role="menuitem" onClick={() => setMoreOpen(false)} className={`${MENU_ITEM} text-sm text-km-heading`}>
                                        <ArrowSquareOutIcon size={18} aria-hidden="true" />
                                        {t('header.viewPublic')}
                                    </Link>
                                </div>
                            )}
                        </div>

                        {copied && (
                            <span role="status" className="col-span-3 inline-flex items-center gap-1 text-sm font-medium text-emerald-700 dark:text-emerald-400">
                                <CheckIcon size={16} weight="bold" aria-hidden="true" />
                                {t('header.linkCopied')}
                            </span>
                        )}
                    </div>

                    {/* Open to work / providing services */}
                    {(otw || svc) && (
                        <div className="mt-5 grid gap-3 md:grid-cols-2">
                            {otw && (
                                <StatusCard
                                    dot="bg-emerald-500"
                                    title={t('status.openToWork')}
                                    tag={otw.visibility === 'recruiters' ? t('status.recruitersOnly') : t('status.everyone')}
                                    line={otw.job_titles?.length ? otw.job_titles.join(', ') : t('status.anyRole')}
                                    sub={[otw.job_types?.join(', '), otw.locations?.join(', ')].filter(Boolean).join(' · ') || t('status.anyArrangement')}
                                    edit={t('status.edit')}
                                    onEdit={() => onAction('openToWork')}
                                />
                            )}
                            {svc && (
                                <StatusCard
                                    dot="bg-[#FF6B00]"
                                    title={t('status.services')}
                                    tag={svc.hourly_rate ? t('status.perHour', { rate: svc.hourly_rate }) : undefined}
                                    line={svc.services?.length ? svc.services.join(', ') : t('status.servicesAny')}
                                    sub={svc.description}
                                    edit={t('status.edit')}
                                    onEdit={() => onAction('services')}
                                />
                            )}
                        </div>
                    )}
                </div>
            </div>
        </section>
    );
}

function StatusCard({ dot, title, tag, line, sub, edit, onEdit }: { dot: string; title: string; tag?: string; line: string; sub?: string; edit: string; onEdit: () => void }) {
    return (
        <div className="rounded-xl border border-km-border bg-km-surface p-4">
            <div className="flex items-center justify-between gap-2">
                <p className="flex items-center gap-2 text-sm font-semibold text-km-heading">
                    <span className={`h-2 w-2 rounded-full ${dot}`} aria-hidden="true" />
                    {title}
                </p>
                {tag && <span className="text-xs font-medium text-km-text-secondary">{tag}</span>}
            </div>
            <p className="mt-1.5 line-clamp-1 text-sm text-km-text-primary">{line}</p>
            {sub && <p className="mt-0.5 line-clamp-2 text-xs text-km-text-secondary">{sub}</p>}
            <button type="button" onClick={onEdit} className="mt-2.5 inline-flex cursor-pointer items-center gap-1 text-xs font-semibold text-km-link hover:underline">
                <PencilSimpleIcon size={13} aria-hidden="true" />
                {edit}
            </button>
        </div>
    );
}
