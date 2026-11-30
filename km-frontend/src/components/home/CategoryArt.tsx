'use client';

import React from 'react';

/*
 * Hand-built SVG scenes for the home "Explore jobs by category" cards. One scene per category,
 * each showing the work itself with one piece of motion that belongs to it (a moped's wheels on a
 * moving road, an ECG line being traced, boxes riding a conveyor). Flat KaamMilega palette: navy
 * outlines, brand blue and orange, a soft blue tint. Motion stops for people who ask for less.
 *
 * Every scene draws in a 160 x 96 box with the floor at y = 86.
 */

// Brand colours
const BLUE = '#0B5ED7';
const ORANGE = '#FF6B00';
const SKIN = '#F2C3A0';
const HAIR = '#2B1B12';
const WOOD = '#B07A45';
const WATER = '#38BDF8';
const GREEN = '#16A34A';

export const CATEGORY_ART_CSS = `
.ka .ink { stroke: #0A2366 }
.ka .ink-f { fill: #0A2366 }
.ka .paper { fill: #FFFFFF }
.ka .tint { fill: #DCE8FD }
.ka .tint-s { stroke: #C7DAFB }
.ka .shadow { fill: #071A4D; opacity: .08 }
.dark .ka .ink { stroke: #BFD4FF }
.dark .ka .ink-f { fill: #BFD4FF }
.dark .ka .paper { fill: #E9F0FF }
.dark .ka .tint { fill: #1E4A9E }
.dark .ka .tint-s { stroke: #2C5BB8 }
.dark .ka .shadow { fill: #000; opacity: .3 }
.ka .fb { transform-box: fill-box; transform-origin: center }
.ka .vb { transform-box: view-box }
.ka .spin { animation: ka-spin var(--d, 1s) linear infinite }
.ka .spin-r { animation: ka-spin var(--d, 1s) linear infinite reverse }
.ka .road { stroke-dasharray: 10 8; animation: ka-road .7s linear infinite }
.ka .bob { animation: ka-bob .45s ease-in-out infinite alternate }
.ka .float { animation: ka-float 3.2s ease-in-out infinite }
.ka .blink { animation: ka-blink 1.4s ease-in-out infinite }
.ka .dot { animation: ka-dot 1.2s ease-in-out infinite }
.ka .draw { stroke-dasharray: var(--len); stroke-dashoffset: var(--len); animation: ka-draw var(--d, 3.6s) ease-in-out infinite }
.ka .grow { transform-box: fill-box; transform-origin: bottom; animation: ka-grow 3.6s ease-in-out infinite }
.ka .pan { animation: ka-pan var(--d, 4s) ease-in-out infinite alternate }
.ka .slide { animation: ka-slide var(--d, 3s) linear infinite }
.ka .rise { animation: ka-rise 2.4s ease-out infinite }
.ka .drip { animation: ka-drip 1.8s ease-in infinite }
.ka .ripple { transform-box: fill-box; transform-origin: center; animation: ka-ripple 1.8s ease-out infinite }
.ka .pulse { transform-box: fill-box; transform-origin: center; animation: ka-pulse 1.1s ease-in-out infinite }
.ka .pop { transform-box: fill-box; transform-origin: center; animation: ka-pop 3.6s ease-in-out infinite }
.ka .yoyo { animation: ka-yoyo 1.8s ease-in-out infinite alternate }
.ka .paint { transform-box: fill-box; transform-origin: top; animation: ka-paint 1.8s ease-in-out infinite alternate }
.ka .blow { animation: ka-blow 2s ease-in infinite }
.ka .scan { animation: ka-scan 4s ease-in-out infinite }
.ka .stamp { animation: ka-stamp 2.4s ease-in-out infinite }
.ka .mark { animation: ka-mark 2.4s ease-in-out infinite }
.ka .glow { transform-box: fill-box; transform-origin: center; animation: ka-glow 2.6s ease-in-out infinite }
.ka .drift { animation: ka-drift 6s linear infinite }
@keyframes ka-spin { to { transform: rotate(360deg) } }
@keyframes ka-road { to { stroke-dashoffset: 18 } }
@keyframes ka-bob { to { transform: translateY(-1.2px) } }
@keyframes ka-float { 0%,100% { transform: translateY(0) } 50% { transform: translateY(-4px) } }
@keyframes ka-blink { 0%,100% { opacity: 1 } 50% { opacity: .2 } }
@keyframes ka-dot { 0%,60%,100% { transform: translateY(0) } 30% { transform: translateY(-3px) } }
@keyframes ka-draw { 0% { stroke-dashoffset: var(--len); opacity: 1 } 45%,85% { stroke-dashoffset: 0; opacity: 1 } 100% { stroke-dashoffset: 0; opacity: 0 } }
@keyframes ka-grow { 0% { transform: scaleY(.15) } 40%,85% { transform: scaleY(1) } 100% { transform: scaleY(.15) } }
@keyframes ka-pan { from { transform: rotate(-10deg) } to { transform: rotate(12deg) } }
@keyframes ka-slide { 0% { transform: translateX(0); opacity: 0 } 12%,85% { opacity: 1 } 100% { transform: translateX(var(--dx, 60px)); opacity: 0 } }
@keyframes ka-rise { 0% { transform: translateY(4px); opacity: 0 } 35% { opacity: .9 } 100% { transform: translateY(-12px); opacity: 0 } }
@keyframes ka-drip { 0% { transform: translateY(0); opacity: 0 } 15% { opacity: 1 } 80% { transform: translateY(17px); opacity: 1 } 81%,100% { transform: translateY(17px); opacity: 0 } }
@keyframes ka-ripple { 0%,75% { transform: scale(.3); opacity: 0 } 80% { opacity: .9 } 100% { transform: scale(1.3); opacity: 0 } }
@keyframes ka-pulse { 0%,100% { transform: scale(1) } 15% { transform: scale(1.18) } 30% { transform: scale(1) } 45% { transform: scale(1.12) } }
@keyframes ka-pop { 0%,55% { transform: scale(0) } 65% { transform: scale(1.2) } 72%,92% { transform: scale(1) } 100% { transform: scale(0) } }
@keyframes ka-yoyo { from { transform: translateY(0) } to { transform: translateY(46px) } }
@keyframes ka-paint { from { transform: scaleY(.12) } to { transform: scaleY(1) } }
@keyframes ka-blow { 0% { transform: translateY(0); opacity: 0 } 25% { opacity: 1 } 100% { transform: translateY(14px); opacity: 0 } }
@keyframes ka-scan { 0%,15% { transform: translateX(0) } 45%,65% { transform: translateX(48px) } 95%,100% { transform: translateX(0) } }
@keyframes ka-stamp { 0%,35% { transform: translateY(0) } 48% { transform: translateY(14px) } 62%,100% { transform: translateY(0) } }
@keyframes ka-mark { 0%,47% { opacity: 0 } 50%,88% { opacity: 1 } 100% { opacity: 0 } }
@keyframes ka-glow { 0%,100% { opacity: .35; transform: scale(.92) } 50% { opacity: .8; transform: scale(1.05) } }
@keyframes ka-drift { from { transform: translateX(0) } to { transform: translateX(-60px) } }
@media (prefers-reduced-motion: reduce) {
  .ka * { animation: none !important }
  .ka .draw { stroke-dashoffset: 0 }
  .ka .pop, .ka .mark { opacity: 1; transform: none }
}
`;

