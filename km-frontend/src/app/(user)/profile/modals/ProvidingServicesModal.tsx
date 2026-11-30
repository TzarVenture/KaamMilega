'use client';

import React, { useState, useEffect } from 'react';
import { CircleNotchIcon, TrashIcon, WrenchIcon, XIcon } from '@phosphor-icons/react';
import api from '@/lib/axios';
import { notify } from "@/lib/notify";
import { useTranslations } from 'next-intl';

interface Props {
    isOpen: boolean;
    onClose: () => void;
    currentPrefs?: {
        is_providing?: boolean;
        services?: string[];
        hourly_rate?: number;
        currency?: string;
        description?: string;
    } | null;
    onSuccess: (updatedUser: Record<string, unknown>) => void;
}

const COMMON_SERVICES = [
    'AC Repair & Service', 'Electrical Wiring', 'Plumbing Maintenance',
    'Carpentry & Furniture', 'Painting & Waterproofing', 'Technical Mentorship',
    'Vehicle Mechanics', 'Welding & Fabrication'
];

// Stored values stay in English; each maps to a translation key for its label.
const SERVICE_SLUGS: Record<string, string> = {
    'AC Repair & Service': 'acRepair',
    'Electrical Wiring': 'electricalWiring',
    'Plumbing Maintenance': 'plumbing',
    'Carpentry & Furniture': 'carpentry',
    'Painting & Waterproofing': 'painting',
    'Technical Mentorship': 'mentorship',
    'Vehicle Mechanics': 'vehicleMechanics',
    'Welding & Fabrication': 'welding',
};

