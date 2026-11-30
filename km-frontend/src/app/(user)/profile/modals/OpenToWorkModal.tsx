'use client';

import React, { useState, useEffect } from 'react';
import { BriefcaseIcon, CheckIcon, CircleNotchIcon, MapPinIcon, TrashIcon, XIcon } from '@phosphor-icons/react';
import api from '@/lib/axios';
import { notify } from "@/lib/notify";
import { useTranslations } from 'next-intl';

interface Props {
    isOpen: boolean;
    onClose: () => void;
    currentPrefs?: {
        is_open?: boolean;
        job_titles?: string[];
        job_types?: string[];
        locations?: string[];
        visibility?: string;
    } | null;
    onSuccess: (updatedUser: Record<string, unknown>) => void;
}

const COMMON_TITLES = [
    'Electrician', 'Technician', 'Full Stack Developer', 'Plumber',
    'Driver', 'Delivery Executive', 'Sales Associate', 'AC Mechanic'
];

// Stored values stay in English; each maps to a translation key for its label.
const TITLE_SLUGS: Record<string, string> = {
    'Electrician': 'electrician',
    'Technician': 'technician',
    'Full Stack Developer': 'fullStackDeveloper',
    'Plumber': 'plumber',
    'Driver': 'driver',
    'Delivery Executive': 'deliveryExecutive',
    'Sales Associate': 'salesAssociate',
    'AC Mechanic': 'acMechanic',
};

const JOB_TYPES = ['Full-time', 'Part-time', 'Contract', 'Freelance', 'Hourly'];

const JOB_TYPE_SLUGS: Record<string, string> = {
    'Full-time': 'fullTime',
    'Part-time': 'partTime',
    'Contract': 'contract',
    'Freelance': 'freelance',
    'Hourly': 'hourly',
};