type V = React.CSSProperties & Record<`--${string}`, string>;
const v = (o: V) => o as React.CSSProperties;

function Floor({ w = 52 }: { w?: number }) {
    return <ellipse cx="80" cy="87" rx={w} ry="3.5" className="shadow" />;
}

/** A wheel whose spokes turn */
function Wheel({ cx, cy, r = 9 }: { cx: number; cy: number; r?: number }) {
    return (
        <g>
            <circle cx={cx} cy={cy} r={r} className="ink-f" />
            <circle cx={cx} cy={cy} r={r * 0.48} className="paper" />
            <g className="fb spin" style={v({ '--d': '.6s' })}>
                <path d={`M${cx - r * 0.42} ${cy} H${cx + r * 0.42} M${cx} ${cy - r * 0.42} V${cy + r * 0.42}`} className="ink" strokeWidth="1.6" />
            </g>
        </g>
    );
}

/* ----------------------------------------------------------------- Office and skilled jobs */

function Sales() {
    return (
        <>
            <Floor w={40} />
            <path d="M64 72 L58 86 M96 72 L102 86" className="ink" strokeWidth="2.2" strokeLinecap="round" />
            <rect x="44" y="14" width="72" height="58" rx="6" className="paper ink" strokeWidth="2" />
            <path d="M52 30 H108 M52 44 H108 M52 58 H108" className="tint-s" strokeWidth="1.2" />
            <rect x="56" y="50" width="10" height="16" rx="2" className="grow tint" />
            <rect x="72" y="40" width="10" height="26" rx="2" fill={BLUE} className="grow" style={{ animationDelay: '.2s' }} />
            <rect x="88" y="30" width="10" height="36" rx="2" fill={BLUE} className="grow" style={{ animationDelay: '.4s' }} />
            <path d="M54 52 L70 40 L84 44 L104 24" fill="none" stroke={ORANGE} strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" className="draw" style={v({ '--len': '62' })} />
            <path d="M97 23 H105 V31" fill="none" stroke={ORANGE} strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" />
            <g className="float">
                <circle cx="132" cy="56" r="9" fill={ORANGE} className="ink" strokeWidth="1.6" />
                <text x="132" y="60" textAnchor="middle" fontSize="11" fontWeight="700" fill="#fff">₹</text>
            </g>
        </>
    );
}

function Support() {
    return (
        <>
            <Floor w={36} />
            <path d="M54 86 C54 70 66 64 80 64 C94 64 106 70 106 86 Z" fill={BLUE} />
            <rect x="75" y="56" width="10" height="10" rx="3" fill={SKIN} />
            <circle cx="80" cy="46" r="13" fill={SKIN} />
            <path d="M67 46 C66 32 94 32 93 46 C90 39 72 38 67 46 Z" fill={HAIR} />
            <path d="M64 46 A16 16 0 0 1 96 46" fill="none" className="ink" strokeWidth="3" strokeLinecap="round" />
            <rect x="61" y="41" width="7" height="12" rx="3.5" className="ink-f" />
            <rect x="92" y="41" width="7" height="12" rx="3.5" className="ink-f" />
            <path d="M64 52 Q66 61 75 60" fill="none" className="ink" strokeWidth="2" strokeLinecap="round" />
            <circle cx="76" cy="60" r="2.4" fill={ORANGE} />
            <rect x="106" y="14" width="42" height="22" rx="9" className="paper ink" strokeWidth="1.6" />
            <path d="M113 35 L108 43 L121 36" className="paper ink" strokeWidth="1.6" strokeLinejoin="round" />
            {[118, 127, 136].map((x, i) => (
                <circle key={x} cx={x} cy="25" r="2.6" fill={BLUE} className="dot" style={{ animationDelay: `${i * 0.15}s` }} />
            ))}
            <rect x="14" y="26" width="32" height="16" rx="8" className="tint" />
            <path d="M21 34 H39" className="tint-s" strokeWidth="2.4" strokeLinecap="round" />
        </>
    );
}

