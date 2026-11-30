'use client';

import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { CheckCircleIcon, CircleDashedIcon, CircleIcon, LockSimpleIcon } from '@phosphor-icons/react';
import FeedDialog from '@/components/feed/FeedDialog';
import { CRITERION_META, criterionGain, PROFILE_LEVELS, type ProfileCompletion, type ProfileModalKey } from '@/lib/profileStrength';
import type { ExpertStatus } from '@/lib/useExpertStatus';
import ProgressRing from './ProgressRing';

/** Fewest items (largest first) that lift the score to the next level */
export function stepsToNextLevel(c: ProfileCompletion) {
    const next = PROFILE_LEVELS.find((l) => c.score < l.score);
    if (!next) return { next: null, steps: 0 };
    const pending = c.criteria.filter((x) => !x.completed && CRITERION_META[x.id]).sort((a, b) => criterionGain(b) - criterionGain(a));
    let projected = c.score;
    let steps = 0;
    for (const x of pending) {
        if (projected >= next.score) break;
        projected += criterionGain(x);
        steps += 1;
    }
    return { next, steps };
}

interface Props {
    open: boolean;
    onClose: () => void;
    completion: ProfileCompletion;
    expertStatus: ExpertStatus | null;
    onAdd: (key: ProfileModalKey) => void;
}

/** Everything about the profile score: levels and what they unlock, what is left (with the points), what is done */
export default function ProgressPanel({ open, onClose, completion, expertStatus, onAdd }: Props) {
    const t = useTranslations('myProfile.progress');
    const tp = useTranslations('profileProgress');
    const tc = useTranslations('profileCriteria');
    const { score } = completion;
    const known = completion.criteria.filter((c) => CRITERION_META[c.id]);
    const pending = known.filter((c) => !c.completed).sort((a, b) => criterionGain(b) - criterionGain(a));
    const done = known.filter((c) => c.completed);
    const { next, steps } = stepsToNextLevel(completion);
    const isExpert = expertStatus === 'approved';

    return (
        <FeedDialog open={open} onClose={onClose} title={t('panelTitle')}>
            <div className="space-y-6 px-5 py-5 sm:px-6">
                {/* Score */}
                <div className="flex items-center gap-4">
                    <ProgressRing score={score} size={72} stroke={6} />
                    <div className="min-w-0">
                        <p className="text-base font-semibold text-km-heading">{t(`tier.${Math.max(0, Math.min(3, completion.tier))}`)}</p>
                        <p className="mt-0.5 text-sm text-km-text-secondary">
                            {next ? t('toNext', { count: steps, level: tp(`${next.key}.title`) }) : t('complete')}
                        </p>
                    </div>
                </div>

                {/* Levels */}
                <section aria-labelledby="levels-title">
                    <h3 id="levels-title" className="text-sm font-semibold text-km-heading">{t('levels')}</h3>
                    <ol className="mt-2 divide-y divide-km-border rounded-xl border border-km-border">
                        {PROFILE_LEVELS.map((l) => {
                            const reached = score >= l.score;
                            return (
                                <li key={l.key} className="flex items-start gap-3 px-4 py-3">
                                    {reached ? (
                                        <CheckCircleIcon size={20} weight="fill" className="mt-0.5 shrink-0 text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
                                    ) : (
                                        <LockSimpleIcon size={20} className="mt-0.5 shrink-0 text-km-text-secondary" aria-hidden="true" />
                                    )}
                                    <div className="min-w-0 flex-1">
                                        <p className="flex flex-wrap items-baseline justify-between gap-x-2 text-sm font-semibold text-km-heading">
                                            <span>{tp(`${l.key}.title`)} · {l.score}%</span>
                                            <span className={`text-xs font-medium ${reached ? 'text-emerald-700 dark:text-emerald-400' : 'text-km-text-secondary'}`}>
                                                {reached ? t('unlocked') : t('needed', { n: l.score - score })}
                                            </span>
                                        </p>
                                        <p className="mt-0.5 text-[13px] leading-relaxed text-km-text-secondary">{tp(`${l.key}.text`)}</p>
                                        {l.key === 'expert' && reached && (
                                            isExpert ? (
                                                <p className="mt-1 text-[13px] font-semibold text-emerald-700 dark:text-emerald-400">{t('youAreExpert')}</p>
                                            ) : completion.expert_eligible && expertStatus !== 'pending' ? (
                                                <Link href="/expert/apply" className="mt-1 inline-block text-[13px] font-semibold text-km-link hover:underline">{t('applyExpert')}</Link>
                                            ) : null
                                        )}
                                    </div>
                                </li>
                            );
                        })}
                    </ol>
                </section>

                {/* What is left */}
                {pending.length > 0 && (
                    <section aria-labelledby="left-title">
                        <h3 id="left-title" className="text-sm font-semibold text-km-heading">{t('left')}</h3>
                        <ul className="mt-2 divide-y divide-km-border rounded-xl border border-km-border">
                            {pending.map((c) => {
                                const meta = CRITERION_META[c.id];
                                const partial = c.earned > 0;
                                return (
                                    <li key={c.id} className="flex items-center gap-3 px-4 py-3">
                                        {partial ? (
                                            <CircleDashedIcon size={20} weight="bold" className="shrink-0 text-[#FF6B00]" aria-hidden="true" />
                                        ) : (
                                            <CircleIcon size={20} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
                                        )}
                                        <div className="min-w-0 flex-1">
                                            <p className="text-sm font-medium text-km-heading">{tc(`${c.id}.title`)}</p>
                                            <p className="text-[13px] text-km-text-secondary">{tc(`${c.id}.hint`)}</p>
                                        </div>
                                        <span className="shrink-0 text-xs font-semibold text-emerald-700 dark:text-emerald-400">+{criterionGain(c)}%</span>
                                        {meta.modalKey && (
                                            <button
                                                type="button"
                                                onClick={() => onAdd(meta.modalKey as ProfileModalKey)}
                                                className="h-9 shrink-0 cursor-pointer rounded-lg border border-km-border px-3 text-xs font-semibold text-km-heading hover:bg-km-surface"
                                            >
                                                {partial ? t('finish') : t('add')}
                                            </button>
                                        )}
                                    </li>
                                );
                            })}
                        </ul>
                    </section>
                )}

                {/* Done */}
                {done.length > 0 && (
                    <section aria-labelledby="done-title">
                        <h3 id="done-title" className="text-sm font-semibold text-km-heading">{t('done')}</h3>
                        <ul className="mt-2 flex flex-wrap gap-2">
                            {done.map((c) => (
                                <li key={c.id} className="inline-flex items-center gap-1.5 rounded-lg bg-km-surface px-2.5 py-1.5 text-xs font-medium text-km-heading">
                                    <CheckCircleIcon size={14} weight="fill" className="text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
                                    {tc(`${c.id}.title`)}
                                </li>
                            ))}
                        </ul>
                    </section>
                )}
            </div>
        </FeedDialog>
    );
}
