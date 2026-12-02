import React from 'react';

// Flat illustrations for the four Instant Milega services, drawn in one style: navy line work,
// one orange accent, white fills, on the card's tinted panel. Decorative (aria-hidden); the card
// names the service in text.

const INK = '#071A4D';
const ACCENT = '#FF6B00';

function Frame({ children }: { children: React.ReactNode }) {
    return (
        <svg viewBox="0 0 160 120" className="w-full h-full" aria-hidden="true" fill="none" stroke={INK} strokeWidth="3" strokeLinecap="round" strokeLinejoin="round">
            {children}
        </svg>
    );
}

export function CleaningArt() {
    return (
        <Frame>
            {/* Floor line */}
            <path d="M18 104 H142" strokeOpacity="0.25" />
            {/* Bucket */}
            <path d="M34 66 H74 L69 102 H39 Z" fill="#FFFFFF" />
            <path d="M38 66 C38 52 70 52 70 66" />
            <path d="M40 80 H68" stroke={ACCENT} />
            {/* Mop */}
            <path d="M118 18 L98 92" />
            <path d="M84 92 H114 L118 104 H80 Z" fill="#FFFFFF" />
            <path d="M88 104 V98 M96 104 V98 M104 104 V98 M112 104 V98" strokeWidth="2" />
            {/* Shine */}
            <path d="M128 60 v10 M123 65 h10" stroke={ACCENT} strokeWidth="2.5" />
            <path d="M22 42 v8 M18 46 h8" stroke={ACCENT} strokeWidth="2.5" />
        </Frame>
    );
}

export function DishesArt() {
    return (
        <Frame>
            <path d="M18 104 H142" strokeOpacity="0.25" />
            {/* Plate stack */}
            <ellipse cx="66" cy="96" rx="38" ry="8" fill="#FFFFFF" />
            <ellipse cx="66" cy="86" rx="38" ry="8" fill="#FFFFFF" />
            <ellipse cx="66" cy="76" rx="38" ry="8" fill="#FFFFFF" />
            <ellipse cx="66" cy="76" rx="20" ry="3.5" strokeOpacity="0.4" strokeWidth="2" />
            {/* Glass */}
            <path d="M112 50 H136 L132 102 H116 Z" fill="#FFFFFF" />
            <path d="M114 70 H134" strokeOpacity="0.4" strokeWidth="2" />
            {/* Bubbles */}
            <circle cx="52" cy="46" r="8" stroke={ACCENT} />
            <circle cx="72" cy="34" r="5" stroke={ACCENT} />
            <circle cx="88" cy="50" r="6" stroke={ACCENT} />
        </Frame>
    );
}

export function LaundryArt() {
    return (
        <Frame>
            <path d="M18 104 H142" strokeOpacity="0.25" />
            {/* Folded shirts */}
            <path d="M20 84 H84 V102 H20 Z" fill="#FFFFFF" />
            <path d="M24 66 H80 V84 H24 Z" fill="#FFFFFF" />
            <path d="M44 66 L52 74 L60 66" />
            <path d="M24 92 H80" strokeOpacity="0.4" strokeWidth="2" />
            {/* Iron */}
            <path d="M96 86 C96 66 112 56 136 56 L142 86 Z" fill="#FFFFFF" />
            <path d="M92 86 H146 V96 H92 Z" fill={ACCENT} stroke={INK} />
            <path d="M112 56 C112 44 132 44 134 56" />
            {/* Steam */}
            <path d="M104 40 c-4 -6 4 -10 0 -16 M118 36 c-4 -6 4 -10 0 -16" strokeWidth="2.5" strokeOpacity="0.5" />
        </Frame>
    );
}

export function KitchenArt() {
    return (
        <Frame>
            <path d="M18 104 H142" strokeOpacity="0.25" />
            {/* Chopping board */}
            <rect x="22" y="70" width="96" height="30" rx="8" fill="#FFFFFF" />
            <circle cx="108" cy="85" r="4" />
            {/* Chopped pieces */}
            <circle cx="44" cy="82" r="5" fill={ACCENT} stroke="none" />
            <circle cx="58" cy="88" r="5" fill={ACCENT} stroke="none" />
            <circle cx="70" cy="80" r="5" fill={ACCENT} stroke="none" />
            {/* Knife */}
            <path d="M84 62 L132 30 L140 38 L94 70 Z" fill="#FFFFFF" />
            <path d="M84 62 L74 70" strokeWidth="6" />
            {/* Tomato */}
            <circle cx="48" cy="44" r="14" fill="#FFFFFF" />
            <path d="M42 32 L48 36 L54 32" stroke={ACCENT} />
        </Frame>
    );
}

export const SERVICE_ART = {
    house_cleaning: CleaningArt,
    dishwashing: DishesArt,
    laundry_ironing: LaundryArt,
    kitchen_prep: KitchenArt,
} as const;