function Accounts() {
    return (
        <>
            <Floor w={44} />
            <rect x="48" y="14" width="46" height="70" rx="7" fill={BLUE} className="ink" strokeWidth="2" />
            <rect x="54" y="20" width="34" height="15" rx="2.5" className="paper" />
            <text x="85" y="31" textAnchor="end" fontSize="9" fontFamily="ui-monospace, monospace" fontWeight="700" className="ink-f">4,250</text>
            <rect x="57" y="23" width="1.4" height="9" className="ink-f blink" />
            {[0, 1, 2].map((r) =>
                [0, 1, 2].map((c) => (
                    <rect
                        key={`${r}${c}`}
                        x={55 + c * 11}
                        y={42 + r * 12}
                        width="9"
                        height="8"
                        rx="2"
                        fill={r === 2 && c === 2 ? ORANGE : '#fff'}
                        className={r === 1 && c === 1 ? 'blink' : undefined}
                    />
                )),
            )}
            <g className="float" style={{ animationDelay: '-1s' }}>
                <path d="M104 18 H132 V66 L128 62 L124 66 L120 62 L116 66 L112 62 L108 66 L104 62 Z" className="paper ink" strokeWidth="1.8" strokeLinejoin="round" />
                <path d="M110 28 H126 M110 36 H122 M110 44 H126" className="tint-s" strokeWidth="2.4" strokeLinecap="round" />
                <path d="M110 53 l4 4 8 -9" fill="none" stroke={GREEN} strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" />
            </g>
        </>
    );
}

function Software() {
    return (
        <>
            <Floor w={50} />
            <rect x="42" y="12" width="76" height="52" rx="5" fill="#071A4D" className="ink" strokeWidth="2" />
            <rect x="47" y="17" width="66" height="42" rx="2" fill="#10275E" />
            {[
                { x: 52, y: 25, w: 26, c: ORANGE },
                { x: 58, y: 32, w: 36, c: '#93C5FD' },
                { x: 58, y: 39, w: 22, c: '#fff' },
                { x: 58, y: 46, w: 30, c: '#93C5FD' },
                { x: 52, y: 53, w: 12, c: ORANGE },
            ].map((l, i) => (
                <path
                    key={l.y}
                    d={`M${l.x} ${l.y} h${l.w}`}
                    stroke={l.c}
                    strokeWidth="2.6"
                    strokeLinecap="round"
                    className="draw"
                    style={v({ '--len': String(l.w + 2), '--d': '4s', animationDelay: `${i * 0.25}s` })}
                />
            ))}
            <rect x="68" y="50" width="2" height="6" fill="#fff" className="blink" />
            <path d="M32 64 H128 L120 72 H40 Z" className="tint ink" strokeWidth="2" strokeLinejoin="round" />
            <g className="float">
                <circle cx="134" cy="22" r="11" fill={ORANGE} />
                <path d="M130 18 l-4 4 4 4 M138 18 l4 4 -4 4" fill="none" stroke="#fff" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
            </g>
        </>
    );
}

function Marketing() {
    return (
        <>
            <Floor w={44} />
            <path d="M66 58 L60 78 H70 L74 60" className="ink-f" />
            <rect x="44" y="42" width="12" height="14" rx="3" fill={BLUE} className="ink" strokeWidth="1.8" />
            <path d="M56 44 L92 28 V70 L56 54 Z" fill={ORANGE} className="ink" strokeWidth="2" strokeLinejoin="round" />
            <ellipse cx="92" cy="49" rx="5" ry="21" className="paper ink" strokeWidth="2" />
            {[0, 1, 2].map((i) => (
                <path
                    key={i}
                    d={`M${104 + i * 9} ${36 - i * 6} Q${112 + i * 13} 49 ${104 + i * 9} ${62 + i * 6}`}
                    fill="none"
                    stroke={BLUE}
                    strokeWidth="2.6"
                    strokeLinecap="round"
                    className="blink"
                    style={{ animationDelay: `${i * 0.25}s` }}
                />
            ))}
            <path d="M28 22 l2 5 5 2 -5 2 -2 5 -2 -5 -5 -2 5 -2z" fill={ORANGE} className="fb pulse" />
        </>
    );
}

function Person({ x, y, s = 1 }: { x: number; y: number; s?: number }) {
    return (
        <g transform={`translate(${x} ${y}) scale(${s})`}>
            <circle r="9" className="tint" />
            <circle cy="-2" r="4" fill={BLUE} />
            <path d="M-6.5 6.5 C-5 1.5 5 1.5 6.5 6.5" fill={BLUE} />
        </g>
    );
}

