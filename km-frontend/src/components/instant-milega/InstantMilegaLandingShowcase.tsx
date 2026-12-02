import React from 'react';
import Link from 'next/link';
import { useTranslations } from 'next-intl';
import {
    CaretDownIcon,
    ChatsCircleIcon,
    CheckCircleIcon,
    ClockIcon,
    MapTrifoldIcon,
    PasswordIcon,
    PhoneCallIcon,
    ShieldCheckIcon,
    StarIcon,
    WalletIcon,
} from '@phosphor-icons/react/dist/ssr';
import type { Icon } from '@phosphor-icons/react';
import { AppNotifyForm, AppQrCode, StoreBadges, type AppInterest } from '@/components/km/AppDownload';
import { anekFamily } from '@/app/(common)/instant-milega/fonts';
import { WorkAlertArt } from './InstantMilegaArt';
import BookingPhone from './BookingPhone';
import PlayWhenVisible from './PlayWhenVisible';
import { SERVICE_ART } from './ServiceArt';

// InstantMilega runs in the KaamMilega mobile app only (it needs live location and tracking). This
// page says what it is, what it costs and how it works, and gets people to the app: "Coming soon"
// + notify-me until the store links are set (config/appLinks.ts), then store badges and a QR code.
//
// Layout: one 1200px container and one heading pattern (SectionHead) for every section, so all
// headings start on the same line. The hero speaks to whoever arrived (?mode=work from the worker
// links, hirers otherwise) and links to the other side's section.
// Words: hirers see "booking", workers see "kaam"; never "gig". Text is in
// messages/<locale>.json under "instantMilega".

// Hourly rates in rupees. Keep in step with app.instant_services (migration 20261202000002).
const RATES = {
    house_cleaning: 149,
    dishwashing: 119,
    laundry_ironing: 129,
    kitchen_prep: 169,
} as const;
type Service = keyof typeof RATES;
const SERVICES: Service[] = ['house_cleaning', 'dishwashing', 'laundry_ironing', 'kitchen_prep'];
const LOWEST = Math.min(...Object.values(RATES));
const HIGHEST = Math.max(...Object.values(RATES));

// Card panel tints: soft, one per service, so the four illustrations read as a set
const TINTS: Record<Service, string> = {
    house_cleaning: 'bg-sky-50',
    dishwashing: 'bg-emerald-50',
    laundry_ironing: 'bg-violet-50',
    kitchen_prep: 'bg-amber-50',
};

const HERO_TRUST: [string, Icon][] = [
    ['verified', ShieldCheckIcon],
    ['codes', PasswordIcon],
    ['payAfter', WalletIcon],
];

const HIRE_STEPS = ['book', 'accept', 'start', 'finish'] as const;
const WORK_STEPS = ['verify', 'pass', 'free', 'paid'] as const;

const SAFETY: [string, Icon][] = [
    ['verified', ShieldCheckIcon],
    ['codes', PasswordIcon],
    ['map', MapTrifoldIcon],
    ['call', PhoneCallIcon],
    ['rating', StarIcon],
    ['support', ChatsCircleIcon],
];

const PASS_POINTS = ['limit', 'covers', 'lapse', 'refund'] as const;
const FAQ = ['whyApp', 'launch', 'cost', 'pay', 'noAccept', 'cancel', 'parts', 'oneAccount'] as const;

const container = 'max-w-[1200px] mx-auto w-full px-4 sm:px-6 lg:px-8';
const section = 'py-16 sm:py-24';

function SectionHead({ id, title, text, onDark = false }: { id: string; title: string; text?: string; onDark?: boolean }) {
    return (
        <div className="max-w-2xl">
            <h2 id={id} className={`text-[2rem] sm:text-[2.5rem] font-bold tracking-tight leading-[1.1] ${onDark ? 'text-white' : 'text-km-heading'}`}>
                {title}
            </h2>
            {text && <p className={`mt-3 text-lg leading-relaxed ${onDark ? 'text-white/75' : 'text-km-text-secondary'}`}>{text}</p>}
        </div>
    );
}

