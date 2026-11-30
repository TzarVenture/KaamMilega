import React, { useState, useEffect } from 'react';
import { useTranslations } from 'next-intl';
import { CheckCircleIcon } from '@phosphor-icons/react';
import ModalWrapper from '@/components/ui/ModalWrapper';
import api from '@/lib/axios';
import { notify } from "@/lib/notify";

interface EditContactInfoModalProps {
    isOpen: boolean;
    onClose: () => void;
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    user: any;
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    onSuccess: (updatedUser: any) => void;
    /** Opens the add / verify email dialog */
    onVerifyEmail?: () => void;
}

const FIELD = 'w-full rounded-xl border border-km-border bg-km-surface-card p-2.5 text-sm text-km-text-primary outline-none transition-colors focus:border-km-link';

/** Contact details: the public link, email (with its verified state), phone and address */
const EditContactInfoModal = ({ isOpen, onClose, user, onSuccess, onVerifyEmail }: EditContactInfoModalProps) => {
    const t = useTranslations('myProfile.contact');
    const [formData, setFormData] = useState({ mobile: '', address: '' });
    const [loading, setLoading] = useState(false);

    useEffect(() => {
        if (user && isOpen) {
            setFormData({ mobile: user.mobile || '', address: user.address || '' });
        }
    }, [user, isOpen]);

    const handleSave = async () => {
        setLoading(true);
        try {
            const response = await api.patch('/user/profile', formData);
            onSuccess(response);
            onClose();
            notify.success(t('saved'));
        } catch (error) {
            notify.error(error, t('saveFailed'));
        } finally {
            setLoading(false);
        }
    };

    const handle = user?.username || user?.id || user?._id || '';
    const link = typeof window !== 'undefined' ? `${window.location.origin}/profile/${handle}` : '';

    return (
        <ModalWrapper isOpen={isOpen} onClose={onClose} title={t('title')}>
            <div className="space-y-5">
                <div className="space-y-1">
                    <p className="text-sm text-km-text-secondary">{t('profileLink')}</p>
                    <a href={link} className="block break-all text-sm font-medium text-km-link hover:underline">{link}</a>
                </div>

                <div className="space-y-1">
                    <p className="text-sm text-km-text-secondary">{t('email')}</p>
                    {user?.email ? (
                        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                            <span className="break-all text-sm font-medium text-km-text-primary">{user.email}</span>
                            {user.is_email_verified ? (
                                <span className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-700 dark:text-emerald-400">
                                    <CheckCircleIcon size={14} weight="fill" aria-hidden="true" />
                                    {t('verified')}
                                </span>
                            ) : (
                                <>
                                    <span className="text-xs font-medium text-amber-700 dark:text-amber-400">{t('notVerified')}</span>
                                    {onVerifyEmail && (
                                        <button type="button" onClick={onVerifyEmail} className="cursor-pointer text-xs font-semibold text-km-link hover:underline">
                                            {t('verify')}
                                        </button>
                                    )}
                                </>
                            )}
                        </div>
                    ) : (
                        onVerifyEmail && (
                            <button type="button" onClick={onVerifyEmail} className="cursor-pointer text-sm font-semibold text-km-link hover:underline">
                                {t('addEmail')}
                            </button>
                        )
                    )}
                </div>

                <div className="space-y-1">
                    <label htmlFor="contact-mobile" className="text-sm text-km-text-secondary">{t('phone')}</label>
                    <input
                        id="contact-mobile"
                        type="tel"
                        value={formData.mobile}
                        className={FIELD}
                        placeholder={t('phonePlaceholder')}
                        onChange={(e) => setFormData({ ...formData, mobile: e.target.value })}
                    />
                </div>

                <div className="space-y-1">
                    <label htmlFor="contact-address" className="text-sm text-km-text-secondary">{t('address')}</label>
                    <textarea
                        id="contact-address"
                        rows={2}
                        value={formData.address}
                        className={`${FIELD} resize-none`}
                        onChange={(e) => setFormData({ ...formData, address: e.target.value })}
                    />
                </div>

                <div className="flex justify-end pt-2">
                    <button type="button" onClick={handleSave} disabled={loading} className="btn-primary h-11 cursor-pointer px-8 text-sm disabled:opacity-50">
                        {loading ? t('saving') : t('save')}
                    </button>
                </div>
            </div>
        </ModalWrapper>
    );
};

export default EditContactInfoModal;