function Hr() {
    return (
        <>
            <Floor w={50} />
            <rect x="30" y="24" width="44" height="54" rx="6" className="paper ink" strokeWidth="1.8" />
            <Person x={52} y={42} />
            <path d="M40 60 H64 M44 67 H60" className="tint-s" strokeWidth="2.6" strokeLinecap="round" />
            <rect x="86" y="18" width="44" height="60" rx="6" className="paper" stroke={BLUE} strokeWidth="2.2" />
            <Person x={108} y={38} />
            <path d="M96 56 H120 M100 63 H116" className="tint-s" strokeWidth="2.6" strokeLinecap="round" />
            <g className="pop">
                <circle cx="128" cy="20" r="8" fill={GREEN} />
                <path d="M124 20 l3 3 5 -6" fill="none" stroke="#fff" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
            </g>
            <g className="scan">
                <circle cx="56" cy="64" r="9" fill="#fff" fillOpacity=".35" className="ink" strokeWidth="3" />
                <path d="M62.5 70.5 L70 78" className="ink" strokeWidth="4" strokeLinecap="round" />
            </g>
        </>
    );
}

function Teaching() {
    return (
        <>
            <Floor w={50} />
            <rect x="32" y="12" width="96" height="58" rx="4" fill="#0B2E4A" stroke={WOOD} strokeWidth="3.5" />
            {[
                { d: 'M44 46 L51 26 L58 46 M47 38 H55', len: 52 },
                { d: 'M66 26 V46 M66 26 H72 Q77 26 77 31 Q77 36 72 36 H66 M72 36 Q79 36 79 41 Q79 46 73 46 H66', len: 70 },
                { d: 'M100 29 Q96 25 91 26 Q85 29 85 36 Q85 44 91 46 Q96 47 100 43', len: 44 },
            ].map((p, i) => (
                <path key={i} d={p.d} fill="none" stroke="#fff" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" className="draw" style={v({ '--len': String(p.len), '--d': '4.2s', animationDelay: `${i * 0.35}s` })} />
            ))}
            <path d="M44 56 H100" stroke={ORANGE} strokeWidth="2" strokeLinecap="round" className="draw" style={v({ '--len': '56', '--d': '4.2s', animationDelay: '1.1s' })} />
            <rect x="30" y="70" width="100" height="4" rx="1.5" fill={WOOD} />
            <rect x="108" y="66" width="10" height="3.5" rx="1.5" fill="#fff" />
            <path d="M48 74 L42 86 M112 74 L118 86" stroke={WOOD} strokeWidth="2.4" strokeLinecap="round" />
        </>
    );
}

function Healthcare() {
    return (
        <>
            <Floor w={42} />
            <rect x="74" y="66" width="12" height="12" className="ink-f" />
            <rect x="62" y="78" width="36" height="5" rx="2" className="ink-f" />
            <rect x="38" y="16" width="84" height="52" rx="6" fill="#071A4D" className="ink" strokeWidth="2" />
            <path d="M44 30 H116 M44 42 H116 M44 54 H116" stroke="#163A7A" strokeWidth="1" />
            <path
                d="M44 44 H58 L62 38 L66 50 L71 24 L76 58 L80 44 H94 L97 40 L100 44 H116"
                fill="none"
                stroke="#34D399"
                strokeWidth="2.4"
                strokeLinecap="round"
                strokeLinejoin="round"
                className="draw"
                style={v({ '--len': '130', '--d': '2.4s' })}
            />
            <path d="M134 40 C126 34 124 26 130 23 C133 21 136 23 137 26 C138 23 141 21 144 23 C150 26 148 34 140 40 L137 43 Z" fill={ORANGE} className="pulse" />
            <circle cx="24" cy="30" r="10" className="paper ink" strokeWidth="1.8" />
            <path d="M24 24 V36 M18 30 H30" stroke="#EF4444" strokeWidth="3.4" strokeLinecap="round" />
        </>
    );
}

function Admin() {
    return (
        <>
            <Floor w={38} />
            <rect x="52" y="14" width="56" height="72" rx="6" fill={WOOD} className="ink" strokeWidth="1.8" />
            <rect x="58" y="22" width="44" height="58" rx="2" className="paper" />
            <rect x="70" y="10" width="20" height="9" rx="3" className="ink-f" />
            {[36, 50, 64].map((y, i) => (
                <g key={y}>
                    <rect x="63" y={y - 5} width="10" height="10" rx="2" className="paper ink" strokeWidth="1.6" />
                    <path d={`M78 ${y} H96`} className="tint-s" strokeWidth="3" strokeLinecap="round" />
                    <path d={`M64.5 ${y} l3 3 5 -6`} fill="none" stroke={ORANGE} strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" className="draw" style={v({ '--len': '14', '--d': '3.6s', animationDelay: `${i * 0.5}s` })} />
                </g>
            ))}
            <g className="float" style={{ animationDelay: '-1.5s' }}>
                <path d="M122 30 L132 20 L138 26 L128 36 Z" fill={BLUE} className="ink" strokeWidth="1.6" strokeLinejoin="round" />
                <path d="M122 30 L119 39 L128 36" className="paper ink" strokeWidth="1.6" strokeLinejoin="round" />
            </g>
        </>
    );
}

