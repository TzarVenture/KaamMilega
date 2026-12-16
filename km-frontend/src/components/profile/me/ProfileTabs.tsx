'use client';

import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslations } from 'next-intl';

/**
 * On phones and tablets the profile is split into three tabs, so nothing sits many screens down.
 * From the lg size up there is room for two columns: the tabs go and every section shows.
 */
export const PROFILE_TABS = ['overview', 'details', 'network'] as const;
export type ProfileTab = (typeof PROFILE_TABS)[number];

/** Sections other pages link to (/profile#skills), and the tab each is in */
const TAB_OF: Record<string, ProfileTab> = {
    'jobs-for-you': 'overview', analytics: 'overview',
    about: 'details', experience: 'details', education: 'details', skills: 'details', certifications: 'details', projects: 'details',
};

/** The site's top bar (top-16), and the space between cards (gap-5), in px */
const NAV_HEIGHT = 64;
const GAP = 20;

const linked = () => (typeof window === 'undefined' ? '' : window.location.hash.slice(1));

/** The open tab. A link to a section opens its tab, and goes to the section once the profile is there (ready). */
export function useProfileTab(ready: boolean) {
    const [tab, setTab] = useState<ProfileTab>(() => TAB_OF[linked()] || 'overview');

    useEffect(() => {
        if (!ready) return;
        let timer: ReturnType<typeof setTimeout>;
        const go = () => {
            const id = linked();
            if (!TAB_OF[id]) return;
            setTab(TAB_OF[id]);
            // After the tab has been drawn
            timer = setTimeout(() => document.getElementById(id)?.scrollIntoView({ block: 'start' }), 100);
        };
        go();
        window.addEventListener('hashchange', go);
        return () => {
            clearTimeout(timer);
            window.removeEventListener('hashchange', go);
        };
    }, [ready]);

    return [tab, setTab] as const;
}

export function ProfileTabBar({ tab, onChange }: { tab: ProfileTab; onChange: (tab: ProfileTab) => void }) {
    const t = useTranslations('myProfile.tabs');
    const bar = useRef<HTMLElement>(null);

    const choose = (next: ProfileTab) => {
        onChange(next);
        // Already scrolled down a long tab: start the next one from its top
        const above = bar.current?.previousElementSibling?.getBoundingClientRect().bottom;
        if (above !== undefined && above < NAV_HEIGHT) window.scrollTo({ top: window.scrollY + above + GAP - NAV_HEIGHT });
    };

    return (
        <nav ref={bar} aria-label={t('label')} className="sticky top-16 z-20 -mx-4 border-b border-km-border bg-km-surface px-4 lg:hidden">
            <ul className="grid grid-cols-3">
                {PROFILE_TABS.map((key) => (
                    <li key={key}>
                        <button
                            type="button"
                            aria-current={tab === key ? 'true' : undefined}
                            onClick={() => choose(key)}
                            className={`-mb-px flex h-12 w-full cursor-pointer items-center justify-center border-b-2 px-1 text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-km-link ${
                                tab === key ? 'border-km-link text-km-link' : 'border-transparent text-km-text-secondary hover:text-km-heading'
                            }`}
                        >
                            {t(key)}
                        </button>
                    </li>
                ))}
            </ul>
        </nav>
    );
}

/** One section of the profile. `order` is its place in the tab on a phone (a full Tailwind class). */
export function InTab({ name, tab, order = 'max-lg:order-1', children }: { name: ProfileTab; tab: ProfileTab; order?: string; children: ReactNode }) {
    return <div className={`min-w-0 space-y-5 empty:hidden ${order} ${name === tab ? '' : 'max-lg:hidden'}`}>{children}</div>;
}
