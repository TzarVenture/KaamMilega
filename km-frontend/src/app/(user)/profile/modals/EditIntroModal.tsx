import React, { useState, useEffect } from 'react';
import ModalWrapper from '@/components/ui/ModalWrapper';
import api from '@/lib/axios';
import { notify } from "@/lib/notify";
import { useTranslations } from 'next-intl';
import PreferredAreasField from './PreferredAreasField';
import { savePreferredAreas, type PreferredArea } from '@/lib/api/locations';

interface EditIntroModalProps {
    isOpen: boolean;
    onClose: () => void;
    user: any;
    onSuccess: (updatedUser: any) => void;
}

const EditIntroModal = ({ isOpen, onClose, user, onSuccess }: EditIntroModalProps) => {
    const t = useTranslations('profileForms');
    const [formData, setFormData] = useState({
        first_name: '',
        last_name: '',
        additional_name: '',
        pronouns: '',
        headline: '',
        city: '',
    });
    // City suggestions for the box (any city can still be typed)
    const [cities, setCities] = useState<string[]>([]);
    const [areas, setAreas] = useState<PreferredArea[]>([]);
    const [loading, setLoading] = useState(false);

    useEffect(() => {
        if (user && isOpen) {
            setFormData({
                first_name: user.first_name || '',
                last_name: user.last_name || '',
                additional_name: user.additional_name || '',
                pronouns: user.pronouns || '',
                headline: user.headline || '',
                city: user.city || '',
            });
            setAreas(user.preferred_areas || []);
        }
    }, [user, isOpen]);

    useEffect(() => {
        if (!isOpen || cities.length) return;
        (api.get('/cities') as Promise<{ name?: string }[] | { data?: { name?: string }[] }>)
            .then((res) => {
                const list = Array.isArray(res) ? res : res?.data || [];
                setCities(list.map((c) => c.name || '').filter(Boolean));
            })
            .catch(() => {});
    }, [isOpen, cities.length]);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setLoading(true);
        try {
            const response = (await api.patch('/user/profile', { ...formData, city: formData.city.trim() })) as Record<string, unknown>;
            onSuccess(response); // saved already, even if the areas fail below
            const ids = areas.map((a) => a.area_id);
            const before = ((user.preferred_areas || []) as PreferredArea[]).map((a) => a.area_id);
            if (ids.join() !== before.join()) {
                const saved = await savePreferredAreas(ids);
                onSuccess({ ...response, preferred_areas: saved.preferred_areas });
            }
            onClose();
            notify.success(t('intro.saved'));
        } catch (error) {
            console.error('Failed to update intro:', error);
            notify.error(error, t('intro.saveFailed'));
        } finally {
            setLoading(false);
        }
    };

    return (
        <ModalWrapper isOpen={isOpen} onClose={onClose} title={t('intro.title')}>
            <form onSubmit={handleSubmit} className="space-y-6">
                <p className="text-xs text-gray-500 font-medium">{t('intro.requiredNote')}</p>

                {/* Name Row */}
                <div className="grid grid-cols-2 gap-4">
                    <div className="space-y-1">
                        <label className="text-sm text-gray-600">{t('intro.firstName')}*</label>
                        <input
                            type="text"
                            required
                            value={formData.first_name}
                            className="w-full border border-gray-300 rounded-xl p-2.5 focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none transition-all"
                            onChange={(e) => setFormData({ ...formData, first_name: e.target.value })}
                        />
                    </div>
                    <div className="space-y-1">
                        <label className="text-sm text-gray-600">{t('intro.lastName')}*</label>
                        <input
                            type="text"
                            required
                            value={formData.last_name}
                            className="w-full border border-gray-300 rounded-xl p-2.5 focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none transition-all"
                            onChange={(e) => setFormData({ ...formData, last_name: e.target.value })}
                        />
                    </div>
                </div>

                {/* Additional Name */}
                <div className="space-y-1">
                    <label className="text-sm text-gray-600">{t('intro.additionalName')}</label>
                    <input
                        type="text"
                        value={formData.additional_name}
                        className="w-full border border-gray-300 rounded-xl p-2.5 focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none transition-all"
                        onChange={(e) => setFormData({ ...formData, additional_name: e.target.value })}
                    />
                </div>

                {/* Pronouns */}
                <div className="space-y-1">
                    <label className="text-sm text-gray-600">{t('intro.pronouns')}</label>
                    <select
                        className="w-full border border-gray-300 rounded-xl p-2.5 bg-km-surface-card focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none appearance-none cursor-pointer"
                        value={formData.pronouns}
                        onChange={(e) => setFormData({ ...formData, pronouns: e.target.value })}
                    >
                        <option value="">{t('intro.pronounsSelect')}</option>
                        <option value="he/him">{t('intro.heHim')}</option>
                        <option value="she/her">{t('intro.sheHer')}</option>
                        <option value="they/them">{t('intro.theyThem')}</option>
                    </select>
                    <p className="text-xs text-gray-500 pt-1">
                        {t('intro.pronounsHelp')} <span className="text-km-heading font-semibold cursor-pointer hover:underline">{t('intro.pronounsLearnMore')}</span>
                    </p>
                </div>

                {/* Headline */}
                <div className="space-y-1">
                    <label className="text-sm text-gray-600">{t('intro.headline')}*</label>
                    <textarea
                        required
                        rows={2}
                        value={formData.headline}
                        className="w-full border border-gray-300 rounded-xl p-2.5 focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none transition-all resize-none"
                        onChange={(e) => setFormData({ ...formData, headline: e.target.value })}
                    />
                </div>

                {/* City: where the member wants to work; used for job matches and the profile score */}
                <div className="space-y-1">
                    <label htmlFor="intro-city" className="text-sm text-gray-600">{t('intro.city')}</label>
                    <input
                        id="intro-city"
                        type="text"
                        list="intro-city-list"
                        autoComplete="address-level2"
                        value={formData.city}
                        placeholder={t('intro.cityPlaceholder')}
                        className="w-full border border-gray-300 rounded-xl p-2.5 focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none transition-all"
                        onChange={(e) => setFormData({ ...formData, city: e.target.value })}
                    />
                    <datalist id="intro-city-list">
                        {[...new Set(cities)].map((c) => <option key={c} value={c} />)}
                    </datalist>
                </div>

                <PreferredAreasField homeCity={formData.city} value={areas} onChange={setAreas} />

                {/* Footer Action */}
                <div className="flex justify-end pt-4 border-t border-gray-100">
                    <button
                        type="submit"
                        disabled={loading}
                        className="bg-km-primary hover:bg-km-primary-dark text-white font-semibold py-2.5 px-6 rounded-xl transition-colors shadow-sm disabled:opacity-50"
                    >
                        {loading ? t('common.saving') : t('common.save')}
                    </button>
                </div>
            </form>
        </ModalWrapper>
    );
};

export default EditIntroModal;