function Retail() {
    const stripes = [0, 1, 2, 3, 4, 5, 6, 7];
    return (
        <>
            <Floor w={50} />
            <rect x="40" y="40" width="80" height="46" className="paper ink" strokeWidth="2" />
            {stripes.map((i) => (
                <rect key={i} x={36 + i * 11} y="26" width="11" height="14" fill={i % 2 ? '#fff' : BLUE} />
            ))}
            {stripes.map((i) => (
                <circle key={i} cx={41.5 + i * 11} cy="40" r="5.5" fill={i % 2 ? '#fff' : BLUE} className="ink" strokeWidth="1.2" />
            ))}
            <rect x="36" y="26" width="88" height="14" fill="none" className="ink" strokeWidth="2" />
            <rect x="70" y="56" width="20" height="30" className="tint ink" strokeWidth="1.8" />
            <circle cx="86" cy="72" r="1.4" className="ink-f" />
            <rect x="47" y="52" width="16" height="14" rx="1.5" className="tint ink" strokeWidth="1.6" />
            <rect x="97" y="52" width="16" height="14" rx="1.5" className="tint ink" strokeWidth="1.6" />
            <g className="vb pan" style={v({ transformOrigin: '134px 22px', '--d': '1.6s' })}>
                <path d="M134 22 V32" className="ink" strokeWidth="1.4" />
                <path d="M127 32 H141 V50 L134 56 L127 50 Z" fill={ORANGE} className="ink" strokeWidth="1.6" strokeLinejoin="round" />
                <text x="134" y="47" textAnchor="middle" fontSize="9" fontWeight="700" fill="#fff">%</text>
            </g>
            <g className="float">
                <path d="M16 62 H34 L32 84 H18 Z" fill={BLUE} className="ink" strokeWidth="1.8" strokeLinejoin="round" />
                <path d="M20 62 V58 Q25 52 30 58 V62" fill="none" className="ink" strokeWidth="1.8" />
            </g>
        </>
    );
}

function Hospitality() {
    return (
        <>
            <Floor w={46} />
            {[68, 80, 92].map((x, i) => (
                <path key={x} d={`M${x} 34 q-4 -5 0 -10 q4 -5 0 -10`} fill="none" stroke={i === 1 ? ORANGE : BLUE} strokeOpacity=".7" strokeWidth="2.4" strokeLinecap="round" className="rise" style={{ animationDelay: `${i * 0.6}s` }} />
            ))}
            <path d="M48 72 A32 30 0 0 1 112 72 Z" className="paper ink" strokeWidth="2.2" strokeLinejoin="round" />
            <path d="M60 62 A22 20 0 0 1 74 48" fill="none" className="tint-s" strokeWidth="3" strokeLinecap="round" />
            <circle cx="80" cy="40" r="4.5" fill={ORANGE} className="ink" strokeWidth="1.6" />
            <rect x="38" y="72" width="84" height="6" rx="3" fill={BLUE} className="ink" strokeWidth="1.8" />
            <path d="M126 46 V80 M122 46 V56 Q122 60 126 60 Q130 60 130 56 V46" fill="none" className="ink" strokeWidth="2" strokeLinecap="round" />
            <path d="M34 46 V80 M34 46 Q28 54 34 62" fill="none" className="ink" strokeWidth="2" strokeLinecap="round" />
        </>
    );
}

function Gear({ cx, cy, r, color, teeth, reverse, d }: { cx: number; cy: number; r: number; color: string; teeth: number; reverse?: boolean; d: string }) {
    const c = 2 * Math.PI * (r + 3);
    const dash = c / teeth / 2;
    return (
        <g className={`fb ${reverse ? 'spin-r' : 'spin'}`} style={v({ '--d': d })}>
            <circle cx={cx} cy={cy} r={r + 3} fill="none" stroke={color} strokeWidth="6" strokeDasharray={`${dash} ${dash}`} />
            <circle cx={cx} cy={cy} r={r} fill={color} className="ink" strokeWidth="1.6" />
            <circle cx={cx} cy={cy} r={r * 0.35} className="paper ink" strokeWidth="1.6" />
            <path d={`M${cx} ${cy - r * 0.75} V${cy - r * 0.5}`} stroke="#fff" strokeWidth="2.4" strokeLinecap="round" />
        </g>
    );
}

function Engineering() {
    return (
        <>
            <Floor w={46} />
            <path d="M24 78 H136" className="tint-s" strokeWidth="6" strokeLinecap="round" />
            <path d="M30 75 v6 M42 75 v6 M54 75 v6 M66 75 v6 M78 75 v6 M90 75 v6 M102 75 v6 M114 75 v6 M126 75 v6" className="ink" strokeWidth="1.2" />
            <Gear cx={66} cy={46} r={16} color={BLUE} teeth={12} d="8s" />
            <Gear cx={101} cy={34} r={10} color={ORANGE} teeth={8} reverse d="5.4s" />
            <path d="M118 62 l14 -14 a5 5 0 1 1 4 4 l-14 14 z" fill="#94A3B8" className="ink" strokeWidth="1.6" strokeLinejoin="round" />
        </>
    );
}

/* ---------------------------------------------------------------------------- Trades */

