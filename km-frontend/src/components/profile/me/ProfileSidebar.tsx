'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useLocale, useTranslations } from 'next-intl';
import { ChatCircleIcon, CheckIcon, CopyIcon, PencilSimpleIcon, TranslateIcon } from '@phosphor-icons/react';
import api from '@/lib/axios';
import UserAvatar from '@/components/ui/UserAvatar';
import { LOCALE_NAMES, isLocale } from '@/i18n/config';

/* eslint-disable @typescript-eslint/no-explicit-any */

const CARD = 'rounded-2xl border border-km-border bg-km-surface-card p-5';

/** The public profile link (copy, change) and the site language (changed in Settings, saved to the account) */
export function ProfileLinkCard({ handle, onEditUrl }: { handle: string; onEditUrl: () => void }) {
    const t = useTranslations('myProfile.side');
    const locale = useLocale();
    const [copied, setCopied] = useState(false);
    // Only shown after the profile loads in the browser, so window is there
    const [origin] = useState(() => (typeof window === 'undefined' ? '' : window.location.origin));
    const url = `${origin}/profile/${handle}`;

    const copy = () => {
        navigator.clipboard.writeText(url).then(() => {
            setCopied(true);
            setTimeout(() => setCopied(false), 2500);
        });
    };

    return (
        <section className={`${CARD} space-y-4`}>
            <div className="flex items-center justify-between gap-3">
                <div className="min-w-0 flex-1">
                    <p className="text-sm font-semibold text-km-heading">{t('publicProfile')}</p>
                    <p className="mt-0.5 truncate text-[13px] text-km-text-secondary" title={url}>{url.replace(/^https?:\/\//, '')}</p>
                </div>
                <div className="flex shrink-0 gap-1">
                    <button type="button" onClick={copy} aria-label={copied ? t('copied') : t('copy')} title={copied ? t('copied') : t('copy')} className="flex h-9 w-9 cursor-pointer items-center justify-center rounded-lg border border-km-border text-km-text-secondary hover:bg-km-surface hover:text-km-heading">
                        {copied ? <CheckIcon size={16} weight="bold" className="text-emerald-600 dark:text-emerald-400" aria-hidden="true" /> : <CopyIcon size={16} aria-hidden="true" />}
                    </button>
                    <button type="button" onClick={onEditUrl} aria-label={t('editUrl')} title={t('editUrl')} className="flex h-9 w-9 cursor-pointer items-center justify-center rounded-lg border border-km-border text-km-text-secondary hover:bg-km-surface hover:text-km-heading">
                        <PencilSimpleIcon size={16} aria-hidden="true" />
                    </button>
                </div>
            </div>
            <div className="flex items-center justify-between gap-3 border-t border-km-border pt-4">
                <div className="flex min-w-0 items-center gap-2.5">
                    <TranslateIcon size={20} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
                    <div className="min-w-0">
                        <p className="text-sm font-semibold text-km-heading">{t('language')}</p>
                        <p className="text-[13px] text-km-text-secondary" lang={locale}>{isLocale(locale) ? LOCALE_NAMES[locale] : locale}</p>
                    </div>
                </div>
                <Link href="/settings?tab=preferences" className="shrink-0 text-sm font-semibold text-km-link hover:underline">{t('change')}</Link>
            </div>
        </section>
    );
}

/** A few verified experts to talk to (never the member themself) */
export function ExpertsCard({ selfId }: { selfId: string }) {
    const t = useTranslations('myProfile.side');
    const [experts, setExperts] = useState<any[] | null>(null);

    useEffect(() => {
        let live = true;
        (api.get('/experts') as Promise<any>)
            .then((res) => {
                const list: any[] = Array.isArray(res) ? res : res?.data || [];
                if (live) setExperts(list.filter((e) => (e.id || e._id) !== selfId).slice(0, 3));
            })
            .catch(() => live && setExperts([]));
        return () => {
            live = false;
        };
    }, [selfId]);

    return (
        <section className={CARD} aria-labelledby="side-experts-title">
            <div className="flex items-center justify-between gap-2">
                <h2 id="side-experts-title" className="text-base font-semibold text-km-heading">{t('experts')}</h2>
                <Link href="/network/experts" className="text-sm font-semibold text-km-link hover:underline">{t('explore')}</Link>
            </div>
            {experts?.length === 0 && <p className="mt-3 text-sm text-km-text-secondary">{t('noExperts')}</p>}
            <ul className="mt-3 divide-y divide-km-border empty:hidden">
                {experts === null
                    ? [0, 1, 2].map((i) => <li key={i} className="my-2 h-12 rounded-xl bg-km-surface animate-shimmer" aria-hidden="true" />)
                    : experts.map((e) => {
                        const id = e.id || e._id;
                        const name = e.name || [e.first_name, e.last_name].filter(Boolean).join(' ');
                        const line = e.headline || e.designation || e.expert_category || '';
                        return (
                            <li key={id} className="flex items-center gap-3 py-3 first:pt-0 last:pb-0">
                                <Link href={`/profile/${e.username || id}`} className="h-10 w-10 shrink-0 overflow-hidden rounded-full bg-km-surface">
                                    <UserAvatar src={e.profile_image} name={name} />
                                </Link>
                                <div className="min-w-0 flex-1">
                                    <Link href={`/profile/${e.username || id}`} className="block truncate text-sm font-semibold text-km-heading hover:underline">{name}</Link>
                                    {line && <p className="truncate text-[13px] text-km-text-secondary">{line}</p>}
                                </div>
                                <Link href={`/chat?userId=${id}`} aria-label={t('chatWith', { name })} className="flex h-9 shrink-0 items-center gap-1.5 rounded-lg border border-km-border px-3 text-xs font-semibold text-km-heading hover:bg-km-surface">
                                    <ChatCircleIcon size={16} aria-hidden="true" />
                                    {t('chat')}
                                </Link>
                            </li>
                        );
                    })}
            </ul>
        </section>
    );
}
