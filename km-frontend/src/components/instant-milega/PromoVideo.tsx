'use client';

import React, { useEffect, useRef, useState } from 'react';
import { useTranslations } from 'next-intl';
import { PauseIcon, PlayIcon, SpeakerHighIcon, SpeakerSlashIcon } from '@phosphor-icons/react';

// The 21-second Instant Milega film (made in videos/instant-landing, rendered to public/asset/instant/video).
// Browsers only autoplay muted video, so it starts silent and the sound button turns the music on.
// It plays while at least half of it is on screen and pauses when scrolled away. With reduced motion
// it does not start by itself; the play button starts it.
const SRC = '/asset/instant/video/instant-milega-promo.mp4';
const POSTER = '/asset/instant/video/instant-milega-promo-poster.jpg';

export default function PromoVideo() {
    const t = useTranslations('instantMilega.video');
    const ref = useRef<HTMLVideoElement>(null);
    const [playing, setPlaying] = useState(false);
    const [muted, setMuted] = useState(true);
    // Set when the visitor pauses, so scrolling back does not start it again
    const userPaused = useRef(false);

    useEffect(() => {
        const video = ref.current;
        if (!video) return;
        const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        const io = new IntersectionObserver(
            ([entry]) => {
                if (entry.isIntersecting) {
                    if (!reduce && !userPaused.current) video.play().catch(() => {});
                } else if (!video.paused) {
                    video.pause();
                }
            },
            { threshold: 0.5 },
        );
        io.observe(video);
        return () => io.disconnect();
    }, []);

    const togglePlay = () => {
        const video = ref.current;
        if (!video) return;
        if (video.paused) {
            userPaused.current = false;
            video.play().catch(() => {});
        } else {
            userPaused.current = true;
            video.pause();
        }
    };

    const toggleSound = () => {
        const video = ref.current;
        if (!video) return;
        video.muted = !video.muted;
        setMuted(video.muted);
        if (!video.muted && video.paused) {
            userPaused.current = false;
            video.play().catch(() => {});
        }
    };

    const button =
        'grid place-items-center w-11 h-11 rounded-full bg-[#071A4D] text-white shadow-[0_8px_20px_-8px_rgba(7,26,77,0.6)] hover:bg-[#0B2566] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white';

    return (
        <div className="km-on-light relative overflow-hidden rounded-[28px] bg-[#071A4D] shadow-[0_30px_60px_-30px_rgba(7,26,77,0.55)]">
            <video
                ref={ref}
                src={SRC}
                poster={POSTER}
                muted
                loop
                playsInline
                preload="metadata"
                aria-label={t('label')}
                onPlay={() => setPlaying(true)}
                onPause={() => setPlaying(false)}
                className="block w-full aspect-video"
            />
            <div className="absolute right-3 bottom-3 sm:right-4 sm:bottom-4 flex gap-2">
                <button type="button" onClick={togglePlay} className={button} aria-label={playing ? t('pause') : t('play')}>
                    {playing ? <PauseIcon size={20} weight="fill" aria-hidden="true" /> : <PlayIcon size={20} weight="fill" aria-hidden="true" />}
                </button>
                <button type="button" onClick={toggleSound} className={button} aria-label={muted ? t('soundOn') : t('soundOff')} aria-pressed={!muted}>
                    {muted ? <SpeakerSlashIcon size={20} weight="fill" aria-hidden="true" /> : <SpeakerHighIcon size={20} weight="fill" aria-hidden="true" />}
                </button>
            </div>
        </div>
    );
}