function Delivery() {
    return (
        <>
            <path d="M6 86 H154" className="ink" strokeWidth="1.6" />
            <path d="M6 91 H154" className="tint-s road" strokeWidth="2" />
            {[0, 1, 2].map((i) => (
                <path key={i} d={`M${16 + i * 4} ${52 + i * 9} h${14 - i * 3}`} stroke={BLUE} strokeOpacity=".5" strokeWidth="2.4" strokeLinecap="round" className="blink" style={{ animationDelay: `${i * 0.2}s` }} />
            ))}
            <g className="bob">
                <rect x="40" y="34" width="24" height="20" rx="2" fill={WOOD} className="ink" strokeWidth="1.8" />
                <path d="M40 44 H64 M52 34 V54" stroke={ORANGE} strokeWidth="2" />
                <path d="M44 72 Q44 58 58 58 H86 L94 66 V72 Z" fill={BLUE} className="ink" strokeWidth="1.8" strokeLinejoin="round" />
                <rect x="56" y="53" width="22" height="6" rx="3" className="ink-f" />
                <path d="M94 44 L104 76" className="ink" strokeWidth="3" strokeLinecap="round" />
                <path d="M88 44 H100" className="ink" strokeWidth="3" strokeLinecap="round" />
                <circle cx="101" cy="52" r="3" fill={ORANGE} />
            </g>
            <Wheel cx={54} cy={76} />
            <Wheel cx={104} cy={76} />
        </>
    );
}

function Driver() {
    return (
        <>
            <g className="drift tint" opacity=".8">
                {[0, 60, 120].map((o) => (
                    <g key={o}>
                        <rect x={10 + o} y="38" width="14" height="40" />
                        <rect x={26 + o} y="28" width="18" height="50" />
                        <rect x={46 + o} y="46" width="12" height="32" />
                    </g>
                ))}
            </g>
            <path d="M0 86 H160" className="ink" strokeWidth="1.6" />
            <path d="M0 91 H160" className="tint-s road" strokeWidth="2" />
            <g className="bob">
                <path d="M34 76 V64 Q34 59 40 58 L54 56 L64 44 Q66 42 70 42 H98 Q102 42 104 45 L114 56 L122 58 Q128 59 128 65 V76 Z" fill="#FACC15" className="ink" strokeWidth="2" strokeLinejoin="round" />
                <path d="M68 46 H82 V56 H59 Z M86 46 H98 L108 56 H86 Z" className="tint ink" strokeWidth="1.6" strokeLinejoin="round" />
                <rect x="74" y="36" width="14" height="6" rx="1.5" className="ink-f" />
                <rect x="121" y="62" width="6" height="4" rx="1" fill="#fff" />
                <rect x="34" y="64" width="5" height="4" rx="1" fill="#EF4444" />
                <path d="M84 60 v8" className="ink" strokeWidth="1.4" />
            </g>
            <Wheel cx={56} cy={76} />
            <Wheel cx={108} cy={76} />
        </>
    );
}

function Warehouse() {
    return (
        <>
            <Floor w={60} />
            <rect x="14" y="12" width="44" height="74" className="ink" fill="none" strokeWidth="2" />
            <path d="M14 36 H58 M14 60 H58" className="ink" strokeWidth="2" />
            <rect x="18" y="20" width="16" height="16" fill={WOOD} className="ink" strokeWidth="1.4" />
            <rect x="37" y="24" width="14" height="12" className="tint ink" strokeWidth="1.4" />
            <rect x="20" y="46" width="14" height="14" className="tint ink" strokeWidth="1.4" />
            <rect x="36" y="42" width="18" height="18" fill={WOOD} className="ink" strokeWidth="1.4" />
            <rect x="18" y="70" width="34" height="16" fill={WOOD} className="ink" strokeWidth="1.4" />
            <g>
                {[0, 1.5].map((delay) => (
                    <g key={delay} className="slide" style={v({ '--dx': '66px', '--d': '3s', animationDelay: `${-delay}s` })}>
                        <rect x="66" y="48" width="18" height="16" rx="1.5" fill={WOOD} className="ink" strokeWidth="1.6" />
                        <path d="M66 54 H84" stroke={ORANGE} strokeWidth="2" />
                    </g>
                ))}
            </g>
            <rect x="64" y="64" width="90" height="9" rx="4.5" className="ink-f" />
            <path d="M68 64.6 H150" stroke="#fff" strokeOpacity=".5" strokeWidth="1.2" className="road" style={{ animationDirection: 'reverse' }} />
            {[72, 86, 100, 114, 128, 142].map((x) => (
                <circle key={x} cx={x} cy="68.5" r="2.2" fill="#fff" />
            ))}
            <path d="M74 73 V86 M144 73 V86" className="ink" strokeWidth="3" />
        </>
    );
}

function Electrician() {
    return (
        <>
            <Floor w={34} />
            <path d="M80 0 V24" className="ink" strokeWidth="2" />
            <rect x="74" y="22" width="12" height="8" rx="1.5" className="ink-f" />
            <circle cx="80" cy="46" r="24" fill="#FFD36E" className="glow" />
            <path d="M80 30 C70 30 66 38 66 44 C66 50 72 54 73 60 H87 C88 54 94 50 94 44 C94 38 90 30 80 30 Z" fill="#FFE9A8" className="ink" strokeWidth="2" strokeLinejoin="round" />
            <path d="M75 54 L77 44 L80 50 L83 44 L85 54" fill="none" stroke={ORANGE} strokeWidth="1.8" strokeLinejoin="round" />
            <rect x="73" y="60" width="14" height="4" rx="1" fill="#94A3B8" className="ink" strokeWidth="1.2" />
            <rect x="74.5" y="64" width="11" height="4" rx="1" fill="#94A3B8" className="ink" strokeWidth="1.2" />
            <rect x="20" y="40" width="22" height="30" rx="3" className="paper ink" strokeWidth="1.8" />
            <rect x="27" y="47" width="8" height="15" rx="2" fill={BLUE} />
            <rect x="28.5" y="48.5" width="5" height="6" rx="1" fill="#fff" />
            <path d="M120 26 l7 8 -6 2 8 10" fill="none" stroke={ORANGE} strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" className="blink" />
            <path d="M128 60 h12 M134 54 v12" stroke={BLUE} strokeWidth="2.4" strokeLinecap="round" className="blink" style={{ animationDelay: '.7s' }} />
        </>
    );
}

