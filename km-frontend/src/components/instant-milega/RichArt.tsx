import React from 'react';
import { useTranslations } from 'next-intl';
import s from './instantMilegaLanding.module.css';

// Full-colour scene illustrations for the InstantMilega page (worker band and safety section).
// Fixed brand palette, drawn to sit on their own warm panel, so they read the same in light and
// dark themes. Static: the page's one motion moment is the booking phone.

const NAVY = '#071A4D';
const UNIFORM = '#1E2A78';
const ORANGE = '#FF6B00';
const ORANGE_DARK = '#D95500';
const SKIN = '#B9764A';
const SKIN_SHADE = '#9C5F39';
const GREEN = '#16A34A';
const PANEL = '#FFF1E4';
const CITY = '#F5DFC9';
const CITY_DARK = '#EBCDB0';
const ROAD = '#24325C';

const BUILDINGS: [number, number, number, boolean][] = [
    // x, top, width, darker
    [24, 150, 70, false], [100, 110, 56, true], [162, 168, 84, false], [252, 96, 64, true],
    [322, 140, 78, false], [406, 120, 58, true], [470, 176, 70, false],
];

function Windows({ x, top, w }: { x: number; top: number; w: number }) {
    const cols = Math.max(2, Math.floor((w - 16) / 18));
    const rows = Math.floor((300 - top - 24) / 26);
    const out: React.ReactNode[] = [];
    for (let r = 0; r < rows; r++) {
        for (let c = 0; c < cols; c++) {
            out.push(<rect key={`${r}-${c}`} x={x + 10 + c * 18} y={top + 16 + r * 26} width="9" height="12" rx="2" fill="#FFFFFF" opacity="0.7" />);
        }
    }
    return <>{out}</>;
}

