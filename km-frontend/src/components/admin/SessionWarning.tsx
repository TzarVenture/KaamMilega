'use client';

import React from 'react';
import { ClockCountdownIcon } from '@phosphor-icons/react';
import api, { ADMIN_LAST_CALL_KEY } from '@/lib/axios';
import type { StaffMe } from '@/lib/adminNav';
import { btn } from '@/components/admin/ui';

// "You'll be signed out in 2 minutes" (admin platform phase A03). A staff session ends after
// 30 min without an admin request, or 12 h after sign-in. Only admin requests keep it alive, so
// this counts from the last one any tab made. The server refreshes its record at most once a
// minute, so the idle end is counted a minute early to be safe.

const WARN_MS = 2 * 60 * 1000;
const SERVER_TOUCH_SLACK_MS = 60 * 1000;

function lastCall(fallback: number): number {
    try {
        const v = Number(localStorage.getItem(ADMIN_LAST_CALL_KEY));
        // Never later than now: a wrong clock can't push the warning past the server's cut-off
        return Number.isFinite(v) && v > 0 ? Math.max(Math.min(v, Date.now()), fallback) : fallback;
    } catch {
        return fallback;
    }
}

function mmss(ms: number) {
    const s = Math.max(0, Math.ceil(ms / 1000));
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

export default function SessionWarning({ me, onEnded }: { me: StaffMe | null; onEnded: () => void }) {
    const session = me?.session ?? null;
    const idleMs = (me?.idle_limit_sec ?? 1800) * 1000;
    const [now, setNow] = React.useState(() => Date.now());
    const [busy, setBusy] = React.useState(false);
    const ended = React.useRef(false);

    React.useEffect(() => {
        if (!session) return;
        ended.current = false;
        const id = window.setInterval(() => setNow(Date.now()), 1000);
        return () => window.clearInterval(id);
    }, [session]);

    const seen = session ? new Date(session.last_seen_at).getTime() : 0;
    const idleEnd = lastCall(seen) + idleMs - SERVER_TOUCH_SLACK_MS;
    const hardEnd = session ? new Date(session.expires_at).getTime() : Infinity;
    const end = Math.min(idleEnd, hardEnd);
    const left = end - now;
    const isHard = hardEnd <= idleEnd;
    const isOver = Boolean(session) && left <= 0;

    React.useEffect(() => {
        if (isOver && !ended.current) {
            ended.current = true;
            onEnded();
        }
    }, [isOver, onEnded]);

    if (!session || isOver) return null;
    if (left > WARN_MS) return null;

    const stay = async () => {
        setBusy(true);
        // Any admin request keeps the session going
        await api.get('/staff/me').catch(() => {});
        setBusy(false);
        setNow(Date.now());
    };

    return (
        <div
            role="alertdialog"
            aria-live="assertive"
            aria-labelledby="session-warning-title"
            className="fixed z-[60] inset-x-3 bottom-3 sm:inset-x-auto sm:right-6 sm:bottom-6 sm:w-96 rounded-2xl border border-amber-200 bg-km-surface-raised shadow-lg p-4"
        >
            <div className="flex items-start gap-3">
                <ClockCountdownIcon size={22} className="text-amber-600 shrink-0 mt-0.5" aria-hidden="true" />
                <div className="min-w-0 flex-1">
                    <p id="session-warning-title" className="text-sm font-semibold text-km-heading">
                        You&apos;ll be signed out in {mmss(left)}
                    </p>
                    <p className="mt-1 text-sm text-km-text-secondary">
                        {isHard
                            ? 'Admin sessions last 12 hours at most. Save your work, then sign in again.'
                            : 'You have not used the admin area for a while. Stay signed in to keep working.'}
                    </p>
                    <div className="mt-3 flex flex-wrap gap-2">
                        {isHard ? (
                            <button type="button" onClick={onEnded} className={btn.primary}>Sign in again</button>
                        ) : (
                            <button type="button" onClick={stay} disabled={busy} className={btn.primary}>
                                {busy ? 'Staying signed in' : 'Stay signed in'}
                            </button>
                        )}
                    </div>
                </div>
            </div>
        </div>
    );
}
