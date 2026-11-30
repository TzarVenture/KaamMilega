'use client';

import { useTranslations } from 'next-intl';
import { CaretRightIcon, PlusIcon } from '@phosphor-icons/react';
import { CRITERION_META, criterionGain, PROFILE_LEVELS, type ProfileCompletion, type ProfileModalKey } from '@/lib/profileStrength';
import { stepsToNextLevel } from './ProgressPanel';

const NEXT_STEPS = 3;

/**
 * Short card under the header: the score as a bar with the level marks, the next level, and the three
 * biggest gains as one-tap actions. The full list opens in the progress panel. Gone once complete.
 */
export default function ProfileStrength({ completion, onOpenPanel, onAdd }: { completion: ProfileCompletion; onOpenPanel: () => void; onAdd: (key: ProfileModalKey) => void }) {
    const t = useTranslations('myProfile.progress');
    const tp = useTranslations('profileProgress');
    const tc = useTranslations('profileCriteria');
    const { score } = completion;
    if (score >= 100) return null;

    const { next, steps } = stepsToNextLevel(completion);
    const quick = completion.criteria
        .filter((c) => !c.completed && CRITERION_META[c.id]?.modalKey)
        .sort((a, b) => criterionGain(b) - criterionGain(a))
        .slice(0, NEXT_STEPS);

    return (
        <section aria-labelledby="strength-title" className="rounded-2xl border border-km-border bg-km-surface-card p-5 sm:p-6">
            <div className="flex items-start justify-between gap-4">
                <div className="min-w-0">
                    <h2 id="strength-title" className="text-lg font-semibold text-km-heading">{t('title')}</h2>
                    {next && <p className="mt-0.5 text-sm text-km-text-secondary">{t('toNext', { count: steps, level: tp(`${next.key}.title`) })}</p>}
                </div>
                <button
                    type="button"
                    onClick={onOpenPanel}
                    className="group flex shrink-0 cursor-pointer items-center gap-1 rounded-lg text-right"
                    aria-label={t('ring', { score, tier: t(`tier.${Math.max(0, Math.min(3, completion.tier))}`) })}
                >
                    <span className="text-2xl font-bold leading-none text-km-heading group-hover:text-km-link">{score}%</span>
                    <CaretRightIcon size={16} weight="bold" className="text-km-text-secondary group-hover:text-km-link" aria-hidden="true" />
                </button>
            </div>

            {/* Bar with the level marks */}
            <div className="mt-4">
                <div className="relative h-2 overflow-hidden rounded-full bg-[#E3E9F1] dark:bg-[#293147]" role="progressbar" aria-valuenow={score} aria-valuemin={0} aria-valuemax={100} aria-label={t('title')}>
                    <div className="h-full rounded-full bg-[#FF6B00] transition-[width] duration-700 ease-out motion-reduce:transition-none" style={{ width: `${Math.max(3, score)}%` }} />
                    {PROFILE_LEVELS.filter((l) => l.score < 100).map((l) => (
                        <span key={l.key} className="absolute inset-y-0 w-0.5 bg-km-surface-card" style={{ left: `${l.score}%` }} aria-hidden="true" />
                    ))}
                </div>
                <div className="relative mt-1.5 h-4 text-xs text-km-text-secondary" aria-hidden="true">
                    {PROFILE_LEVELS.map((l) => (
                        <span
                            key={l.key}
                            className={`absolute whitespace-nowrap ${l.score === 100 ? 'right-0' : '-translate-x-1/2'} ${score >= l.score ? 'font-semibold text-km-heading' : ''}`}
                            style={l.score === 100 ? undefined : { left: `${l.score}%` }}
                        >
                            {l.score === 100 ? t('tier.3') : tp(`${l.key}.title`)}
                        </span>
                    ))}
                </div>
            </div>

            {/* Biggest gains first */}
            {quick.length > 0 && (
                <div className="mt-4 flex flex-wrap items-center gap-2">
                    {quick.map((c) => (
                        <button
                            key={c.id}
                            type="button"
                            onClick={() => onAdd(CRITERION_META[c.id].modalKey as ProfileModalKey)}
                            className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-km-border px-3 text-xs font-medium text-km-heading hover:border-km-link hover:text-km-link"
                        >
                            <PlusIcon size={12} weight="bold" aria-hidden="true" />
                            {tc(`${c.id}.title`)}
                            <span className="font-semibold text-emerald-700 dark:text-emerald-400">+{criterionGain(c)}%</span>
                        </button>
                    ))}
                    <button type="button" onClick={onOpenPanel} className="cursor-pointer px-1 text-xs font-semibold text-km-link hover:underline">
                        {t('seeAll')}
                    </button>
                </div>
            )}
        </section>
    );
}