export const ProvidingServicesModal: React.FC<Props> = ({
    isOpen,
    onClose,
    currentPrefs,
    onSuccess,
}) => {
    const t = useTranslations('profileForms');
    const serviceLabel = (value: string) =>
        SERVICE_SLUGS[value] ? t(`services.option.${SERVICE_SLUGS[value]}`) : value;
    const [services, setServices] = useState<string[]>([]);
    const [serviceInput, setServiceInput] = useState('');
    const [hourlyRate, setHourlyRate] = useState<string>('');
    const [description, setDescription] = useState('');
    const [saving, setSaving] = useState(false);
    const [removing, setRemoving] = useState(false);

    useEffect(() => {
        if (isOpen) {
            setServices(currentPrefs?.services || []);
            setHourlyRate(currentPrefs?.hourly_rate ? String(currentPrefs.hourly_rate) : '');
            setDescription(currentPrefs?.description || '');
            setServiceInput('');
        }
    }, [isOpen, currentPrefs]);

    if (!isOpen) return null;

    const handleAddService = (val: string) => {
        const trimmed = val.trim();
        if (trimmed && !services.includes(trimmed)) {
            setServices([...services, trimmed]);
            setServiceInput('');
        }
    };

    const handleRemoveService = (s: string) => {
        setServices(services.filter((item) => item !== s));
    };

    const handleSave = async (e: React.FormEvent) => {
        e.preventDefault();
        if (services.length === 0) {
            notify.error(t('services.serviceRequired'));
            return;
        }

        const rateNum = hourlyRate ? parseFloat(hourlyRate) : 0;

        setSaving(true);
        try {
            const res = (await api.patch('/user/providing-services', {
                is_providing: true,
                services: services,
                hourly_rate: rateNum,
                currency: 'INR',
                description: description.trim(),
            })) as { user?: Record<string, unknown> };
            notify.success(t('services.saved'));
            if (res?.user) {
                onSuccess(res.user);
            }
            onClose();
        } catch (err: unknown) {
            const msg = err && typeof err === 'object' && 'message' in err ? String((err as { message: unknown }).message) : t('services.saveFailed');
            notify.error(msg);
        } finally {
            setSaving(false);
        }
    };

    const handleRemove = async () => {
        setRemoving(true);
        try {
            const res = (await api.patch('/user/providing-services', {
                is_providing: false,
                services: services,
                hourly_rate: hourlyRate ? parseFloat(hourlyRate) : 0,
                currency: 'INR',
                description: description.trim(),
            })) as { user?: Record<string, unknown> };
            notify.success(t('services.removed'));
            if (res?.user) {
                onSuccess(res.user);
            }
            onClose();
        } catch (err: unknown) {
            const msg = err && typeof err === 'object' && 'message' in err ? String((err as { message: unknown }).message) : t('services.updateFailed');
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
                        <WrenchIcon size={22} className="text-km-accent" aria-hidden="true" />
                        <div>
                            <h3 className="text-base font-bold text-slate-900">{t('services.title')}</h3>
                            <p className="text-xs text-slate-500 font-medium">{t('services.subtitle')}</p>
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
                    {/* Services Offered */}
                    <div>
                        <label className="block text-xs font-bold text-slate-700 mb-2">
                            {t('services.servicesLabel')}
                        </label>
                        <div className="flex gap-2 mb-2.5">
                            <input
                                type="text"
                                value={serviceInput}
                                onChange={(e) => setServiceInput(e.target.value)}
                                onKeyDown={(e) => {
                                    if (e.key === 'Enter') {
                                        e.preventDefault();
                                        handleAddService(serviceInput);
                                    }
                                }}
                                placeholder={t('services.servicePlaceholder')}
                                className="flex-1 px-4 py-2 text-xs font-semibold text-slate-900 border border-slate-200 rounded-xl outline-hidden focus:border-km-primary focus:ring-2 focus:ring-blue-100 transition-all placeholder:text-slate-400"
                            />
                            <button
                                type="button"
                                onClick={() => handleAddService(serviceInput)}
                                className="px-4 py-2 bg-slate-100 hover:bg-slate-200 text-slate-700 rounded-xl text-xs font-bold transition-colors cursor-pointer"
                            >
                                {t('common.add')}
                            </button>
                        </div>

                        {/* Selected Services Badges */}
                        <div className="flex flex-wrap gap-1.5 mb-2">
                            {services.map((s) => (
                                <span
                                    key={s}
                                    className="inline-flex items-center gap-1.5 px-3 py-1 bg-orange-50 text-orange-800 border border-orange-200 rounded-xl text-xs font-bold"
                                >
                                    <span>{serviceLabel(s)}</span>
                                    <button
                                        type="button"
                                        onClick={() => handleRemoveService(s)}
                                        className="hover:text-rose-500 cursor-pointer"
                                    >
                                        <XIcon weight="bold" size={12} />
                                    </button>
                                </span>
                            ))}
                        </div>

                        {/* Suggested Services */}
                        <div className="flex flex-wrap items-center gap-1.5 mt-2">
                            <span className="text-xs text-slate-400 font-bold mr-1">{t('services.suggestions')}</span>
                            {COMMON_SERVICES.filter((s) => !services.includes(s)).slice(0, 4).map((s) => (
                                <button
                                    key={s}
                                    type="button"
                                    onClick={() => handleAddService(s)}
                                    className="text-[11px] px-2.5 py-0.5 rounded-lg bg-slate-100 hover:bg-orange-50 text-slate-600 hover:text-orange-800 font-semibold transition-colors cursor-pointer"
                                >
                                    + {serviceLabel(s)}
                                </button>
                            ))}
                        </div>
                    </div>

                    {/* Hourly Rate / Starting Fee */}
                    <div>
                        <label className="block text-xs font-bold text-slate-700 mb-2">
                            {t('services.rateLabel')}
                        </label>
                        <div className="relative max-w-xs">
                            <span className="absolute left-3.5 top-1/2 -translate-y-1/2 text-slate-400 font-bold text-xs select-none">
                                ₹
                            </span>
                            <input
                                type="number"
                                min="0"
                                step="50"
                                value={hourlyRate}
                                onChange={(e) => setHourlyRate(e.target.value)}
                                placeholder="500"
                                className="w-full pl-8 pr-16 py-2 text-xs font-bold text-slate-900 border border-slate-200 rounded-xl outline-hidden focus:border-km-primary focus:ring-2 focus:ring-blue-100 transition-all placeholder:text-slate-400"
                            />
                            <span className="absolute right-3.5 top-1/2 -translate-y-1/2 text-slate-400 text-xs font-semibold select-none">
                                {t('services.perHour')}
                            </span>
                        </div>
                    </div>

                    {/* Service Description */}
                    <div>
                        <label className="block text-xs font-bold text-slate-700 mb-2">
                            {t('services.detailsLabel')}
                        </label>
                        <textarea
                            rows={3}
                            value={description}
                            onChange={(e) => setDescription(e.target.value)}
                            placeholder={t('services.detailsPlaceholder')}
                            className="w-full px-4 py-2.5 text-xs font-medium text-slate-900 border border-slate-200 rounded-xl outline-hidden focus:border-km-primary focus:ring-2 focus:ring-blue-100 transition-all placeholder:text-slate-400"
                        />
                    </div>

                    {/* Footer Actions */}
                    <div className="flex items-center justify-between pt-4 border-t border-slate-100">
                        {currentPrefs?.is_providing ? (
                            <button
                                type="button"
                                onClick={handleRemove}
                                disabled={removing || saving}
                                className="px-4 py-2.5 rounded-xl text-xs font-bold text-rose-600 hover:bg-rose-50 border border-rose-200 transition-colors cursor-pointer flex items-center gap-1.5 dark:text-rose-400"
                            >
                                {removing ? <CircleNotchIcon weight="bold" size={14} className="animate-spin" /> : <TrashIcon weight="bold" size={14} />}
                                <span>{t('services.removeServices')}</span>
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
                                disabled={saving || services.length === 0}
                                className="px-6 py-2.5 rounded-xl text-xs font-bold text-white bg-km-primary hover:bg-km-primary-dark transition-all shadow-xs disabled:opacity-50 cursor-pointer flex items-center gap-2"
                            >
                                {saving && <CircleNotchIcon weight="bold" size={14} className="animate-spin" />}
                                <span>{t('services.saveServices')}</span>
                            </button>
                        </div>
                    </div>
                </form>
            </div>
        </div>
    );
};
