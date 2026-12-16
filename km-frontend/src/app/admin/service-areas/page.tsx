'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { CircleNotchIcon, MapPinAreaIcon, PencilSimpleIcon, PowerIcon } from '@phosphor-icons/react';
import api from '@/lib/axios';
import { notify } from '@/lib/notify';
import { AdminModal, AdminPageHeader, AdminPanel, ConfirmDialog, EmptyState, MenuItem, RowMenu, SkeletonRows, StatusBadge, btn, field, table } from '@/components/admin/ui';

interface ServiceArea {
    code: string;
    name: string;
    lat: number;
    lng: number;
    radius_km: number;
    active: boolean;
}

const PATH = '/admin/instant/service-areas';

function EditModal({ area, onClose, onSaved }: { area: ServiceArea; onClose: () => void; onSaved: (a: ServiceArea) => void }) {
    const [form, setForm] = useState({ name: area.name, radius_km: String(area.radius_km), lat: String(area.lat), lng: String(area.lng) });
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const set = (k: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement>) => { setForm((f) => ({ ...f, [k]: e.target.value })); setError(''); };

    const save = async (e: React.FormEvent) => {
        e.preventDefault();
        const [radius, lat, lng] = [form.radius_km, form.lat, form.lng].map((s) => (s.trim() ? Number(s) : NaN));
        if (!form.name.trim()) return setError('Enter a name.');
        if (!(radius >= 1 && radius <= 200)) return setError('Enter a distance from 1 to 200 km.');
        if (!(Math.abs(lat) <= 90 && Math.abs(lng) <= 180)) return setError('Check the latitude and longitude of the centre.');
        setBusy(true);
        try {
            onSaved(await api.patch<unknown, ServiceArea>(`${PATH}/${area.code}`, { name: form.name, radius_km: radius, lat, lng }));
            notify.success('Service area saved');
        } catch (err) {
            setError((err as { message?: string })?.message || "Couldn't save. Try again.");
        } finally {
            setBusy(false);
        }
    };

    return (
        <AdminModal isOpen onClose={onClose} title={`Edit ${area.name}`}>
            <form onSubmit={save} noValidate className="space-y-5">
                <div>
                    <label htmlFor="sa-name" className={field.label}>Name</label>
                    <input id="sa-name" maxLength={80} value={form.name} onChange={set('name')} className={field.input} />
                </div>
                <div>
                    <label htmlFor="sa-radius" className={field.label}>Distance from the centre, in km</label>
                    <input id="sa-radius" inputMode="decimal" value={form.radius_km} onChange={set('radius_km')} className={field.input} />
                    <p className={field.hint}>Bookings are taken up to this far from the centre, in a straight line.</p>
                </div>
                <div className="grid grid-cols-2 gap-3">
                    <div>
                        <label htmlFor="sa-lat" className={field.label}>Centre latitude</label>
                        <input id="sa-lat" inputMode="text" value={form.lat} onChange={set('lat')} className={field.input} />
                    </div>
                    <div>
                        <label htmlFor="sa-lng" className={field.label}>Centre longitude</label>
                        <input id="sa-lng" inputMode="text" value={form.lng} onChange={set('lng')} className={field.input} />
                    </div>
                </div>
                {error && <p role="alert" className={field.error}>{error}</p>}
                <div className="flex justify-end">
                    <button type="submit" disabled={busy} className={btn.primary}>
                        {busy && <CircleNotchIcon size={16} className="animate-spin" aria-hidden="true" />}
                        Save changes
                    </button>
                </div>
            </form>
        </AdminModal>
    );
}

