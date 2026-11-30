'use client';

import { useEffect, useState } from 'react';
import api from './axios';
import { getCurrentUser, isAuthenticated } from './auth';

/**
 * Where the signed-in member stands with the Expert programme:
 * 'guest' (signed out), 'none', 'pending', 'approved' or 'rejected'. null while loading.
 */
export type ExpertStatus = 'guest' | 'none' | 'pending' | 'approved' | 'rejected';

// One request per page load, shared by every box that asks
let request: Promise<ExpertStatus> | null = null;

function load(): Promise<ExpertStatus> {
    request ??= (api.get('/user/expert-application') as Promise<{ status?: string }>)
        .then((res) => {
            const s = res?.status;
            return s === 'approved' || s === 'pending' || s === 'rejected' ? s : 'none';
        })
        .catch(() => {
            request = null;
            return 'none' as const;
        });
    return request;
}

export function useExpertStatus(): ExpertStatus | null {
    const [status, setStatus] = useState<ExpertStatus | null>(null);

    useEffect(() => {
        // Sign-in lives in browser storage, readable only after the page has loaded
        if (!isAuthenticated()) {
            // eslint-disable-next-line react-hooks/set-state-in-effect
            setStatus('guest');
            return;
        }
        // The saved roles answer at once for approved experts; the server has the final word
        // (older experts were given the role without an approval status)
        const roles = getCurrentUser()?.roles;
        const hasRole = Array.isArray(roles) && roles.includes('expert');
        if (hasRole) setStatus('approved');
        let live = true;
        load().then((s) => live && setStatus(hasRole ? 'approved' : s));
        return () => {
            live = false;
        };
    }, []);

    return status;
}
