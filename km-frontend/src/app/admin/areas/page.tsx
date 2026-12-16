'use client';

import React, { Suspense, useEffect, useState } from 'react';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { CircleNotchIcon, FactoryIcon, PencilSimpleIcon, PlusIcon, PowerIcon } from '@phosphor-icons/react';
import Pagination from '@/components/ui/Pagination';
import api from '@/lib/axios';
import { notify } from '@/lib/notify';
import { AdminModal, AdminPageHeader, AdminPanel, EmptyState, MenuItem, RowMenu, SearchInput, SkeletonRows, StatusBadge, btn, field, table } from '@/components/admin/ui';

interface City { id: string; name: string; active?: boolean }
interface Area { id: string; name: string; active: boolean }

const PAGE_SIZE = 20;

/** Adds an area to the city, or renames one */
function AreaModal({ cityId, cityName, area, onClose, onSaved }: {
    cityId: string; cityName: string; area: Area | null; onClose: () => void; onSaved: (a: Area) => void;
}) {
    const [name, setName] = useState(area?.name || '');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');

    const save = async (e: React.FormEvent) => {
        e.preventDefault();
        if (!name.trim()) return setError('Enter the name of the area.');
        setBusy(true);
        setError('');
        try {
            const saved = area
                ? await api.patch<unknown, Area>(`/admin/areas/${area.id}`, { name })
                : await api.post<unknown, Area>(`/admin/cities/${cityId}/areas`, { name });
            notify.success(area ? 'Area renamed' : `${saved.name} added`);
            onSaved(saved);
        } catch (err) {
            setError((err as { message?: string })?.message || "Couldn't save the area. Try again.");
        } finally {
            setBusy(false);
        }
    };

    return (
        <AdminModal isOpen onClose={onClose} title={area ? 'Rename area' : `Add area in ${cityName}`}>
            <form onSubmit={save} noValidate className="space-y-5">
                <div>
                    <label htmlFor="area-name" className={field.label}>Area name</label>
                    <input id="area-name" autoFocus maxLength={100} value={name} onChange={(e) => { setName(e.target.value); setError(''); }} placeholder="e.g. Sector 62" aria-invalid={!!error || undefined} aria-describedby="area-name-note" className={field.input} />
                    <p id="area-name-note" className={error ? field.error : field.hint} role={error ? 'alert' : undefined}>
                        {error || (area ? 'Jobs in this area show the new name.' : 'People can pick it as soon as it is added.')}
                    </p>
                </div>
                <div className="flex justify-end">
                    <button type="submit" disabled={busy} className={btn.primary}>
                        {busy && <CircleNotchIcon size={16} className="animate-spin" aria-hidden="true" />}
                        {area ? 'Save name' : 'Add area'}
                    </button>
                </div>
            </form>
        </AdminModal>
    );
}