function Security() {
    return (
        <>
            <rect x="14" y="10" width="10" height="26" rx="2" className="tint ink" strokeWidth="1.8" />
            <path d="M24 22 H44 V30" fill="none" className="ink" strokeWidth="3.5" strokeLinecap="round" />
            <g className="vb pan" style={v({ transformOrigin: '44px 30px', '--d': '3.2s' })}>
                <path d="M94 34 L156 18 V62 Z" fill={BLUE} opacity=".12" />
                <rect x="40" y="24" width="46" height="18" rx="5" className="paper ink" strokeWidth="2" />
                <rect x="84" y="26" width="10" height="14" rx="2.5" className="ink-f" />
                <circle cx="89" cy="33" r="3" fill={BLUE} />
                <circle cx="50" cy="33" r="2.4" fill="#EF4444" className="blink" />
                <path d="M58 33 H76" className="tint-s" strokeWidth="2.4" strokeLinecap="round" />
            </g>
            <g className="float">
                <path d="M112 54 L128 48 L144 54 V66 C144 76 136 82 128 86 C120 82 112 76 112 66 Z" fill={BLUE} className="ink" strokeWidth="2" strokeLinejoin="round" />
                <path d="M121 66 l5 5 9 -10" fill="none" stroke="#fff" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" />
            </g>
        </>
    );
}

function Plumber() {
    return (
        <>
            <Floor w={36} />
            <path d="M8 26 H70 Q80 26 80 36 V44" fill="none" stroke="#94A3B8" strokeWidth="10" />
            <path d="M8 26 H70 Q80 26 80 36 V44" fill="none" className="ink" strokeWidth="1" opacity=".5" />
            <rect x="30" y="19" width="8" height="14" rx="1.5" className="ink-f" />
            <rect x="73" y="42" width="14" height="7" rx="2" className="ink-f" />
            <g className="fb spin" style={v({ '--d': '6s' })}>
                <circle cx="56" cy="14" r="6" fill={ORANGE} className="ink" strokeWidth="1.6" />
                <path d="M52 14 H60 M56 10 V18" stroke="#fff" strokeWidth="1.8" strokeLinecap="round" />
            </g>
            <path d="M56 20 V22" className="ink" strokeWidth="2" />
            {[0, 0.9].map((d) => (
                <path key={d} d="M80 50 C80 50 76 55 76 57.5 A4 4 0 0 0 84 57.5 C84 55 80 50 80 50 Z" fill={WATER} className="drip" style={{ animationDelay: `${d}s` }} />
            ))}
            <path d="M62 70 L66 88 H94 L98 70 Z" fill={BLUE} className="ink" strokeWidth="2" strokeLinejoin="round" />
            <ellipse cx="80" cy="72" rx="16" ry="3.2" fill={WATER} />
            <ellipse cx="80" cy="72" rx="10" ry="2.2" fill="none" stroke="#fff" strokeWidth="1.2" className="ripple" />
            <path d="M60 70 Q80 58 100 70" fill="none" className="ink" strokeWidth="1.8" />
            <g transform="rotate(-35 128 60)">
                <rect x="124" y="46" width="8" height="30" rx="3" fill="#94A3B8" className="ink" strokeWidth="1.6" />
                <path d="M120 40 a8 8 0 1 1 16 0 v4 h-5 v-5 h-6 v5 h-5 z" fill="#94A3B8" className="ink" strokeWidth="1.6" strokeLinejoin="round" />
            </g>
        </>
    );
}

function Painter() {
    return (
        <>
            <Floor w={56} />
            <rect x="26" y="12" width="104" height="74" className="paper ink" strokeWidth="1.8" />
            <rect x="34" y="14" width="26" height="70" fill={ORANGE} opacity=".9" />
            <rect x="72" y="14" width="26" height="70" fill={BLUE} className="paint" />
            <g className="yoyo">
                <path d="M99 13 H106 V30 H85 V38" fill="none" className="ink" strokeWidth="2.2" strokeLinejoin="round" />
                <rect x="70" y="6" width="30" height="12" rx="5" fill={BLUE} className="ink" strokeWidth="1.8" />
                <rect x="82" y="38" width="6" height="16" rx="3" fill={ORANGE} className="ink" strokeWidth="1.4" />
            </g>
            <g>
                <path d="M110 66 H130 L128 86 H112 Z" className="tint ink" strokeWidth="1.8" strokeLinejoin="round" />
                <path d="M110 66 Q120 62 130 66" fill={BLUE} className="ink" strokeWidth="1.4" />
            </g>
        </>
    );
}

