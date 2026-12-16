import { useEffect, useState } from 'react';
import api from '@/lib/axios';

// Cities people can pick, and the industrial areas and sectors inside each.

export interface City {
    id: string;
    name: string;
    state?: string;
    /** Other names for it, e.g. Gurgaon for Gurugram */
    aliases?: string[];
}

export interface Area {
    id: string;
    name: string;
    city_id: string;
}

/** An area on a member's profile */
export interface PreferredArea {
    area_id: string;
    name: string;
    city_id: string;
    city_name: string;
}

export const MAX_PREFERRED_AREAS = 20;

// The lists rarely change, so each is asked for once per visit. A failed request is tried again next time.
const asked = new Map<string, Promise<unknown>>();
function once<T>(path: string): Promise<T[]> {
    let p = asked.get(path) as Promise<T[]> | undefined;
    if (!p) {
        p = api.get<unknown, { data?: T[] }>(path).then((r) => r?.data || []);
        p.catch(() => asked.delete(path));
        asked.set(path, p);
    }
    return p;
}

function useList<T>(path: string | null) {
    const [state, setState] = useState<{ path: string; list: T[]; failed?: boolean } | null>(null);
    useEffect(() => {
        if (!path) return;
        let live = true;
        once<T>(path)
            .then((list) => { if (live) setState({ path, list }); })
            .catch(() => { if (live) setState({ path, list: [], failed: true }); });
        return () => { live = false; };
    }, [path]);
    const ready = !!path && state?.path === path;
    return { list: ready ? state.list : ([] as T[]), loading: !!path && !ready };
}

export const useCities = () => useList<City>('/cities');
export const useAreas = (cityId?: string) => useList<Area>(cityId ? `/cities/${cityId}/areas` : null);

/** The city a typed name (or an id from a link) stands for */
export function findCity(cities: City[], typed?: string) {
    const s = (typed || '').trim().toLowerCase();
    return s ? cities.find((c) => c.name.toLowerCase() === s || c.id === s) || cities.find((c) => c.aliases?.some((a) => a.toLowerCase() === s)) : undefined;
}

export const savePreferredAreas = (ids: string[]) =>
    api.put<unknown, { preferred_areas: PreferredArea[] }>('/user/preferred-areas', { area_ids: ids });

/** "Sector 1, Noida", or just the city when the job has no area */
export const jobPlace = (job: { area_name?: string; city_name?: string }) => [job.area_name, job.city_name].filter(Boolean).join(', ');