/** A worker on a scooter with a new kaam offer on the phone: what working with Instant Milega looks like */
export function WorkerRideArt() {
    const t = useTranslations('instantMilega.art.alert');
    return (
        <svg viewBox="0 0 560 420" className="w-full h-auto" role="img" aria-label={t('label')}>
            <defs>
                <clipPath id="ride-panel">
                    <rect width="560" height="420" rx="28" />
                </clipPath>
                <filter id="ride-shadow" x="-20%" y="-20%" width="140%" height="150%">
                    <feDropShadow dx="0" dy="14" stdDeviation="14" floodColor={NAVY} floodOpacity="0.28" />
                </filter>
            </defs>
            <g clipPath="url(#ride-panel)">
                <rect width="560" height="420" fill={PANEL} />
                {/* City */}
                {BUILDINGS.map(([x, top, w, dark]) => (
                    <g key={x}>
                        <rect x={x} y={top} width={w} height={310 - top} rx="6" fill={dark ? CITY_DARK : CITY} />
                        <Windows x={x} top={top} w={w} />
                    </g>
                ))}
                {/* Trees */}
                <rect x="58" y="270" width="6" height="40" fill="#5B7A4B" />
                <ellipse cx="61" cy="262" rx="24" ry="28" fill="#6FAF7C" />
                <rect x="498" y="262" width="6" height="48" fill="#5B7A4B" />
                <ellipse cx="501" cy="254" rx="26" ry="30" fill="#5E9F6D" />
                {/* Road */}
                <rect y="306" width="560" height="114" fill={ROAD} />
                <rect y="306" width="560" height="8" fill="#3A4A7A" />
                {[0, 1, 2, 3, 4, 5].map((i) => (
                    <rect key={i} x={10 + i * 100} y="374" width="56" height="6" rx="3" fill="#FFFFFF" opacity="0.55" />
                ))}

                {/* ── Scooter and rider ── */}
                <g transform="translate(18 0)">
                    {/* Shadow */}
                    <ellipse cx="236" cy="366" rx="128" ry="9" fill="#000000" opacity="0.22" />
                    {/* Kit bag on the back */}
                    <rect x="92" y="218" width="70" height="62" rx="10" fill={NAVY} />
                    <rect x="92" y="240" width="70" height="10" fill={ORANGE} />
                    <path d="M118 226 h18" stroke="#FFFFFF" strokeWidth="4" strokeLinecap="round" opacity="0.5" />
                    {/* Rear body */}
                    <path d="M120 318 C118 290 140 276 176 274 L262 274 L276 318 Z" fill={ORANGE} />
                    <path d="M128 300 C134 290 150 286 172 286 L250 286" stroke={ORANGE_DARK} strokeWidth="4" fill="none" strokeLinecap="round" />
                    {/* Seat */}
                    <path d="M150 268 C150 258 160 254 176 254 L236 254 C246 254 250 262 246 270 L154 272 Z" fill={NAVY} />
                    {/* Floorboard */}
                    <rect x="236" y="306" width="76" height="12" rx="4" fill="#2A2F45" />
                    {/* Front shield and stem */}
                    <path d="M300 318 L314 214 L336 218 L326 318 Z" fill={ORANGE} />
                    <path d="M318 214 L330 178" stroke="#2A2F45" strokeWidth="8" strokeLinecap="round" />
                    <path d="M316 176 H350" stroke="#2A2F45" strokeWidth="7" strokeLinecap="round" />
                    <rect x="326" y="196" width="22" height="14" rx="5" fill="#FFE7A3" stroke={ORANGE_DARK} strokeWidth="3" />
                    {/* Front mudguard */}
                    <path d="M290 330 A40 40 0 0 1 360 318" stroke={ORANGE} strokeWidth="12" fill="none" strokeLinecap="round" />
                    {/* Wheels */}
                    {[150, 330].map((cx) => (
                        <g key={cx}>
                            <circle cx={cx} cy="338" r="28" fill="#141A2E" />
                            <circle cx={cx} cy="338" r="13" fill="#CBD5E1" />
                            <circle cx={cx} cy="338" r="5" fill="#64748B" />
                        </g>
                    ))}

                    {/* Rider: back leg, body, front leg, arms, head */}
                    <path d="M196 262 L254 266 L262 304" stroke="#2D3450" strokeWidth="22" fill="none" strokeLinecap="round" strokeLinejoin="round" />
                    <path d="M244 304 h30" stroke="#141A2E" strokeWidth="12" strokeLinecap="round" />
                    {/* Torso */}
                    <path d="M176 262 C170 220 182 188 214 172 C236 162 256 176 256 202 L250 262 Z" fill={UNIFORM} />
                    <path d="M222 176 l10 18 l10 -20" fill="none" stroke="#FFFFFF" strokeWidth="3" strokeLinejoin="round" opacity="0.8" />
                    {/* Orange bolt on the shirt */}
                    <path d="M206 214 l-8 14 h8 l-4 12 l12 -16 h-8 l4 -10 Z" fill={ORANGE} />
                    {/* Front thigh and shin */}
                    <path d="M200 262 L262 262 L270 304" stroke="#353D5E" strokeWidth="24" fill="none" strokeLinecap="round" strokeLinejoin="round" />
                    <path d="M256 306 h32" stroke="#141A2E" strokeWidth="12" strokeLinecap="round" />
                    {/* Arm to the handlebar */}
                    <path d="M236 186 C262 194 290 186 318 178" stroke={UNIFORM} strokeWidth="18" fill="none" strokeLinecap="round" />
                    <circle cx="322" cy="177" r="9" fill={SKIN} />
                    {/* Neck and head */}
                    <rect x="226" y="146" width="16" height="22" rx="6" fill={SKIN_SHADE} />
                    <ellipse cx="238" cy="130" rx="21" ry="24" fill={SKIN} />
                    <path d="M222 140 C226 154 248 156 256 140 C256 150 250 158 238 158 C228 158 222 150 222 140 Z" fill="#2B1B12" />
                    <circle cx="246" cy="126" r="2.2" fill="#2B1B12" />
                    <path d="M243 140 q5 3 9 -1" stroke="#7A3E22" strokeWidth="2" fill="none" strokeLinecap="round" />
                    {/* Cap */}
                    <path d="M214 124 C212 100 228 92 242 94 C258 96 264 108 262 120 Z" fill={NAVY} />
                    <path d="M252 116 C266 114 276 116 280 121 L258 124 Z" fill={NAVY} />
                    <path d="M240 100 l-5 9 h5 l-3 8 l8 -11 h-5 l3 -6 Z" fill={ORANGE} />
                </g>

                {/* ── Offer card ── */}
                <g filter="url(#ride-shadow)">
                    <rect x="330" y="30" width="208" height="196" rx="20" fill="#FFFFFF" />
                </g>
                <g transform="translate(330 30)">
                    <rect x="16" y="16" width="26" height="26" rx="8" fill="#FFF1E4" />
                    <path d="M23 34 v-5 a6 6 0 0 1 12 0 v5 l2 2 h-16 Z" fill={ORANGE} />
                    <circle cx="29" cy="38.5" r="1.8" fill={ORANGE} />
                    <text x="50" y="34" fontSize="13" fontWeight="600" fill="#5B6478">{t('newWork')}</text>

                    <text x="16" y="74" fontSize="19" fontWeight="700" fill={NAVY}>{t('job')}</text>
                    <text x="16" y="96" fontSize="13" fill="#5B6478">{t('distance')}</text>
                    <text x="16" y="124" fontSize="22" fontWeight="700" fill={NAVY}>₹149<tspan fontSize="12" fontWeight="500" fill="#5B6478"> /hr</tspan></text>

                    {/* 60-second ring, about a third gone */}
                    <circle cx="170" cy="92" r="22" fill="none" stroke="#E5E7EB" strokeWidth="5" />
                    <circle cx="170" cy="92" r="22" fill="none" stroke={ORANGE} strokeWidth="5" strokeLinecap="round" pathLength={100} strokeDasharray="66 100" transform="rotate(-90 170 92)" />
                    <text x="170" y="97" fontSize="13" fontWeight="700" textAnchor="middle" fill={NAVY}>{t('seconds')}</text>

                    <rect x="16" y="142" width="80" height="38" rx="10" fill="none" stroke="#D1D5DB" strokeWidth="1.5" />
                    <text x="56" y="166" fontSize="13" fontWeight="600" textAnchor="middle" fill={NAVY}>{t('decline')}</text>
                    <rect x="104" y="142" width="88" height="38" rx="10" fill={GREEN} />
                    <text x="148" y="166" fontSize="13" fontWeight="700" textAnchor="middle" fill="#FFFFFF">{t('accept')}</text>
                </g>
            </g>
        </svg>
    );
}

