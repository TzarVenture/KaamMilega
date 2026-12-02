import React from 'react';
import { useTranslations } from 'next-intl';
import { PhoneIcon, ChatCircleIcon, StarIcon, CheckCircleIcon } from '@phosphor-icons/react/dist/ssr';
import s from './instantMilegaLanding.module.css';

// The hero phone: one booking from both sides. "hire" shows the customer's screen (finding a
// worker, then the accepted worker on the way with the start code); "work" shows the worker's
// screen (a 60-second offer, then accepted). It plays once on load (instantMilegaLanding.module.css).
// The screen is a light island (km-on-light) so it looks like the app in both site themes.

const BLOCKS: [number, number, number, number][] = [
    [12, 12, 112, 92], [140, 12, 148, 92],
    [12, 120, 112, 96], [140, 120, 70, 96], [226, 120, 62, 96],
    [12, 232, 112, 96], [140, 232, 148, 96],
];

function MapView() {
    return (
        <svg viewBox="0 0 300 340" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
            <rect width="300" height="340" fill="var(--km-surface)" />
            {BLOCKS.map(([x, y, w, h]) => (
                <rect key={`${x}-${y}`} x={x} y={y} width={w} height={h} rx="10" fill="var(--km-surface-card)" stroke="var(--km-border-subtle)" />
            ))}
            <rect x="12" y="120" width="112" height="96" rx="10" fill="var(--km-skills)" opacity="0.12" />
            {/* Route from the worker (bottom left) to the customer's home */}
            <path className={s.route} d="M68 324 V224 H218 V112" pathLength={100} fill="none" stroke="var(--km-instant)" strokeWidth="5" strokeLinecap="round" strokeLinejoin="round" />
            {/* Home pin, with a ping while the booking looks for a worker */}
            <g transform="translate(218 112)">
                <circle className={s.ping} r="34" fill="var(--km-instant)" />
                <path d="M0 0 C-4 -10 -17 -17 -17 -31 A17 17 0 0 1 17 -31 C17 -17 4 -10 0 0 Z" fill="var(--km-instant)" />
                <path d="M-7 -29 L0 -36 L7 -29 V-22 H-7 Z" fill="#FFFFFF" />
            </g>
            {/* Worker */}
            <g transform="translate(68 300)">
                <circle r="14" fill="#0B5ED7" stroke="#FFFFFF" strokeWidth="3" />
                <circle cy="-3.5" r="3.5" fill="#FFFFFF" />
                <path d="M-6 7 A6 5 0 0 1 6 7 Z" fill="#FFFFFF" />
            </g>
        </svg>
    );
}

const sheet = 'bg-km-surface-card rounded-t-[22px] border-t border-km-border-subtle px-5 pt-5 pb-6';

function CodeDigits({ code }: { code: string }) {
    return (
        <div className="flex gap-2">
            {code.split('').map((d, i) => (
                <span key={i} className="grid place-items-center w-10 h-12 rounded-lg border border-km-border text-xl font-semibold text-km-heading tabular-nums">
                    {d}
                </span>
            ))}
        </div>
    );
}

