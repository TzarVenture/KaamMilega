'use client';
import { useState, useEffect } from 'react';
import api from '@/lib/axios';
import ModalWrapper from '@/components/ui/ModalWrapper';
import { notify } from "@/lib/notify";
import { useTranslations } from 'next-intl';

interface ExperienceModalProps {
    isOpen: boolean;
    onClose: () => void;
    onSuccess: (updatedUser: any) => void;
    experienceToEdit?: any;
}

const ExperienceModal = ({ isOpen, onClose, onSuccess, experienceToEdit }: ExperienceModalProps) => {
    const t = useTranslations('profileForms');
    const [formData, setFormData] = useState({
        title: '',
        employment_type: 'Full-time',
        company_name: '',
        location: '',
        start_date: '',
        end_date: '',
        description: '',
        skills: [] as string[]
    });
    const [loading, setLoading] = useState(false);

    useEffect(() => {
        if (experienceToEdit) {
            setFormData({
                title: experienceToEdit.title || '',
                employment_type: experienceToEdit.employment_type || 'Full-time',
                company_name: experienceToEdit.company_name || '',
                location: experienceToEdit.location || '',
                start_date: experienceToEdit.start_date || '',
                end_date: experienceToEdit.end_date || '',
                description: experienceToEdit.description || '',
                skills: Array.isArray(experienceToEdit.skills) ? experienceToEdit.skills : []
            });
        } else {
            setFormData({
                title: '',
                employment_type: 'Full-time',
                company_name: '',
                location: '',
                start_date: '',
                end_date: '',
                description: '',
                skills: []
            });
        }
    }, [experienceToEdit, isOpen]);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setLoading(true);
        try {
            let response;
            if (experienceToEdit?.id) {
                response = await api.put(`/user/experience/${experienceToEdit.id}`, formData);
            } else {
                response = await api.post('/user/experience', formData);
            }
            onSuccess(response);
            onClose();
            notify.success(t('experience.saved'));
        } catch (error) {
            console.error("Failed to save experience:", error);
            notify.error(error, t('experience.saveFailed'));
        } finally {
            setLoading(false);
        }
    };

    // value is sent to the server as is; only the label is translated
    const empTypes = [
        { value: 'Full-time', key: 'fullTime' },
        { value: 'Part-time', key: 'partTime' },
        { value: 'Self-employed', key: 'selfEmployed' },
        { value: 'Freelance', key: 'freelance' },
        { value: 'Internship', key: 'internship' },
        { value: 'Contract', key: 'contract' },
    ] as const;

    return (
        <ModalWrapper isOpen={isOpen} onClose={onClose} title={experienceToEdit ? t('experience.editTitle') : t('experience.addTitle')}>
            <form onSubmit={handleSubmit} className="space-y-4">
                <div>
                    <label className="block text-sm font-medium text-gray-700 mb-1">{t('experience.jobTitle')}</label>
                    <input
                        type="text"
                        required
                        placeholder={t('experience.titlePlaceholder')}
                        className="w-full px-4 py-2 border border-gray-200 rounded-xl focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none"
                        value={formData.title}
                        onChange={(e) => setFormData({ ...formData, title: e.target.value })}
                    />
                </div>

                <div>
                    <label className="block text-sm font-medium text-gray-700 mb-1">{t('experience.employmentType')}</label>
                    <select
                        className="w-full px-4 py-2 border border-gray-200 rounded-xl focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none bg-km-surface-card font-medium"
                        value={formData.employment_type}
                        onChange={(e) => setFormData({ ...formData, employment_type: e.target.value })}
                    >
                        {empTypes.map(type => <option key={type.value} value={type.value}>{t(`experience.types.${type.key}`)}</option>)}
                    </select>
                </div>

                <div>
                    <label className="block text-sm font-medium text-gray-700 mb-1">{t('experience.companyName')}</label>
                    <input
                        type="text"
                        required
                        placeholder={t('experience.companyPlaceholder')}
                        className="w-full px-4 py-2 border border-gray-200 rounded-xl focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none"
                        value={formData.company_name}
                        onChange={(e) => setFormData({ ...formData, company_name: e.target.value })}
                    />
                </div>

                <div>
                    <label className="block text-sm font-medium text-gray-700 mb-1">{t('experience.location')}</label>
                    <input
                        type="text"
                        placeholder={t('experience.locationPlaceholder')}
                        className="w-full px-4 py-2 border border-gray-200 rounded-xl focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none"
                        value={formData.location}
                        onChange={(e) => setFormData({ ...formData, location: e.target.value })}
                    />
                </div>

                <div className="grid grid-cols-2 gap-4">
                    <div>
                        <label className="block text-sm font-medium text-gray-700 mb-1">{t('common.startDate')}</label>
                        <input
                            type="month"
                            required
                            className="w-full px-4 py-2 border border-gray-200 rounded-xl focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none"
                            value={formData.start_date}
                            onChange={(e) => setFormData({ ...formData, start_date: e.target.value })}
                        />
                    </div>
                    <div>
                        <label className="block text-sm font-medium text-gray-700 mb-1">{t('experience.endDatePresent')}</label>
                        <input
                            type="month"
                            className="w-full px-4 py-2 border border-gray-200 rounded-xl focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none"
                            value={formData.end_date}
                            onChange={(e) => setFormData({ ...formData, end_date: e.target.value })}
                        />
                    </div>
                </div>

                <div>
                    <label className="block text-sm font-medium text-gray-700 mb-1">{t('experience.description')}</label>
                    <textarea
                        rows={3}
                        placeholder={t('experience.descriptionPlaceholder')}
                        className="w-full px-4 py-2 border border-gray-200 rounded-xl focus:ring-2 focus:ring-km-primary/20 focus:border-km-primary outline-none resize-none"
                        value={formData.description}
                        onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                    />
                </div>

                <div className="pt-6 border-t border-gray-100 flex justify-end gap-3">
                    <button
                        type="button"
                        onClick={onClose}
                        className="px-6 py-2 border border-gray-300 text-gray-700 rounded-xl font-medium hover:bg-gray-50 transition-colors"
                    >
                        {t('common.cancel')}
                    </button>
                    <button
                        type="submit"
                        disabled={loading}
                        className="px-6 py-2 bg-km-primary text-white rounded-xl font-medium hover:bg-km-primary-dark disabled:opacity-50 transition-colors shadow-sm"
                    >
                        {loading ? t('common.saving') : t('common.save')}
                    </button>
                </div>
            </form>
        </ModalWrapper>
    );
};

export default ExperienceModal;