/** A worker's verified profile and the hirer's start code: the two checks behind every booking */
export function SafetyArt() {
    const t = useTranslations('instantMilega');
    return (
        <svg viewBox="0 0 520 440" className="w-full h-auto" aria-hidden="true">
            <defs>
                <filter id="safe-shadow" x="-20%" y="-20%" width="140%" height="150%">
                    <feDropShadow dx="0" dy="16" stdDeviation="16" floodColor={NAVY} floodOpacity="0.25" />
                </filter>
                <clipPath id="safe-avatar">
                    <circle cx="0" cy="0" r="30" />
                </clipPath>
            </defs>
            <clipPath id="safe-panel"><rect width="520" height="440" rx="28" /></clipPath>
            <g clipPath="url(#safe-panel)">
            <rect width="520" height="440" fill={PANEL} />
            <rect x="0" y="398" width="520" height="42" fill="#F2D3B6" />
            <g transform="translate(40 0)">
            {/* Doorway behind */}
            <rect x="300" y="40" width="180" height="400" rx="10" fill={CITY} />
            <rect x="318" y="60" width="144" height="380" rx="6" fill={CITY_DARK} />
            <circle cx="444" cy="260" r="6" fill={ORANGE_DARK} />

            {/* Phone with the start code */}
            <g filter="url(#safe-shadow)">
                <rect x="250" y="70" width="190" height="340" rx="30" fill={NAVY} />
            </g>
            <rect x="260" y="80" width="170" height="320" rx="22" fill="#FFFFFF" />
            <rect x="320" y="90" width="50" height="8" rx="4" fill="#E5E7EB" />
            <text x="345" y="150" fontSize="15" fontWeight="600" textAnchor="middle" fill="#5B6478">{t('art.codes.start')}</text>
            {['4', '8', '2', '1'].map((d, i) => (
                <g key={i}>
                    <rect x={274 + i * 38} y="166" width="32" height="44" rx="8" fill="#FFF1E4" stroke={ORANGE} strokeWidth="1.5" />
                    <text x={290 + i * 38} y="196" fontSize="22" fontWeight="700" textAnchor="middle" fill={NAVY}>{d}</text>
                </g>
            ))}
            <rect x="274" y="236" width="142" height="44" rx="12" fill={GREEN} />
            <path d="M296 258 l6 6 l12 -13" fill="none" stroke="#FFFFFF" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" />
            <text x="356" y="264" fontSize="15" fontWeight="700" textAnchor="middle" fill="#FFFFFF">{t('art.codes.started')}</text>
            {/* Map strip */}
            <rect x="274" y="298" width="142" height="84" rx="12" fill="#EEF2F7" />
            <path d="M282 360 C310 340 330 372 356 344 S400 320 408 316" stroke={ORANGE} strokeWidth="4" fill="none" strokeLinecap="round" />
            <circle cx="408" cy="316" r="7" fill={NAVY} />
            <circle cx="282" cy="360" r="5" fill={ORANGE} />

            </g>

            {/* Verified worker card */}
            <g filter="url(#safe-shadow)">
                <rect x="28" y="150" width="250" height="176" rx="20" fill="#FFFFFF" />
            </g>
            <g transform="translate(86 206)">
                <circle r="30" fill="#FFE2C7" />
                <g clipPath="url(#safe-avatar)">
                    <ellipse cx="0" cy="-2" rx="13" ry="15" fill={SKIN} />
                    <path d="M-14 -6 C-14 -22 14 -22 14 -6 C8 -14 -8 -14 -14 -6 Z" fill="#2B1B12" />
                    <path d="M-26 32 C-24 14 -12 10 0 10 C12 10 24 14 26 32 Z" fill={UNIFORM} />
                </g>
                <circle cx="22" cy="22" r="10" fill={GREEN} stroke="#FFFFFF" strokeWidth="3" />
                <path d="M17.5 22 l3 3 l6 -6.5" fill="none" stroke="#FFFFFF" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" />
            </g>
            <text x="130" y="200" fontSize="18" fontWeight="700" fill={NAVY}>{t('phone.worker')}</text>
            <g transform="translate(130 210)">
                <path d="M6 0 l1.8 3.8 l4.2 0.6 l-3 2.9 l0.7 4.2 l-3.7 -2 l-3.7 2 l0.7 -4.2 l-3 -2.9 l4.2 -0.6 Z" fill="#F59E0B" />
                <text x="18" y="11" fontSize="14" fontWeight="600" fill="#5B6478">4.8</text>
            </g>
            <rect x="56" y="254" width="210" height="1" fill="#E5E7EB" />
            <g transform="translate(56 268)">
                <rect width="210" height="38" rx="10" fill="#ECFDF3" />
                <path d="M16 11 l8 -3 l8 3 v6 c0 6 -4 9 -8 11 c-4 -2 -8 -5 -8 -11 Z" fill={GREEN} />
                <path d="M20 18 l3 3 l5 -5.5" fill="none" stroke="#FFFFFF" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
                <text x="42" y="24" fontSize="14" fontWeight="700" fill="#166534">{t('safety.verified.title')}</text>
            </g>
            </g>
        </svg>
    );
}