/** Hero photo: the worker on a navy panel, with two app cards that show what happens next */
function HeroVisual() {
    const t = useTranslations('instantMilega');
    return (
        <div className="relative mx-auto w-full max-w-[520px] aspect-[5/6]">
            <div className="absolute inset-x-0 bottom-0 top-[14%] rounded-[36px] bg-[#FF6B00]" aria-hidden="true" />
            <img
                src="/asset/hero/instantMilega-hero-person.png"
                alt={t('hero.photoAlt')}
                className="absolute bottom-0 left-1/2 -translate-x-1/2 h-full w-auto max-w-none object-contain object-bottom"
            />
            {/* Floating app cards (light islands so they read as the app in both themes) */}
            <div className="km-on-light absolute left-0 sm:-left-16 lg:-left-20 bottom-[24%] w-[220px] rounded-2xl bg-white p-4 shadow-[0_18px_40px_-18px_rgba(7,26,77,0.45)]">
                <p className="flex items-center gap-1.5 text-xs font-semibold text-emerald-700">
                    <CheckCircleIcon size={16} weight="fill" aria-hidden="true" />
                    {t('phone.accepted')}
                </p>
                <p className="mt-1 text-xl font-bold text-[#071A4D]">{t('phone.arriving')}</p>
                <p className="mt-0.5 flex items-center gap-1 text-sm text-km-text-secondary">
                    <StarIcon size={14} weight="fill" className="text-amber-500" aria-hidden="true" />
                    {t('phone.worker')}, {t('phone.workerMeta')}
                </p>
            </div>
            <div className="km-on-light absolute right-0 sm:-right-4 bottom-[6%] rounded-2xl bg-white p-4 shadow-[0_18px_40px_-18px_rgba(7,26,77,0.45)]">
                <p className="text-xs font-medium text-km-text-secondary">{t('phone.startCode')}</p>
                <p className="mt-1.5 flex gap-1.5" aria-label="4821">
                    {['4', '8', '2', '1'].map((d, i) => (
                        <span key={i} className="grid place-items-center w-9 h-11 rounded-lg border border-km-border text-lg font-bold text-[#071A4D] tabular-nums">
                            {d}
                        </span>
                    ))}
                </p>
            </div>
        </div>
    );
}

/** Numbered steps, stacked with a connecting line. The content is a real sequence. */
function Steps({ ns, keys, onDark = false }: { ns: string; keys: readonly string[]; onDark?: boolean }) {
    const t = useTranslations(ns);
    return (
        <ol className="space-y-8">
            {keys.map((key, i) => (
                <li key={key} className="relative flex gap-5">
                    {i < keys.length - 1 && (
                        <span aria-hidden="true" className={`absolute left-5 top-12 -bottom-6 w-px ${onDark ? 'bg-white/20' : 'bg-km-border'}`} />
                    )}
                    <span
                        className={`relative grid place-items-center w-10 h-10 shrink-0 rounded-full text-base font-bold tabular-nums ${
                            onDark ? 'bg-white text-[#071A4D]' : 'bg-[#071A4D] text-white dark:bg-white dark:text-[#071A4D]'
                        }`}
                    >
                        {i + 1}
                    </span>
                    <div className="pt-1.5">
                        <h3 className={`text-xl font-semibold ${onDark ? 'text-white' : 'text-km-text-primary'}`}>{t(`${key}.title`)}</h3>
                        <p className={`mt-1 text-base leading-relaxed ${onDark ? 'text-white/75' : 'text-km-text-secondary'}`}>{t(`${key}.text`)}</p>
                    </div>
                </li>
            ))}
        </ol>
    );
}

interface Props {
    initialMode: AppInterest;
    /** Trade from the home page search (?role=Electrician), kept with a "work" sign-up */
    trade?: string;
}

