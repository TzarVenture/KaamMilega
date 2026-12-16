'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslations } from 'next-intl';
import { CaretDownIcon, CheckIcon, FactoryIcon, MagnifyingGlassIcon } from '@phosphor-icons/react';
import type { Area } from '@/lib/api/locations';

interface Props {
    id?: string;
    areas: Area[];
    /** Ids of the chosen areas */
    selected: string[];
    /** Adds the area, or takes it away when it is already chosen */
    onToggle: (area: Area) => void;
    /** Text on the closed box */
    label: string;
    /** Looks like an empty box (nothing chosen) */
    empty: boolean;
    /** The first row, which clears the choice, e.g. "Any area" */
    clearLabel?: string;
    onClear?: () => void;
    /** Stay open so several can be picked */
    multiple?: boolean;
    invalid?: boolean;
    describedBy?: string;
}

/** A searchable list of a city's areas. Cities have up to 175, so the list is searched, not scrolled. */
export default function AreaPicker({ id, areas, selected, onToggle, label, empty, clearLabel, onClear, multiple, invalid, describedBy }: Props) {
    const t = useTranslations('areas');
    const [open, setOpen] = useState(false);
    const [q, setQ] = useState('');
    const ref = useRef<HTMLDivElement>(null);
    const button = useRef<HTMLButtonElement>(null);
    const panel = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!open) return;
        // Near the bottom of a dialog or page the list would open out of view: bring all of it in
        panel.current?.scrollIntoView({ block: 'nearest' });
        const onDown = (e: MouseEvent) => { if (!ref.current?.contains(e.target as Node)) setOpen(false); };
        document.addEventListener('mousedown', onDown);
        return () => document.removeEventListener('mousedown', onDown);
    }, [open]);

    const shown = useMemo(() => {
        const s = q.trim().toLowerCase();
        return s ? areas.filter((a) => a.name.toLowerCase().includes(s)) : areas;
    }, [areas, q]);

    const close = () => { setOpen(false); setQ(''); button.current?.focus(); };
    const row = 'flex min-h-10 w-full cursor-pointer items-center justify-between gap-2 px-3.5 py-2 text-left text-sm hover:bg-km-surface focus-visible:bg-km-surface focus-visible:outline-hidden';

    return (
        <div
            ref={ref}
            className="relative w-full"
            onKeyDown={(e) => {
                if (e.key !== 'Escape' || !open) return;
                e.stopPropagation(); // closes the list, not the dialog around it
                close();
            }}
        >
            <button
                ref={button}
                id={id}
                type="button"
                onClick={() => setOpen((o) => !o)}
                aria-haspopup="listbox"
                aria-expanded={open}
                aria-describedby={describedBy}
                className={`flex h-11 w-full cursor-pointer items-center gap-2 rounded-xl border bg-km-surface-card px-3.5 text-left text-sm text-km-text-primary outline-hidden transition-colors focus-visible:border-km-link ${invalid ? 'border-red-500' : 'border-km-border'}`}
            >
                <FactoryIcon size={18} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
                <span className={`min-w-0 flex-1 truncate ${empty ? 'text-km-text-secondary' : ''}`}>{label}</span>
                <CaretDownIcon size={14} className="shrink-0 text-km-text-secondary" aria-hidden="true" />
            </button>
            {open && (
                <div ref={panel} className="absolute left-0 right-0 top-full z-30 mt-1.5 scroll-mb-20 overflow-hidden rounded-xl border border-km-border bg-km-surface-card shadow-lg">
                    <div className="relative border-b border-km-border p-2">
                        <MagnifyingGlassIcon size={16} className="absolute left-5 top-1/2 -translate-y-1/2 text-km-text-secondary" aria-hidden="true" />
                        <input
                            autoFocus
                            value={q}
                            onChange={(e) => setQ(e.target.value)}
                            onKeyDown={(e) => {
                                if (e.key !== 'Enter') return;
                                e.preventDefault(); // never sends the form around it
                                if (q.trim() && shown.length) {
                                    onToggle(shown[0]);
                                    if (multiple) setQ('');
                                    else close();
                                }
                            }}
                            placeholder={t('search')}
                            aria-label={t('search')}
                            className="h-10 w-full rounded-lg border border-km-border bg-km-surface pl-9 pr-3 text-sm text-km-text-primary outline-hidden focus:border-km-link"
                        />
                    </div>
                    <div role="listbox" aria-multiselectable={multiple || undefined} aria-label={t('label')} className="max-h-60 overflow-y-auto py-1">
                        {clearLabel && onClear && !q.trim() && (
                            <button type="button" role="option" aria-selected={selected.length === 0} onClick={() => { onClear(); close(); }} className={`${row} text-km-text-secondary`}>
                                {clearLabel}
                            </button>
                        )}
                        {shown.map((a) => {
                            const on = selected.includes(a.id);
                            return (
                                <button key={a.id} type="button" role="option" aria-selected={on} onClick={() => { onToggle(a); if (!multiple) close(); }} className={`${row} ${on ? 'font-semibold text-km-link' : 'text-km-text-primary'}`}>
                                    <span className="min-w-0 break-words">{a.name}</span>
                                    {on && <CheckIcon size={16} weight="bold" className="shrink-0" aria-hidden="true" />}
                                </button>
                            );
                        })}
                        {shown.length === 0 && <p className="px-3.5 py-3 text-sm text-km-text-secondary">{t('none')}</p>}
                    </div>
                </div>
            )}
        </div>
    );
}