function Ac() {
    return (
        <>
            <rect x="34" y="14" width="92" height="30" rx="7" className="paper ink" strokeWidth="2" />
            <rect x="40" y="35" width="80" height="5" rx="2.5" className="tint" />
            <path d="M42 22 H90" className="tint-s" strokeWidth="2" strokeLinecap="round" />
            <circle cx="114" cy="22" r="2.2" fill={GREEN} className="blink" />
            {[52, 70, 88, 106].map((x, i) => (
                <path key={x} d={`M${x} 48 q4 5 0 10 q-4 5 0 10`} fill="none" stroke="#7DD3FC" strokeWidth="2.4" strokeLinecap="round" className="blow" style={{ animationDelay: `${i * 0.35}s` }} />
            ))}
            <g className="fb spin" style={v({ '--d': '7s' })}>
                <path d="M138 62 V82 M129 67 L147 77 M129 77 L147 67" stroke={BLUE} strokeWidth="2.4" strokeLinecap="round" />
                <path d="M135 64 l3 3 3 -3 M135 80 l3 -3 3 3" fill="none" stroke={BLUE} strokeWidth="1.8" strokeLinecap="round" />
            </g>
            <g className="float">
                <rect x="16" y="56" width="13" height="26" rx="3.5" className="ink-f" />
                <rect x="18.5" y="59" width="8" height="5" rx="1" fill="#7DD3FC" />
                <circle cx="22.5" cy="71" r="2.4" fill={ORANGE} />
            </g>
        </>
    );
}

function Housekeeping() {
    return (
        <>
            <path d="M8 86 H152" className="ink" strokeWidth="1.6" />
            {[50, 70, 118].map((x, i) => (
                <path key={x} d={`M${x} 80 l1.5 3.5 3.5 1.5 -3.5 1.5 -1.5 3.5 -1.5 -3.5 -3.5 -1.5 3.5 -1.5z`} fill={BLUE} className="fb pulse" style={{ animationDelay: `${i * 0.35}s`, animationDuration: '1.6s' }} />
            ))}
            <g className="vb pan" style={v({ transformOrigin: '96px 8px', '--d': '1.2s' })}>
                <path d="M96 8 L86 70" stroke={WOOD} strokeWidth="3.5" strokeLinecap="round" />
                <path d="M78 70 H94 L98 84 H74 Z" className="paper ink" strokeWidth="1.8" strokeLinejoin="round" />
                <path d="M79 74 L77 84 M84 74 V84 M89 74 L91 84" className="tint-s" strokeWidth="1.6" />
            </g>
            <path d="M24 64 H46 L43 86 H27 Z" fill={BLUE} className="ink" strokeWidth="1.8" strokeLinejoin="round" />
            <path d="M26 64 Q35 54 44 64" fill="none" className="ink" strokeWidth="1.8" />
            <ellipse cx="35" cy="65" rx="9" ry="2" fill={WATER} />
            <path d="M126 86 L134 58 H142 L150 86 M130 74 H146" fill="none" stroke="#EAB308" strokeWidth="3" strokeLinejoin="round" />
            <path d="M134 58 H142 L147 78 H129 Z" fill="#FACC15" className="ink" strokeWidth="1.4" strokeLinejoin="round" />
            <path d="M138 64 V71 M138 74 V75" className="ink" strokeWidth="2" strokeLinecap="round" />
        </>
    );
}

function OfficeAssistant() {
    return (
        <>
            <rect x="20" y="62" width="120" height="5" rx="2" className="ink-f" />
            <path d="M28 67 V86 M132 67 V86" className="ink" strokeWidth="3" />
            <rect x="30" y="28" width="42" height="28" rx="3" className="ink-f" />
            <rect x="33" y="31" width="36" height="22" rx="1.5" className="tint" />
            <path d="M37 37 H60 M37 43 H54 M37 49 H58" className="tint-s" strokeWidth="2" strokeLinecap="round" />
            <path d="M46 56 H56 V62 H46 Z" className="ink-f" />
            <rect x="84" y="54" width="44" height="8" rx="1" className="paper ink" strokeWidth="1.4" />
            <rect x="88" y="48" width="40" height="7" rx="1" className="paper ink" strokeWidth="1.4" />
            <rect x="94" y="44" width="22" height="3" rx="1" fill="#EF4444" className="mark" opacity="0" />
            <g className="stamp">
                <rect x="100" y="12" width="10" height="14" rx="4" fill={ORANGE} className="ink" strokeWidth="1.6" />
                <rect x="94" y="26" width="22" height="7" rx="1.5" className="ink-f" />
            </g>
            <g className="float" style={{ animationDelay: '-2s' }}>
                <path d="M136 20 H148 V36 H136 Z" className="paper ink" strokeWidth="1.4" />
                <path d="M139 25 H145 M139 29 H145" className="tint-s" strokeWidth="1.6" />
            </g>
        </>
    );
}

const SCENES: Record<string, () => React.ReactElement> = {
    // Jobs
    sales: Sales,
    support: Support,
    accounts: Accounts,
    software: Software,
    marketing: Marketing,
    hr: Hr,
    teaching: Teaching,
    healthcare: Healthcare,
    admin: Admin,
    retail: Retail,
    hospitality: Hospitality,
    engineering: Engineering,
    // Trades
    delivery: Delivery,
    driver: Driver,
    warehouse: Warehouse,
    electrician: Electrician,
    security: Security,
    plumber: Plumber,
    painter: Painter,
    ac: Ac,
    housekeeping: Housekeeping,
    office: OfficeAssistant,
};

/** The drawn scene for one category key (falls back to the office scene) */
export default function CategoryArt({ name }: { name: string }) {
    const Scene = SCENES[name] ?? OfficeAssistant;
    return (
        <svg className="ka absolute inset-0 h-full w-full" viewBox="0 0 160 96" preserveAspectRatio="xMidYMid meet" aria-hidden="true" focusable="false">
            <Scene />
        </svg>
    );
}