export default function ServiceAreasPage() {
    const [areas, setAreas] = useState<ServiceArea[] | null>(null);
    const [failed, setFailed] = useState(false);
    const [editing, setEditing] = useState<ServiceArea | null>(null);
    const [turningOff, setTurningOff] = useState<ServiceArea | null>(null);
    const [busy, setBusy] = useState(false);

    const load = useCallback(() => {
        setFailed(false);
        api.get<unknown, { data?: ServiceArea[] }>(PATH)
            .then((r) => setAreas(r?.data || []))
            .catch((err) => { setFailed(true); notify.error(err, "Couldn't load the service areas"); });
    }, []);
    useEffect(() => { load(); }, [load]);

    const put = (a: ServiceArea) => setAreas((prev) => prev && prev.map((x) => (x.code === a.code ? a : x)));

    const switchTo = async (a: ServiceArea, active: boolean) => {
        setBusy(true);
        try {
            put(await api.patch<unknown, ServiceArea>(`${PATH}/${a.code}`, { active }));
            notify.success(`${a.name} switched ${active ? 'on' : 'off'}`);
            setTurningOff(null);
        } catch (err) {
            notify.error(err, `Couldn't switch ${a.name} ${active ? 'on' : 'off'}`);
        } finally {
            setBusy(false);
        }
    };

    return (
        <div>
            <AdminPageHeader title="Service areas" description="Where Instant Milega takes bookings in the app" />

            <AdminPanel>
                {failed ? (
                    <EmptyState icon={MapPinAreaIcon} title="The service areas couldn't be loaded" action={<button type="button" onClick={load} className={btn.secondary}>Try again</button>} />
                ) : !areas ? (
                    <SkeletonRows rows={6} />
                ) : areas.length === 0 ? (
                    <EmptyState icon={MapPinAreaIcon} title="No service areas yet" description="Until there is one, bookings are taken everywhere." />
                ) : (
                    <div className={table.wrap}>
                        <table className={table.table}>
                            <thead>
                                <tr>
                                    <th className={table.th}>Area</th>
                                    <th className={`${table.th} text-right`}>Distance</th>
                                    <th className={table.th}>Centre</th>
                                    <th className={table.th}>Status</th>
                                    <th className={`${table.th} text-right`}><span className="sr-only">Actions</span></th>
                                </tr>
                            </thead>
                            <tbody>
                                {areas.map((a) => (
                                    <tr key={a.code} className={table.row}>
                                        <td className={`${table.td} font-medium text-km-heading`}>{a.name}</td>
                                        <td className={`${table.td} text-right font-inter tabular-nums whitespace-nowrap`}>{a.radius_km} km</td>
                                        <td className={`${table.td} text-km-text-secondary whitespace-nowrap`}>
                                            <a href={`https://www.google.com/maps?q=${a.lat},${a.lng}`} target="_blank" rel="noopener noreferrer" className="font-inter tabular-nums hover:text-km-link hover:underline">
                                                {a.lat.toFixed(4)}, {a.lng.toFixed(4)}
                                            </a>
                                        </td>
                                        <td className={table.td}><StatusBadge tone={a.active ? 'green' : 'neutral'}>{a.active ? 'On' : 'Off'}</StatusBadge></td>
                                        <td className={`${table.td} text-right`}>
                                            <RowMenu label={`Actions for ${a.name}`}>
                                                {() => (
                                                    <>
                                                        <MenuItem icon={PencilSimpleIcon} onClick={() => setEditing(a)}>Edit service area</MenuItem>
                                                        <MenuItem icon={PowerIcon} danger={a.active} onClick={() => (a.active ? setTurningOff(a) : switchTo(a, true))}>{a.active ? 'Switch off' : 'Switch on'}</MenuItem>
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
            </AdminPanel>

            {editing && <EditModal area={editing} onClose={() => setEditing(null)} onSaved={(a) => { put(a); setEditing(null); }} />}
            {turningOff && (
                <ConfirmDialog
                    title={`Switch off ${turningOff.name}?`}
                    description="New bookings there are refused straight away, unless another area also covers the address. Bookings already made carry on."
                    confirmLabel="Switch off"
                    busy={busy}
                    onCancel={() => setTurningOff(null)}
                    onConfirm={() => switchTo(turningOff, false)}
                />
            )}
        </div>
    );
}