function AreasContent() {
    const router = useRouter();
    const pathname = usePathname();
    const params = useSearchParams();
    const [cities, setCities] = useState<City[]>([]);
    const [citiesFailed, setCitiesFailed] = useState(false);
    // The list remembers its city, so another city's areas never show while the next ones load
    const [loaded, setLoaded] = useState<{ city: string; areas: Area[] | null } | null>(null);
    const [attempt, setAttempt] = useState(0);
    const [search, setSearch] = useState('');
    const [page, setPage] = useState(1);
    const [editing, setEditing] = useState<Area | 'new' | null>(null);

    useEffect(() => {
        api.get<unknown, { data?: City[] }>('/admin/cities')
            // Cities people can pick come first
            .then((r) => setCities([...(r?.data || [])].sort((a, b) => Number(!!b.active) - Number(!!a.active))))
            .catch((err) => { setCitiesFailed(true); notify.error(err, "Couldn't load cities"); });
    }, [attempt]);

    const cityId = params.get('city') || cities[0]?.id || '';
    const city = cities.find((c) => c.id === cityId);

    const here = loaded?.city === cityId ? loaded : null;
    const areas = here?.areas ?? null;
    const failed = citiesFailed || (!!here && !here.areas);
    const setAreas = (change: (prev: Area[]) => Area[]) => setLoaded((l) => (l?.areas ? { ...l, areas: change(l.areas) } : l));

    useEffect(() => {
        if (!cityId) return;
        let live = true;
        api.get<unknown, { data?: Area[] }>(`/admin/cities/${cityId}/areas`)
            .then((r) => { if (live) setLoaded({ city: cityId, areas: r?.data || [] }); })
            .catch((err) => { if (live) { setLoaded({ city: cityId, areas: null }); notify.error(err, "Couldn't load areas"); } });
        return () => { live = false; };
    }, [cityId, attempt]);
    const retry = () => { setCitiesFailed(false); setLoaded(null); setAttempt((n) => n + 1); };

    const q = search.trim().toLowerCase();
    const shown = (areas || []).filter((a) => a.name.toLowerCase().includes(q));
    const pages = Math.max(1, Math.ceil(shown.length / PAGE_SIZE));
    const current = Math.min(page, pages);
    const rows = shown.slice((current - 1) * PAGE_SIZE, current * PAGE_SIZE);

    const toggle = async (a: Area) => {
        const active = !a.active;
        try {
            await api.patch(`/admin/areas/${a.id}`, { active });
            setAreas((prev) => prev.map((x) => (x.id === a.id ? { ...x, active } : x)));
            notify.success(`${a.name} switched ${active ? 'on' : 'off'}`);
        } catch (err) {
            notify.error(err, `Couldn't switch ${a.name} ${active ? 'on' : 'off'}`);
        }
    };

    return (
        <div>
            <AdminPageHeader
                title="Areas"
                description="Industrial areas and sectors people can pick inside a city"
                actions={
                    <button type="button" disabled={!city} onClick={() => setEditing('new')} className={btn.primary}>
                        <PlusIcon size={16} weight="bold" aria-hidden="true" />
                        Add area
                    </button>
                }
            />

            <AdminPanel>
                <div className="flex flex-col gap-3 px-5 py-4 border-b border-km-border-subtle sm:flex-row sm:items-center">
                    <label className="sm:w-60">
                        <span className="sr-only">City</span>
                        <select value={cityId} onChange={(e) => { setPage(1); setSearch(''); router.replace(`${pathname}?city=${e.target.value}`); }} className={field.input}>
                            {cities.map((c) => <option key={c.id} value={c.id}>{c.name}{c.active ? '' : ' (off)'}</option>)}
                        </select>
                    </label>
                    <SearchInput value={search} onChange={(v) => { setSearch(v); setPage(1); }} placeholder="Search area" className="w-full sm:max-w-xs" />
                    {areas && <span className="text-sm text-km-text-secondary font-inter sm:ml-auto">{shown.length} areas</span>}
                </div>

                {failed ? (
                    <EmptyState icon={FactoryIcon} title="The areas couldn't be loaded" action={<button type="button" onClick={retry} className={btn.secondary}>Try again</button>} />
                ) : !areas ? (
                    <SkeletonRows rows={6} />
                ) : rows.length === 0 ? (
                    <EmptyState icon={FactoryIcon} title={q ? 'No area with that name' : `${city?.name || 'This city'} has no areas yet`} description={q ? 'Try a different search.' : 'Add the first one, and people can pick it on jobs and profiles.'} />
                ) : (
                    <div className={table.wrap}>
                        <table className={table.table}>
                            <thead>
                                <tr>
                                    <th className={table.th}>Area</th>
                                    <th className={table.th}>Status</th>
                                    <th className={`${table.th} text-right`}><span className="sr-only">Actions</span></th>
                                </tr>
                            </thead>
                            <tbody>
                                {rows.map((a) => (
                                    <tr key={a.id} className={table.row}>
                                        <td className={`${table.td} font-medium text-km-heading`}>{a.name}</td>
                                        <td className={table.td}><StatusBadge tone={a.active ? 'green' : 'neutral'}>{a.active ? 'On' : 'Off'}</StatusBadge></td>
                                        <td className={`${table.td} text-right`}>
                                            <RowMenu label={`Actions for ${a.name}`}>
                                                {() => (
                                                    <>
                                                        <MenuItem icon={PencilSimpleIcon} onClick={() => setEditing(a)}>Rename area</MenuItem>
                                                        <MenuItem icon={PowerIcon} onClick={() => toggle(a)}>{a.active ? 'Switch off' : 'Switch on'}</MenuItem>
                                                    </>
                                                )}
                                            </RowMenu>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}

                {pages > 1 && (
                    <div className="flex justify-end px-5 py-4">
                        <Pagination current={current} total={pages} onPageChange={setPage} />
                    </div>
                )}
            </AdminPanel>

            {editing && city && (
                <AreaModal
                    cityId={city.id}
                    cityName={city.name}
                    area={editing === 'new' ? null : editing}
                    onClose={() => setEditing(null)}
                    onSaved={(saved) => {
                        setAreas((prev) => (editing === 'new' ? [...prev, saved] : prev.map((x) => (x.id === saved.id ? saved : x))));
                        setEditing(null);
                    }}
                />
            )}
        </div>
    );
}

export default function AreasPage() {
    return (
        <Suspense fallback={<SkeletonRows rows={6} />}>
            <AreasContent />
        </Suspense>
    );
}