export const OpenToWorkModal: React.FC<Props> = ({
    isOpen,
    onClose,
    currentPrefs,
    onSuccess,
}) => {
    const t = useTranslations('profileForms');
    const titleLabel = (value: string) =>
        TITLE_SLUGS[value] ? t(`openToWork.titleOption.${TITLE_SLUGS[value]}`) : value;
    const jobTypeLabel = (value: string) =>
        JOB_TYPE_SLUGS[value] ? t(`openToWork.jobType.${JOB_TYPE_SLUGS[value]}`) : value;
    const [titles, setTitles] = useState<string[]>([]);
    const [titleInput, setTitleInput] = useState('');
    const [jobTypes, setJobTypes] = useState<string[]>([]);
    const [locations, setLocations] = useState<string[]>([]);
    const [locationInput, setLocationInput] = useState('');
    const [visibility, setVisibility] = useState<'all' | 'recruiters'>('all');
    const [saving, setSaving] = useState(false);
    const [removing, setRemoving] = useState(false);

    useEffect(() => {
        if (isOpen) {
            setTitles(currentPrefs?.job_titles || []);
            setJobTypes(currentPrefs?.job_types || ['Full-time']);
            setLocations(currentPrefs?.locations || []);
            setVisibility(currentPrefs?.visibility === 'recruiters' ? 'recruiters' : 'all');
            setTitleInput('');
            setLocationInput('');
        }
    }, [isOpen, currentPrefs]);

    if (!isOpen) return null;

    const handleAddTitle = (val: string) => {
        const trimmed = val.trim();
        if (trimmed && !titles.includes(trimmed)) {
            setTitles([...titles, trimmed]);
            setTitleInput('');
        }
    };

    const handleRemoveTitle = (title: string) => {
        setTitles(titles.filter((item) => item !== title));
    };

    const handleToggleJobType = (jt: string) => {
        if (jobTypes.includes(jt)) {
            setJobTypes(jobTypes.filter((item) => item !== jt));
        } else {
            setJobTypes([...jobTypes, jt]);
        }
    };

    const handleAddLocation = (val: string) => {
        const trimmed = val.trim();
        if (trimmed && !locations.includes(trimmed)) {
            setLocations([...locations, trimmed]);
            setLocationInput('');
        }
    };

    const handleRemoveLocation = (loc: string) => {
        setLocations(locations.filter((item) => item !== loc));
    };

    const handleSave = async (e: React.FormEvent) => {
        e.preventDefault();
        if (titles.length === 0) {
            notify.error(t('openToWork.titleRequired'));
            return;
        }

        setSaving(true);
        try {
            const res = (await api.patch('/user/open-to-work', {
                is_open: true,
                job_titles: titles,
                job_types: jobTypes,
                locations: locations,
                visibility: visibility,
            })) as { user?: Record<string, unknown> };
            notify.success(t('openToWork.saved'));
            if (res?.user) {
                onSuccess(res.user);
            }
            onClose();
        } catch (err: unknown) {
            const msg = err && typeof err === 'object' && 'message' in err ? String((err as { message: unknown }).message) : t('openToWork.saveFailed');
            notify.error(msg);
        } finally {
            setSaving(false);
        }
    };

    const handleRemove = async () => {
        setRemoving(true);
        try {
            const res = (await api.patch('/user/open-to-work', {
                is_open: false,
                job_titles: titles,
                job_types: jobTypes,
                locations: locations,
                visibility: visibility,
            })) as { user?: Record<string, unknown> };
            notify.success(t('openToWork.removed'));
            if (res?.user) {
                onSuccess(res.user);
            }
            onClose();
        } catch (err: unknown) {
            const msg = err && typeof err === 'object' && 'message' in err ? String((err as { message: unknown }).message) : t('openToWork.updateFailed');
            notify.error(msg);
        } finally {
            setRemoving(false);
        }
    };

    return (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-km-ink/60 font-sans">
            <div 
                className="bg-km-surface-card rounded-3xl max-w-xl w-full shadow-2xl border border-slate-200 overflow-hidden transform transition-all animate-in fade-in zoom-in-95 duration-200 max-h-[90vh] flex flex-col"
                onClick={(e) => e.stopPropagation()}
            >
                {/* Header */}
                <div className="px-6 py-5 border-b border-slate-100 flex items-center justify-between bg-slate-50/50 shrink-0">
                    <div className="flex items-center gap-2.5">
                        <BriefcaseIcon size={22} className="text-km-heading" aria-hidden="true" />
                        <div>
                            <h3 className="text-base font-bold text-slate-900">{t('openToWork.title')}</h3>
                            <p className="text-xs text-slate-500 font-medium">{t('openToWork.subtitle')}</p>
                        </div>
                    </div>
                    <button 
                        onClick={onClose}
                        className="w-8 h-8 rounded-full flex items-center justify-center text-slate-400 hover:text-slate-700 hover:bg-slate-100 transition-colors cursor-pointer"
                        aria-label={t('common.close')}
                    >
                        <XIcon weight="bold" size={18} />
                    </button>
                </div>

                {/* Form Body */}
                <form onSubmit={handleSave} className="p-6 overflow-y-auto space-y-6 flex-1">
                    {/* Job Titles */}
                    <div>
                        <label className="block text-xs font-bold text-slate-700 mb-2">
                            {t('openToWork.jobTitles')}
                        </label>
                        <div className="flex gap-2 mb-2.5">
                            <input
                                type="text"
                                value={titleInput}
                                onChange={(e) => setTitleInput(e.target.value)}
                                onKeyDown={(e) => {
                                    if (e.key === 'Enter') {
                                        e.preventDefault();
                                        handleAddTitle(titleInput);
                                    }
                                }}
                                placeholder={t('openToWork.titlePlaceholder')}
                                className="flex-1 px-4 py-2 text-xs font-semibold text-slate-900 border border-slate-200 rounded-xl outline-hidden focus:border-km-primary focus:ring-2 focus:ring-blue-100 transition-all placeholder:text-slate-400"
                            />
                            <button
                                type="button"
                                onClick={() => handleAddTitle(titleInput)}
                                className="px-4 py-2 bg-slate-100 hover:bg-slate-200 text-slate-700 rounded-xl text-xs font-bold transition-colors cursor-pointer"
                            >
                                {t('common.add')}
                            </button>
                        </div>

                        {/* Selected Title Badges */}
                        <div className="flex flex-wrap gap-1.5 mb-2">
                            {titles.map((title) => (
                                <span
                                    key={title}
                                    className="inline-flex items-center gap-1.5 px-3 py-1 bg-blue-50 text-km-heading border border-blue-200 rounded-xl text-xs font-bold"
                                >
                                    <span>{titleLabel(title)}</span>
                                    <button
                                        type="button"
                                        onClick={() => handleRemoveTitle(title)}
                                        className="hover:text-rose-500 cursor-pointer"
                                    >
                                        <XIcon weight="bold" size={12} />
                                    </button>
                                </span>
                            ))}
                        </div>

                        {/* Suggested Titles */}
                        <div className="flex flex-wrap items-center gap-1.5 mt-2">
                            <span className="text-xs text-slate-400 font-bold mr-1">{t('openToWork.suggestions')}</span>
                            {COMMON_TITLES.filter((title) => !titles.includes(title)).slice(0, 4).map((title) => (
                                <button
                                    key={title}
                                    type="button"
                                    onClick={() => handleAddTitle(title)}
                                    className="text-[11px] px-2.5 py-0.5 rounded-lg bg-slate-100 hover:bg-blue-50 text-slate-600 hover:text-km-heading font-semibold transition-colors cursor-pointer"
                                >
                                    + {titleLabel(title)}
                                </button>
                            ))}
                        </div>
                    </div>

                    {/* Job Types */}
                    <div>
                        <label className="block text-xs font-bold text-slate-700 mb-2">
                            {t('openToWork.jobTypes')}
                        </label>
                        <div className="flex flex-wrap gap-2">
                            {JOB_TYPES.map((jt) => {
                                const selected = jobTypes.includes(jt);
                                return (
                                    <button
                                        key={jt}
                                        type="button"
                                        onClick={() => handleToggleJobType(jt)}
                                        className={`px-3.5 py-1.5 rounded-xl text-xs font-bold border transition-all cursor-pointer flex items-center gap-1.5 ${
                                            selected
                                                ? 'bg-km-primary text-white border-km-primary shadow-2xs'
                                                : 'bg-km-surface-card text-slate-700 border-slate-200 hover:border-slate-300'
                                        }`}
                                    >
                                        {selected && <CheckIcon weight="bold" size={12} />}
                                        <span>{jobTypeLabel(jt)}</span>
                                    </button>
                                );
                            })}
                        </div>
                    </div>

                    {/* Target Locations */}
                    <div>
                        <label className="block text-xs font-bold text-slate-700 mb-2">
                            {t('openToWork.locations')}
                        </label>
                        <div className="flex gap-2 mb-2">
                            <input
                                type="text"
                                value={locationInput}
                                onChange={(e) => setLocationInput(e.target.value)}
                                onKeyDown={(e) => {
                                    if (e.key === 'Enter') {
                                        e.preventDefault();
                                        handleAddLocation(locationInput);
                                    }
                                }}
                                placeholder={t('openToWork.locationPlaceholder')}
                                className="flex-1 px-4 py-2 text-xs font-semibold text-slate-900 border border-slate-200 rounded-xl outline-hidden focus:border-km-primary focus:ring-2 focus:ring-blue-100 transition-all placeholder:text-slate-400"
                            />
                            <button
                                type="button"
                                onClick={() => handleAddLocation(locationInput)}
                                className="px-4 py-2 bg-slate-100 hover:bg-slate-200 text-slate-700 rounded-xl text-xs font-bold transition-colors cursor-pointer"
                            >
                                {t('common.add')}
                            </button>
                        </div>
                        <div className="flex flex-wrap gap-1.5">
                            {locations.map((loc) => (
                                <span
                                    key={loc}
                                    className="inline-flex items-center gap-1.5 px-3 py-1 bg-slate-100 text-slate-700 border border-slate-200 rounded-xl text-xs font-bold"
                                >
                                    <MapPinIcon weight="bold" size={11} className="text-km-heading" />
                                    <span>{loc}</span>
                                    <button
                                        type="button"
                                        onClick={() => handleRemoveLocation(loc)}
                                        className="hover:text-rose-500 cursor-pointer ml-1"
                                    >
                                        <XIcon weight="bold" size={12} />
                                    </button>
                                </span>
                            ))}
                        </div>
                    </div>

                    {/* Visibility Preference */}
                    <div>
                        <label className="block text-xs font-bold text-slate-700 mb-2">
                            {t('openToWork.visibility')}
                        </label>
                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                            <label
                                className={`p-3.5 rounded-2xl border cursor-pointer transition-all flex flex-col justify-between ${
                                    visibility === 'all'
                                        ? 'border-km-primary bg-blue-50/50 ring-1 ring-km-primary'
                                        : 'border-slate-200 hover:border-slate-300'
                                }`}
                            >
                                <div className="flex items-center justify-between mb-1.5">
                                    <span className="text-xs font-bold text-slate-900">{t('openToWork.visibilityAll')}</span>
                                    <input
                                        type="radio"
                                        name="visibility"
                                        value="all"
                                        checked={visibility === 'all'}
                                        onChange={() => setVisibility('all')}
                                        className="accent-km-primary"
                                    />
                                </div>
                                <p className="text-[11px] text-slate-500 font-medium">
                                    {t('openToWork.visibilityAllText')}
                                </p>
                            </label>

                            <label
                                className={`p-3.5 rounded-2xl border cursor-pointer transition-all flex flex-col justify-between ${
                                    visibility === 'recruiters'
                                        ? 'border-km-primary bg-blue-50/50 ring-1 ring-km-primary'
                                        : 'border-slate-200 hover:border-slate-300'
                                }`}
                            >
                                <div className="flex items-center justify-between mb-1.5">
                                    <span className="text-xs font-bold text-slate-900">{t('openToWork.visibilityRecruiters')}</span>
                                    <input
                                        type="radio"
                                        name="visibility"
                                        value="recruiters"
                                        checked={visibility === 'recruiters'}
                                        onChange={() => setVisibility('recruiters')}
                                        className="accent-km-primary"
                                    />
                                </div>
                                <p className="text-[11px] text-slate-500 font-medium">
                                    {t('openToWork.visibilityRecruitersText')}
                                </p>
                            </label>
                        </div>
                    </div>

                    {/* Footer Actions */}
                    <div className="flex items-center justify-between pt-4 border-t border-slate-100">
                        {currentPrefs?.is_open ? (
                            <button
                                type="button"
                                onClick={handleRemove}
                                disabled={removing || saving}
                                className="px-4 py-2.5 rounded-xl text-xs font-bold text-rose-600 hover:bg-rose-50 border border-rose-200 transition-colors cursor-pointer flex items-center gap-1.5 dark:text-rose-400"
                            >
                                {removing ? <CircleNotchIcon weight="bold" size={14} className="animate-spin" /> : <TrashIcon weight="bold" size={14} />}
                                <span>{t('openToWork.removeStatus')}</span>
                            </button>
                        ) : <div />}

                        <div className="flex items-center gap-2.5">
                            <button
                                type="button"
                                onClick={onClose}
                                className="px-5 py-2.5 rounded-xl text-xs font-bold text-slate-600 hover:bg-slate-100 transition-colors cursor-pointer"
                            >
                                {t('common.cancel')}
                            </button>
                            <button
                                type="submit"
                                disabled={saving || titles.length === 0}
                                className="px-6 py-2.5 rounded-xl text-xs font-bold text-white bg-km-primary hover:bg-km-primary-dark transition-all shadow-xs disabled:opacity-50 cursor-pointer flex items-center gap-2"
                            >
                                {saving && <CircleNotchIcon weight="bold" size={14} className="animate-spin" />}
                                <span>{t('openToWork.savePreferences')}</span>
                            </button>
                        </div>
                    </div>
                </form>
            </div>
        </div>
    );
};
