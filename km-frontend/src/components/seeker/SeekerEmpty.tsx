import Link from 'next/link';

/** Navy-band buttons, matching the recruiter heroes */
export const HERO_BTN_ACCENT = 'btn-accent inline-flex h-11 items-center justify-center gap-2 px-5 text-sm font-semibold';
export const HERO_BTN_OUTLINE =
    'inline-flex h-11 items-center justify-center gap-2 rounded-xl border border-[#3B4F86] px-5 text-sm font-semibold text-white transition-colors hover:bg-[#0B1F52]';

interface Props {
    art: string;
    title: string;
    text?: string;
    action?: { href: string; label: string };
}

/** Empty, signed-out and "nothing here yet" states for the job seeker pages: art, one line, one action */
export default function SeekerEmpty({ art, title, text, action }: Props) {
    return (
        <div className="flex flex-col items-center rounded-2xl border border-km-border bg-km-surface-card px-6 pb-8 pt-6 text-center">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={art} alt="" className="h-auto w-full max-w-[260px] select-none" />
            <h2 className="mt-4 text-lg font-semibold text-km-heading">{title}</h2>
            {text && <p className="mt-1 max-w-sm text-sm text-km-text-secondary">{text}</p>}
            {action && (
                <Link href={action.href} className="btn-accent mt-5 inline-flex h-11 items-center px-6 text-sm font-semibold">
                    {action.label}
                </Link>
            )}
        </div>
    );
}