/** Beside the questions: a short support chat that plays once when it comes into view
 *  (instantMilegaLanding.module.css .bubble, started by PlayWhenVisible). */
export function HelpChatArt({ lowest }: { lowest: number }) {
    const t = useTranslations('instantMilega');
    return (
        <div className="km-on-light rounded-[28px] bg-[#FFF1E4] p-5 sm:p-6" aria-hidden="true">
            <div className="flex items-center gap-3">
                <svg viewBox="0 0 48 48" className="w-12 h-12 shrink-0">
                    <circle cx="24" cy="24" r="24" fill="#FFE2C7" />
                    <ellipse cx="24" cy="22" rx="9" ry="10.5" fill={SKIN} />
                    <path d="M14 20 C14 9 34 9 34 20 C30 14 18 14 14 20 Z" fill="#2B1B12" />
                    <path d="M12 24 C12 12 36 12 36 24" fill="none" stroke={NAVY} strokeWidth="2.5" />
                    <rect x="9.5" y="21" width="5" height="9" rx="2.5" fill={NAVY} />
                    <rect x="33.5" y="21" width="5" height="9" rx="2.5" fill={NAVY} />
                    <path d="M36 29 C36 34 31 35 27 35" fill="none" stroke={NAVY} strokeWidth="2" />
                    <path d="M10 48 C11 39 17 35 24 35 C31 35 37 39 38 48 Z" fill={ORANGE} />
                </svg>
                <div>
                    <p className="text-base font-semibold text-[#071A4D]">{t('safety.support.title')}</p>
                    <p className="flex items-center gap-1.5 text-sm text-[#5B6478]">
                        <span className="inline-block w-2 h-2 rounded-full bg-[#16A34A]" />
                        KaamMilega
                    </p>
                </div>
            </div>
            <div className="mt-5 flex flex-col gap-2.5 text-[15px] leading-snug">
                <p className={`${s.bubble} ${s.b1} self-end max-w-[80%] rounded-2xl rounded-br-md bg-[#071A4D] px-4 py-2.5 text-white`}>
                    {t('faq.cost.q')}
                </p>
                <p className={`${s.bubble} ${s.b2} self-start max-w-[85%] rounded-2xl rounded-bl-md bg-white px-4 py-2.5 text-[#071A4D]`}>
                    {t('hero.from')} <strong className="font-bold">₹{lowest}</strong> {t('hero.perHour')}. {t('rates.minimum')}.
                </p>
                <p className={`${s.bubble} ${s.b3} self-end max-w-[80%] rounded-2xl rounded-br-md bg-[#071A4D] px-4 py-2.5 text-white`}>
                    {t('faq.pay.q')}
                </p>
                <p className={`${s.bubble} ${s.b4} self-start max-w-[85%] rounded-2xl rounded-bl-md bg-white px-4 py-2.5 text-[#071A4D]`}>
                    {t('rates.billing')}
                </p>
            </div>
            <p className="mt-5 border-t border-[#F2D3B6] pt-4 text-sm text-[#5B6478]">{t('safety.support.text')}</p>
        </div>
    );
}