function HireSheets() {
    const t = useTranslations('instantMilega.phone');
    return (
        <div className={s.sheets}>
            <div className={`${sheet} ${s.first}`}>
                <p className="text-lg font-semibold text-km-heading">{t('finding')}</p>
                <p className="mt-1 text-sm text-km-text-secondary">{t('service')}</p>
                <p className="mt-3 text-sm text-km-text-secondary">{t('nearestFirst')}</p>
                <span className="mt-5 grid place-items-center h-11 rounded-xl border border-km-border text-sm font-semibold text-km-text-primary">
                    {t('cancel')}
                </span>
            </div>
            <div className={`${sheet} ${s.second}`}>
                <div className="flex items-center gap-3">
                    <span className="grid place-items-center w-11 h-11 rounded-full bg-[#0B5ED7] text-white text-lg font-semibold" aria-hidden="true">
                        {t('worker').charAt(0)}
                    </span>
                    <div className="min-w-0 flex-1">
                        <p className="text-base font-semibold text-km-text-primary">{t('worker')}</p>
                        <p className="flex items-center gap-1 text-[13px] whitespace-nowrap text-km-text-secondary">
                            <StarIcon size={14} weight="fill" className="text-amber-500" aria-hidden="true" />
                            {t('workerMeta')}
                        </p>
                    </div>
                    <span className="grid place-items-center w-10 h-10 shrink-0 rounded-full border border-km-border text-km-heading">
                        <PhoneIcon size={18} aria-hidden="true" />
                    </span>
                    <span className="grid place-items-center w-10 h-10 shrink-0 rounded-full border border-km-border text-km-heading">
                        <ChatCircleIcon size={18} aria-hidden="true" />
                    </span>
                </div>
                <p className="mt-4 flex items-center gap-1.5 text-sm font-semibold text-emerald-700">
                    <CheckCircleIcon size={18} weight="fill" aria-hidden="true" />
                    {t('accepted')}
                </p>
                <p className="mt-1 text-2xl font-bold text-km-heading">{t('arriving')}</p>
                <p className="mt-3 text-sm text-km-text-secondary">{t('startCode')}</p>
                <div className="mt-2">
                    <CodeDigits code="4821" />
                </div>
            </div>
        </div>
    );
}

function WorkSheets() {
    const t = useTranslations('instantMilega.phone');
    return (
        <div className={s.sheets}>
            <div className={`${sheet} ${s.first}`}>
                <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                        <p className="text-lg font-semibold text-km-heading">{t('newKaam')}</p>
                        <p className="mt-1 text-sm text-km-text-secondary">{t('kaamMeta')}</p>
                        <p className="mt-2 text-xl font-bold text-km-text-primary">{t('rate')}</p>
                    </div>
                    <svg viewBox="0 0 64 64" className="w-16 h-16 shrink-0" aria-hidden="true">
                        <circle cx="32" cy="32" r="27" fill="none" stroke="var(--km-border)" strokeWidth="6" />
                        <circle className={s.timer} cx="32" cy="32" r="27" pathLength={100} strokeDasharray="100" fill="none" stroke="var(--km-instant)" strokeWidth="6" strokeLinecap="round" transform="rotate(-90 32 32)" />
                        <text x="32" y="38" fontSize="16" fontWeight="600" textAnchor="middle" fill="var(--km-text-primary)">{t('seconds')}</text>
                    </svg>
                </div>
                <div className="mt-5 grid grid-cols-2 gap-2">
                    <span className="grid place-items-center h-11 rounded-xl border border-km-border text-sm font-semibold text-km-text-primary">{t('decline')}</span>
                    <span className="grid place-items-center h-11 rounded-xl bg-km-accent text-white text-sm font-semibold">{t('accept')}</span>
                </div>
            </div>
            <div className={`${sheet} ${s.second}`}>
                <p className="flex items-center gap-1.5 text-sm font-semibold text-emerald-700">
                    <CheckCircleIcon size={18} weight="fill" aria-hidden="true" />
                    {t('acceptedWork')}
                </p>
                <p className="mt-2 text-2xl font-bold text-km-heading">{t('goToCustomer')}</p>
                <p className="mt-1 text-sm text-km-text-secondary">{t('kaamMeta')}</p>
                <p className="mt-4 text-sm text-km-text-secondary">{t('askCode')}</p>
                <div className="mt-2 flex gap-2">
                    <span className="flex-1 grid place-items-center h-11 rounded-xl border border-km-border text-sm font-semibold text-km-text-primary">{t('call')}</span>
                    <span className="flex-1 grid place-items-center h-11 rounded-xl border border-km-border text-sm font-semibold text-km-text-primary">{t('chat')}</span>
                </div>
            </div>
        </div>
    );
}

export default function BookingPhone({ mode }: { mode: 'hire' | 'work' }) {
    const t = useTranslations('instantMilega.phone');
    return (
        <figure className={`km-on-light ${s.phone}`} role="img" aria-label={t(mode === 'hire' ? 'labelHire' : 'labelWork')}>
            <div className={s.screen} aria-hidden="true">
                <div className={s.map}>
                    <MapView />
                </div>
                {mode === 'hire' ? <HireSheets /> : <WorkSheets />}
            </div>
        </figure>
    );
}
