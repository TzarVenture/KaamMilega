'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useTranslations } from 'next-intl';
import { isAuthenticated } from '@/lib/auth';
import { useSignedIn } from '@/lib/useSignedIn';
import { notify } from '@/lib/notify';
import { seekerApi, type AppStatus } from '@/lib/api/seeker';

/**
 * The signed-in member's saved jobs and application statuses, for job lists.
 * Saving as a guest sends them to sign in and back to this page.
 */
export function useSeekerJobs() {
    const t = useTranslations('seekerJobs');
    const router = useRouter();
    const [saved, setSavedState] = useState<Set<string>>(new Set());
    const savedRef = useRef(saved);
    const setSaved = (s: Set<string>) => { savedRef.current = s; setSavedState(s); };
    const signedIn = useSignedIn();
    const [applied, setApplied] = useState<Map<string, AppStatus>>(new Map());

    useEffect(() => {
        if (!signedIn) return;
        seekerApi.savedIds().then((ids) => setSaved(new Set(ids))).catch(() => {});
        seekerApi.myApplications()
            .then((apps) => setApplied(new Map((apps || []).map((a) => [a.job_id, a.status]))))
            .catch(() => {});
    }, [signedIn]);

    const toggleSave = useCallback(async (jobId: string) => {
        if (!isAuthenticated()) {
            notify.info(t('signInToSave'));
            router.push(`/login?redirect=${encodeURIComponent(window.location.pathname + window.location.search)}`);
            return;
        }
        const before = savedRef.current;
        const was = before.has(jobId);
        const next = new Set(before);
        if (was) next.delete(jobId); else next.add(jobId);
        setSaved(next);
        try {
            const res = await seekerApi.toggleSaved(jobId);
            if (Array.isArray(res?.bookmarked_jobs)) setSaved(new Set(res.bookmarked_jobs));
            notify.success(was ? t('unsaved') : t('savedDone'));
        } catch (err) {
            setSaved(before);
            notify.error(err, t('saveFailed'));
        }
    }, [router, t]);

    return { saved, applied, toggleSave };
}