/** Launch area: the coast with Mumbai and Pune marked, each with its service area */
function LaunchCity({ x, y, name, labelLeft = false }: { x: number; y: number; name: string; labelLeft?: boolean }) {
    return (
        <g>
            <circle cx={x} cy={y} r="62" fill="#FFD9B8" />
            <circle cx={x} cy={y} r="62" fill="none" stroke={ORANGE} strokeWidth="2" strokeDasharray="4 6" />
            <ellipse cx={x} cy={y + 2} rx="9" ry="3.5" fill="#000000" opacity="0.18" />
            <path d={`M${x} ${y} c-5 -12 -20 -20 -20 -36 a20 20 0 0 1 40 0 c0 16 -15 24 -20 36 Z`} fill={ORANGE} stroke="#FFFFFF" strokeWidth="2.5" />
            <circle cx={x} cy={y - 37} r="7" fill="#FFFFFF" />
            <g transform={`translate(${labelLeft ? x - 150 : x + 28} ${y - 58})`}>
                <rect width="122" height="40" rx="12" fill="#FFFFFF" />
                <text x="61" y="26" fontSize="17" fontWeight="700" textAnchor="middle" fill={NAVY}>
                    {name}
                </text>
            </g>
        </g>
    );
}

export function LaunchMapArt() {
    const t = useTranslations('instantMilega.launch');
    return (
        <svg viewBox="0 0 520 440" className="w-full h-auto" role="img" aria-label={t('mapLabel')}>
            <defs>
                <clipPath id="launch-panel">
                    <rect width="520" height="440" rx="28" />
                </clipPath>
            </defs>
            <g clipPath="url(#launch-panel)">
                <rect width="520" height="440" fill={PANEL} />
                {/* Arabian Sea */}
                <path d="M190 0 C170 50 196 100 172 150 C156 186 180 230 160 280 C144 330 170 390 152 440 H0 V0 Z" fill="#CFE6F5" />
                <path d="M120 60 q10 -6 20 0 M80 200 q10 -6 20 0 M110 330 q10 -6 20 0" stroke="#A9CFEA" strokeWidth="3" fill="none" strokeLinecap="round" />
                {/* Western Ghats */}
                {[[262, 120], [282, 150], [258, 196], [288, 230], [262, 380], [290, 400]].map(([x, y]) => (
                    <path key={`${x}-${y}`} d={`M${x - 18} ${y + 14} L${x} ${y - 14} L${x + 18} ${y + 14} Z`} fill="#EBCDB0" />
                ))}
                {/* Expressway between the two cities */}
                <path d="M196 172 C250 190 270 250 352 286" fill="none" stroke="#FFFFFF" strokeWidth="9" strokeLinecap="round" />
                <path d="M196 172 C250 190 270 250 352 286" fill="none" stroke="#C9B49B" strokeWidth="3" strokeDasharray="8 8" strokeLinecap="round" />
                <LaunchCity x={196} y={176} name={t('mumbai')} labelLeft />
                <LaunchCity x={352} y={290} name={t('pune')} />
            </g>
        </svg>
    );
}
