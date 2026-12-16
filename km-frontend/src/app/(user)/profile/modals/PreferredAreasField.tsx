'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';
import { XIcon } from '@phosphor-icons/react';
import AreaPicker from '@/components/km/AreaPicker';
import { MAX_PREFERRED_AREAS, findCity, useAreas, useCities, type PreferredArea } from '@/lib/api/locations';

interface Props {
    /** The city typed on the profile: its areas show first */
    homeCity: string;
    value: PreferredArea[];
    onChange: (next: PreferredArea[]) => void;
}

/** Where the member wants to work, down to the industrial area or sector. Areas from several cities can be mixed. */
export default function PreferredAreasField({ homeCity, value, onChange }: Props) {
    const t = useTranslations('areas');
    const { list: cities } = useCities();
    const [pickedCity, setPickedCity] = useState('');
    const city = cities.find((c) => c.id === pickedCity) || findCity(cities, homeCity) || cities.find((c) => c.id === value[0]?.city_id);
    const { list: areas, loading } = useAreas(city?.id);
    const full = value.length >= MAX_PREFERRED_AREAS;

    if (!cities.length) return null;

    return (
        <div className="space-y-2">
            <p id="preferred-areas-label" className="text-sm text-gray-600">{t('preferred')}</p>
            <div className="grid gap-2 sm:grid-cols-2" role="group" aria-labelledby="preferred-areas-label">
                <select
                    aria-label={t('city')}
                    value={city?.id || ''}
                    onChange={(e) => setPickedCity(e.target.value)}
                    className="h-11 w-full cursor-pointer rounded-xl border border-km-border bg-km-surface-card px-3.5 text-sm text-km-text-primary outline-hidden focus:border-km-link"
                >
                    <option value="" disabled>{t('chooseCity')}</option>
                    {cities.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                </select>
                {city && !loading && (areas.length > 0 ? (
                    <AreaPicker
                        key={city.id}
                        areas={areas}
                        selected={value.map((v) => v.area_id)}
                        onToggle={(a) => {
                            if (value.some((v) => v.area_id === a.id)) onChange(value.filter((v) => v.area_id !== a.id));
                            else if (!full) onChange([...value, { area_id: a.id, name: a.name, city_id: a.city_id, city_name: city.name }]);
                        }}
                        label={t('add')}
                        empty
                        multiple
                        describedBy="preferred-areas-hint"
                    />
                ) : <p className="self-center text-sm text-km-text-secondary">{t('cityHasNone')}</p>)}
            </div>
            {value.length > 0 && (
                <ul className="flex flex-wrap gap-2">
                    {value.map((v) => (
                        <li key={v.area_id}>
                            <button
                                type="button"
                                onClick={() => onChange(value.filter((x) => x.area_id !== v.area_id))}
                                aria-label={t('remove', { name: v.name })}
                                className="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-full border border-km-border bg-km-surface pl-3 pr-2 text-sm text-km-text-primary hover:border-km-link"
                            >
                                <span className="break-words text-left">{v.name}, {v.city_name}</span>
                                <XIcon size={14} aria-hidden="true" className="shrink-0" />
                            </button>
                        </li>
                    ))}
                </ul>
            )}
            <p id="preferred-areas-hint" className="text-xs text-gray-500">{full ? t('full', { count: MAX_PREFERRED_AREAS }) : t('hint')}</p>
        </div>
    );
}
