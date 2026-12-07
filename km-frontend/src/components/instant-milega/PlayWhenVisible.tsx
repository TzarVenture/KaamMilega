'use client';

import React, { useEffect, useRef, useState } from 'react';
import s from './instantMilegaLanding.module.css';

/** Starts the hero phone's one-time sequence when at least half of it is on screen (on a phone it
 *  sits below the first screen, so playing on load would finish before anyone sees it). */
export default function PlayWhenVisible({ children, className = '' }: { children: React.ReactNode; className?: string }) {
    const ref = useRef<HTMLDivElement>(null);
    const [play, setPlay] = useState(false);

    useEffect(() => {
        const el = ref.current;
        if (!el) return;
        const io = new IntersectionObserver(
            (entries) => {
                if (entries.some((e) => e.isIntersecting)) {
                    setPlay(true);
                    io.disconnect();
                }
            },
            { threshold: 0.5 },
        );
        io.observe(el);
        return () => io.disconnect();
    }, []);

    return (
        <div ref={ref} className={`${className} ${play ? s.play : ''}`}>
            {children}
        </div>
    );
}
