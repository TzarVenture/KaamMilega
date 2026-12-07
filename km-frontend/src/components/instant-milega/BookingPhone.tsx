import React from 'react';
import { useTranslations } from 'next-intl';
import { PhoneIcon, ChatCircleIcon, StarIcon, CheckCircleIcon } from '@phosphor-icons/react/dist/ssr';
import s from './instantMilegaLanding.module.css';

// The hero phone: one booking from both sides. "hire" shows the customer's screen (finding a
// worker, then the accepted worker on the way with the start code); "work" shows the worker's
// screen (a 60-second offer, then accepted). It plays once on load (instantMilegaLanding.module.css).
// The screen is a light island (km-on-light) so it looks like the app in both site themes.

// A city map in the style of the app's map: beige blocks with buildings, white streets, a park
// and a lake, and the worker's route drawn over it. Fixed colours: the screen is a light island.
const STREETS_H = [58, 150, 262];
const STREETS_V = [70, 178, 252];
const BUILDINGS: [number, number, number, number][] = [
    [8, 8, 26, 20], [40, 8, 20, 34], [8, 34, 52, 16], [84, 8, 40, 22], [130, 8, 36, 40], [84, 36, 40, 14],
    [190, 8, 50, 18], [190, 32, 24, 18], [222, 32, 18, 18], [264, 8, 30, 42],
    [84, 72, 38, 30], [128, 72, 38, 26], [84, 110, 82, 30], [264, 72, 30, 30], [264, 110, 30, 30],
    [8, 166, 52, 38], [8, 212, 52, 40], [84, 166, 34, 86], [124, 166, 42, 40], [124, 212, 42, 40],
    [190, 166, 50, 26], [190, 198, 24, 54], [220, 198, 20, 54], [264, 166, 30, 86],
    [8, 276, 52, 56], [84, 276, 82, 26], [84, 308, 82, 26], [190, 276, 50, 56], [264, 276, 30, 56],
];
const TREES: [number, number][] = [[200, 82], [222, 96], [208, 120], [234, 126], [196, 106]];

function MapView() {
    return (
        <svg viewBox="0 0 300 340" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
            <rect width="300" height="340" fill="#EEE8DD" />
            {/* Lake and park */}
            <path d="M0 70 H60 V140 C40 150 18 132 0 140 Z" fill="#BFDDF2" />
            <rect x="188" y="70" width="54" height="70" rx="6" fill="#CFE8C9" />
            {TREES.map(([x, y]) => (
                <circle key={`${x}-${y}`} cx={x} cy={y} r="7" fill="#A6D49B" />
            ))}
            {BUILDINGS.map(([x, y, w, h]) => (
                <rect key={`${x}-${y}`} x={x} y={y} width={w} height={h} rx="3" fill="#E2DACB" stroke="#D6CCBA" strokeWidth="1" />
            ))}
            {/* Streets: a main road and side streets */}
            {STREETS_H.map((y) => (
                <rect key={y} x="0" y={y} width="300" height={y === 150 ? 14 : 9} fill="#FFFFFF" />
            ))}
            {STREETS_V.map((x) => (
                <rect key={x} x={x} y="0" width={x === 178 ? 12 : 9} height="340" fill="#FFFFFF" />
            ))}
            <rect x="0" y="155" width="300" height="2" fill="#F4C26B" />
            {/* Route from the worker (bottom left) to the customer's home, with a white casing */}
            <path d="M74 320 V266 H184 V154 H256 V96" fill="none" stroke="#FFFFFF" strokeWidth="9" strokeLinecap="round" strokeLinejoin="round" />
            <path className={s.route} d="M74 320 V266 H184 V154 H256 V96" pathLength={100} fill="none" stroke="var(--km-instant)" strokeWidth="5" strokeLinecap="round" strokeLinejoin="round" />
            {/* Home pin, with a ping while the booking looks for a worker */}
            <g transform="translate(256 96)">
                <circle className={s.ping} r="34" fill="var(--km-instant)" />
                <ellipse cx="0" cy="1" rx="6" ry="2.5" fill="#000000" opacity="0.18" />
                <path d="M0 0 C-4 -10 -17 -17 -17 -31 A17 17 0 0 1 17 -31 C17 -17 4 -10 0 0 Z" fill="var(--km-instant)" stroke="#FFFFFF" strokeWidth="2" />
                <path d="M-7 -29 L0 -36 L7 -29 V-22 H-7 Z" fill="#FFFFFF" />
            </g>
            {/* Worker on a scooter */}
            <g transform="translate(74 300)">
                <circle r="16" fill="#0B5ED7" stroke="#FFFFFF" strokeWidth="3" />
                <circle cx="-6" cy="5" r="3" fill="#FFFFFF" />
                <circle cx="6" cy="5" r="3" fill="#FFFFFF" />
                <path d="M-6 5 L-2 -2 H4 L6 5" fill="none" stroke="#FFFFFF" strokeWidth="2" strokeLinejoin="round" />
                <circle cx="0" cy="-7" r="3" fill="#FFFFFF" />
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