export default function InstantMilegaLandingShowcase({ initialMode, trade }: Props) {
    const t = useTranslations('instantMilega');
    const isHire = initialMode === 'hire';

    return (
        <div className="flex flex-col bg-km-surface-card antialiased" style={{ fontFamily: anekFamily }}>
            {/* ─── Hero ─── */}
            <section className="border-b border-km-border-subtle">
                <div className={`${container} grid grid-cols-1 lg:grid-cols-12 gap-12 lg:gap-10 items-center pt-10 pb-16 sm:pt-16 sm:pb-20`}>
                    <div className="lg:col-span-6">
                        <img src="/instantMilega-logo.png" alt="InstantMilega" className="h-8 w-auto dark:hidden" />
                        <div className="hidden dark:flex items-end gap-2">
                            <img src="/instantMilega-logo-icon.png" alt="" className="h-7 w-auto" />
                            <img src="/instantMilega-logo-text.png" alt="InstantMilega" className="h-5 w-auto mb-0.5" />
                        </div>

                        <h1 className="mt-8 text-[2.75rem] sm:text-[3.75rem] font-bold text-km-heading tracking-tight leading-[1.02]">
                            {t(isHire ? 'hero.titleHire' : 'hero.titleWork')}
                        </h1>
                        <p className="mt-5 max-w-[34rem] text-lg sm:text-xl text-km-text-secondary leading-relaxed">
                            {t(isHire ? 'hero.textHire' : 'hero.textWork')}
                        </p>

                        <p className="mt-6 flex flex-wrap items-baseline gap-x-2 text-km-text-primary">
                            <span className="text-base">{t(isHire ? 'hero.from' : 'hero.earn')}</span>
                            <span className="text-3xl font-bold text-km-heading tabular-nums">
                                {isHire ? `₹${LOWEST}` : `₹${LOWEST}–${HIGHEST}`}
                            </span>
                            <span className="text-base">{t('hero.perHour')}</span>
                        </p>

                        <div className="mt-8">
                            <AppNotifyForm interest={initialMode} trade={isHire ? undefined : trade} id="hero-notify-mobile" />
                        </div>
                        <div className="mt-4 flex flex-wrap items-center gap-4">
                            <StoreBadges />
                            <AppQrCode />
                        </div>

                        <ul className="mt-10 grid grid-cols-1 sm:grid-cols-3 gap-4 border-t border-km-border-subtle pt-6">
                            {HERO_TRUST.map(([key, Icon]) => (
                                <li key={key} className="flex items-center gap-2.5 text-sm font-medium text-km-text-primary">
                                    <Icon size={22} weight="duotone" className="text-emerald-600 shrink-0" aria-hidden="true" />
                                    {t(`hero.trust.${key}`)}
                                </li>
                            ))}
                        </ul>
                    </div>
                    <div className="lg:col-span-6">
                        <HeroVisual />
                    </div>
                </div>
            </section>

            {/* ─── Services and prices ─── */}
            <section id="book" aria-labelledby="rates-title" className={`bg-km-surface ${section} scroll-mt-24`}>
                <div className={container}>
                    <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-4">
                        <SectionHead id="rates-title" title={t('rates.title')} text={t('rates.text')} />
                        <a
                            href={isHire ? '#kaam' : '#how-title'}
                            className="shrink-0 text-base font-semibold text-km-link hover:underline underline-offset-4 rounded focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-km-link"
                        >
                            {t(isHire ? 'hero.toWork' : 'hero.toHire')}
                        </a>
                    </div>
                    <ul className="mt-10 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-5">
                        {SERVICES.map((key) => {
                            const Art = SERVICE_ART[key];
                            return (
                                <li key={key} className="flex flex-row sm:flex-col rounded-3xl bg-km-surface-card border border-km-border overflow-hidden">
                                    <div className={`km-on-light ${TINTS[key]} w-32 shrink-0 sm:w-auto aspect-square sm:aspect-[4/3] p-3 sm:p-6`}>
                                        <Art />
                                    </div>
                                    <div className="flex flex-1 min-w-0 flex-col p-4 sm:p-5">
                                        <h3 className="text-xl font-semibold text-km-text-primary">{t(`rates.services.${key}.name`)}</h3>
                                        <p className="mt-1 text-sm text-km-text-secondary leading-relaxed">{t(`rates.services.${key}.text`)}</p>
                                        <div className="mt-auto pt-3 sm:pt-4 border-t border-km-border-subtle">
                                            <p className="text-2xl font-bold text-km-heading tabular-nums">
                                                ₹{RATES[key]}
                                                <span className="text-sm font-medium text-km-text-secondary">{t('rates.perHour')}</span>
                                            </p>
                                            <p className="mt-1 flex items-center gap-1 text-xs font-medium text-km-text-secondary">
                                                <ClockIcon size={14} aria-hidden="true" />
                                                {t('rates.minimum')}
                                            </p>
                                        </div>
                                    </div>
                                </li>
                            );
                        })}
                    </ul>
                    <div className="mt-8 flex flex-col md:flex-row md:items-center gap-x-8 gap-y-2 text-sm text-km-text-secondary">
                        <p>{t('rates.billing')}</p>
                        <p>{t('rates.example')}</p>
                        <p className="font-medium text-km-text-primary">{t('rates.noFee')}</p>
                    </div>
                </div>
            </section>

            {/* ─── How a booking works ─── */}
            <section aria-labelledby="how-title" className={section}>
                <div className={`${container} grid grid-cols-1 lg:grid-cols-12 gap-12 lg:gap-10 items-center`}>
                    <div className="lg:col-span-6 lg:order-2">
                        <SectionHead id="how-title" title={t('how.title')} text={t('how.text')} />
                        <div className="mt-10">
                            <Steps ns="instantMilega.how.steps" keys={HIRE_STEPS} />
                        </div>
                    </div>
                    <PlayWhenVisible className="lg:col-span-6 lg:order-1 flex justify-center">
                        <BookingPhone mode="hire" />
                    </PlayWhenVisible>
                </div>
            </section>

            {/* ─── Safety ─── */}
            <section aria-labelledby="safety-title" className={`bg-km-surface ${section}`}>
                <div className={container}>
                    <SectionHead id="safety-title" title={t('safety.title')} />
                    <ul className="mt-10 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-x-10 gap-y-10">
                        {SAFETY.map(([key, Icon]) => (
                            <li key={key}>
                                <span className="grid place-items-center w-12 h-12 rounded-2xl bg-km-surface-card border border-km-border">
                                    <Icon size={26} weight="duotone" className="text-km-instant-text" aria-hidden="true" />
                                </span>
                                <h3 className="mt-4 text-lg font-semibold text-km-text-primary">{t(`safety.${key}.title`)}</h3>
                                <p className="mt-1 text-base text-km-text-secondary leading-relaxed">{t(`safety.${key}.text`)}</p>
                            </li>
                        ))}
                    </ul>
                </div>
            </section>

            {/* ─── For workers ─── */}
            <section id="kaam" aria-labelledby="kaam-title" className={`${section} scroll-mt-24`}>
                <div className={container}>
                    <div className="rounded-[36px] bg-[#071A4D] text-white px-5 py-12 sm:p-12 lg:p-16">
                        <div className="grid grid-cols-1 lg:grid-cols-12 gap-12 lg:gap-10">
                            <div className="lg:col-span-6">
                                <p lang="hi" className="text-5xl sm:text-6xl font-bold tracking-tight leading-none text-[#FF8A33]">काम चाहिए?</p>
                                <div className="mt-6">
                                    <SectionHead id="kaam-title" title={t('kaam.title')} text={t('kaam.text')} onDark />
                                </div>
                                <div className="mt-10">
                                    <Steps ns="instantMilega.kaam.steps" keys={WORK_STEPS} onDark />
                                </div>
                            </div>
                            <div className="lg:col-span-6 flex flex-col gap-8">
                                <div className="km-on-light">
                                    <WorkAlertArt />
                                </div>
                                <div className="rounded-3xl border border-white/15 p-6">
                                    <h3 className="flex items-baseline gap-3 text-xl font-bold">
                                        <span className="text-3xl tabular-nums">₹99</span>
                                        {t('kaam.passTitle')}
                                    </h3>
                                    <ul className="mt-4 space-y-2.5">
                                        {PASS_POINTS.map((key) => (
                                            <li key={key} className="flex items-start gap-2.5 text-base text-white/85">
                                                <CheckCircleIcon size={20} weight="fill" className="text-emerald-400 shrink-0 mt-0.5" aria-hidden="true" />
                                                <span>{t(`kaam.pass.${key}`)}</span>
                                            </li>
                                        ))}
                                    </ul>
                                </div>
                                <AppNotifyForm interest="work" trade={trade} tone="onDark" id="kaam-notify-mobile" />
                            </div>
                        </div>
                    </div>
                </div>
            </section>

            {/* ─── Questions ─── */}
            <section aria-labelledby="faq-title" className={`${section} pt-0 sm:pt-0`}>
                <div className={`${container} grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-10`}>
                    <div className="lg:col-span-4">
                        <SectionHead id="faq-title" title={t('faq.title')} />
                    </div>
                    <div className="lg:col-span-8 divide-y divide-km-border border-y border-km-border">
                        {FAQ.map((key) => (
                            <details key={key} className="group">
                                <summary className="flex items-center justify-between gap-4 py-5 cursor-pointer list-none text-lg font-semibold text-km-text-primary rounded focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-km-link [&::-webkit-details-marker]:hidden">
                                    {t(`faq.${key}.q`)}
                                    <CaretDownIcon size={20} className="shrink-0 text-km-text-secondary transition-transform duration-200 group-open:rotate-180 motion-reduce:transition-none" aria-hidden="true" />
                                </summary>
                                <p className="pb-5 -mt-1 max-w-[70ch] text-base text-km-text-secondary leading-relaxed">
                                    {t.rich(`faq.${key}.a`, {
                                        link: (chunks) => (
                                            <Link href="/jobs" className="font-medium text-km-link hover:underline">
                                                {chunks}
                                            </Link>
                                        ),
                                    })}
                                </p>
                            </details>
                        ))}
                    </div>
                </div>
            </section>

            {/* ─── Closing ─── */}
            <section className="bg-km-surface border-t border-km-border-subtle py-16 sm:py-20">
                <div className={`${container} grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-10 items-center`}>
                    <div className="lg:col-span-6">
                        <SectionHead id="closing-title" title={t('closing.title')} text={t('closing.text')} />
                        <div className="mt-6 flex flex-wrap items-center gap-4">
                            <StoreBadges />
                            <AppQrCode />
                        </div>
                    </div>
                    <div className="lg:col-span-6 lg:flex lg:justify-end">
                        <AppNotifyForm interest={initialMode} trade={isHire ? undefined : trade} id="closing-notify-mobile" />
                    </div>
                </div>
            </section>
        </div>
    );
}
