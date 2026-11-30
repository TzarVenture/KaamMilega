'use client';

/** Circular progress for the profile score. Navy track fill, orange once complete. */
export default function ProgressRing({ score, size = 56, stroke = 5 }: { score: number; size?: number; stroke?: number }) {
    const r = (size - stroke) / 2;
    const c = 2 * Math.PI * r;
    const value = Math.max(0, Math.min(100, score));
    const done = value >= 100;
    return (
        <span className="relative inline-flex shrink-0 items-center justify-center" style={{ width: size, height: size }} aria-hidden="true">
            <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="-rotate-90">
                <circle cx={size / 2} cy={size / 2} r={r} fill="none" strokeWidth={stroke} className="stroke-[#E3E9F1] dark:stroke-[#293147]" />
                <circle
                    cx={size / 2}
                    cy={size / 2}
                    r={r}
                    fill="none"
                    strokeWidth={stroke}
                    strokeLinecap="round"
                    strokeDasharray={c}
                    strokeDashoffset={c * (1 - value / 100)}
                    className={`transition-[stroke-dashoffset] duration-700 ease-out motion-reduce:transition-none ${done ? 'stroke-emerald-600 dark:stroke-emerald-400' : 'stroke-[#FF6B00]'}`}
                />
            </svg>
            <span className="absolute text-sm font-semibold text-km-heading" style={{ fontSize: size < 52 ? 12 : 14 }}>
                {value}%
            </span>
        </span>
    );
}
