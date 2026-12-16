'use client';

import { useEffect, useState } from 'react';
import { useTranslations } from 'next-intl';
import api from '@/lib/axios';
import { notify } from '@/lib/notify';
import { notifyProfileUpdated, useProfileCompletion, type ProfileModalKey } from '@/lib/profileStrength';
import { useExpertStatus } from '@/lib/useExpertStatus';
import InterestsSection from './InterestSection';
import EducationModal from './modals/EducationModal';
import ExperienceModal from './modals/ExperienceModal';
import SkillModal from './modals/SkillModal';
import EditIntroModal from './modals/EditIntroModal';
import EditAboutModal from './modals/EditAboutModal';
import ProfilePhotoModal from './modals/ProfilePhotoModal';
import AddBackgroundModal from './modals/AddBackgroundModal';
import EditContactInfoModal from './modals/EditContactInfoModal';
import EmailVerificationModal from './modals/EmailVerificationModal';
import ProjectModal from './modals/ProjectModal';
import PortfolioLinkModal from './modals/PortfolioLinkModal';
import { EditPublicUrlModal } from './modals/EditPublicUrlModal';
import { OpenToWorkModal } from './modals/OpenToWorkModal';
import { ProvidingServicesModal } from './modals/ProvidingServicesModal';
import WalletSummaryCard from '@/components/km/WalletSummaryCard';
import TopEmployersWidget from '@/components/profile/TopEmployersWidget';
import ProfileAnalytics from '@/components/profile/ProfileAnalytics';
import ProfileViewers from '@/components/profile/ProfileViewers';
import ProfileCredentials from '@/components/profile/ProfileCredentials';
import ProfileResume from '@/components/profile/ProfileResume';
import ProfileHeader, { profileHandle, type HeaderAction } from '@/components/profile/me/ProfileHeader';
import ProfileStrength from '@/components/profile/me/ProfileStrength';
import ProgressPanel from '@/components/profile/me/ProgressPanel';
import JobsForYou from '@/components/profile/me/JobsForYou';
import { AboutSection, EducationSection, ExperienceSection, ProjectsSection } from '@/components/profile/me/ProfileSections';
import { ExpertsCard, ProfileLinkCard } from '@/components/profile/me/ProfileSidebar';
import { InTab, ProfileTabBar, useProfileTab } from '@/components/profile/me/ProfileTabs';

/* eslint-disable @typescript-eslint/no-explicit-any */

type ModalKey = ProfileModalKey;
const CLOSED: Record<ModalKey, boolean> = {
    education: false, experience: false, skill: false, intro: false, about: false, photo: false,
    background: false, contact: false, emailVerify: false, project: false, portfolioLink: false,
};

/**
 * Keeps the browser's saved copy of the member (roles, name, photo) in step with the server, so a
 * role granted since sign-in (an approved Expert) shows everywhere without signing in again
 */
function keepStoredUserFresh(u: any) {
    try {
        const stored = JSON.parse(localStorage.getItem('user') || 'null');
        if (!stored) return;
        const { roles, name, username, headline, profile_image, is_email_verified, badges } = u || {};
        localStorage.setItem('user', JSON.stringify({ ...stored, roles, name, username, headline, profile_image, is_email_verified, badges }));
    } catch {
        // storage blocked: the page still works from the server copy
    }
}

/** The member's own profile: everything here is editable */
export default function ProfilePage() {
    const t = useTranslations('myProfile');
    const [user, setUser] = useState<any>(null);
    const [loading, setLoading] = useState(true);
    const [modals, setModals] = useState(CLOSED);
    const [panelOpen, setPanelOpen] = useState(false);
    const [urlModal, setUrlModal] = useState(false);
    const [openToWorkModal, setOpenToWorkModal] = useState(false);
    const [servicesModal, setServicesModal] = useState(false);

    const [editingExperience, setEditingExperience] = useState<any | null>(null);
    const [editingEducation, setEditingEducation] = useState<any | null>(null);
    const [editingProject, setEditingProject] = useState<any | null>(null);
    const [deletingId, setDeletingId] = useState<string | null>(null);
    const [deletingSkill, setDeletingSkill] = useState<string | null>(null);

    // The score reloads after every change to the profile
    const completion = useProfileCompletion(user);
    const expertStatus = useExpertStatus();
    const [tab, setTab] = useProfileTab(!!user);

    const load = () => {
        setLoading(true);
        (api.get('/user/profile') as Promise<any>)
            .then((res) => {
                setUser(res);
                keepStoredUserFresh(res);
            })
            .catch((err) => notify.error(err, t('loadError')))
            .finally(() => setLoading(false));
    };
    useEffect(load, []); // eslint-disable-line react-hooks/exhaustive-deps

    const show = (key: ModalKey) => setModals((m) => ({ ...m, [key]: true }));
    const hide = (key: ModalKey) => setModals((m) => ({ ...m, [key]: false }));

    /** Opens the right dialog for a header action or a profile-strength item */
    const open = (key: HeaderAction) => {
        if (key === 'openToWork') return setOpenToWorkModal(true);
        if (key === 'services') return setServicesModal(true);
        if (key === 'experience') setEditingExperience(null);
        if (key === 'education') setEditingEducation(null);
        if (key === 'project') setEditingProject(null);
        show(key);
    };

    const remove = async (path: string, id: string, confirmText: string) => {
        if (!window.confirm(confirmText)) return;
        setDeletingId(id);
        try {
            setUser(await api.delete(path));
        } catch (err) {
            notify.error(err, t('deleteFailed'));
        } finally {
            setDeletingId(null);
        }
    };

    const removeSkill = async (name: string) => {
        setDeletingSkill(name);
        try {
            setUser(await api.delete(`/user/skill/${encodeURIComponent(name)}`));
        } catch (err) {
            notify.error(err, t('deleteFailed'));
        } finally {
            setDeletingSkill(null);
        }
    };

    if (loading && !user) {
        return (
            <div className="min-h-screen bg-km-surface py-4" aria-busy="true">
                <span className="sr-only">{t('loading')}</span>
                <div className="mx-auto grid max-w-6xl gap-5 px-4 lg:grid-cols-12">
                    <div className="space-y-5 lg:col-span-8">
                        <div className="h-[420px] rounded-2xl border border-km-border bg-km-surface-card animate-shimmer" />
                        <div className="h-40 rounded-2xl border border-km-border bg-km-surface-card animate-shimmer" />
                    </div>
                    <div className="hidden space-y-5 lg:col-span-4 lg:block">
                        <div className="h-40 rounded-2xl border border-km-border bg-km-surface-card animate-shimmer" />
                        <div className="h-48 rounded-2xl border border-km-border bg-km-surface-card animate-shimmer" />
                    </div>
                </div>
            </div>
        );
    }

    if (!user) {
        return (
            <div className="flex min-h-[60vh] items-center justify-center bg-km-surface px-4">
                <div className="text-center">
                    <h1 className="text-lg font-semibold text-km-heading">{t('loadError')}</h1>
                    <button type="button" onClick={load} className="btn-primary mt-4 inline-flex h-11 cursor-pointer items-center px-6 text-sm">
                        {t('retry')}
                    </button>
                </div>
            </div>
        );
    }

    const userId = user.id || user._id;
    const saved = (u: any) => setUser(u);

    return (
        <div className="min-h-screen bg-km-surface py-4 sm:py-6">
            <div className="mx-auto grid max-w-6xl grid-cols-1 gap-5 px-4 lg:grid-cols-12">
                {/* Main column. On a phone both columns become one list, shown a tab at a time */}
                <div className="min-w-0 max-lg:contents lg:col-span-8 lg:space-y-5">
                    <ProfileHeader user={user} completion={completion} onAction={open} onOpenPanel={() => setPanelOpen(true)} />

                    {completion && <ProfileStrength completion={completion} onOpenPanel={() => setPanelOpen(true)} onAdd={open} />}

                    <ProfileTabBar tab={tab} onChange={setTab} />

                    <InTab name="overview" tab={tab} order="max-lg:order-3">
                        <ProfileAnalytics userId={userId} />
                    </InTab>

                    <InTab name="details" tab={tab}>
                        <AboutSection user={user} onEdit={() => show('about')} />
                    </InTab>

                    <InTab name="details" tab={tab}>
                        <ExperienceSection
                            user={user}
                            onAdd={() => open('experience')}
                            onEdit={(exp) => { setEditingExperience(exp); show('experience'); }}
                            onDelete={(id) => remove(`/user/experience/${id}`, id, t('experience.confirmDelete'))}
                            deletingId={deletingId}
                        />
                    </InTab>

                    <InTab name="details" tab={tab}>
                        <EducationSection
                            user={user}
                            onAdd={() => open('education')}
                            onEdit={(edu) => { setEditingEducation(edu); show('education'); }}
                            onDelete={(id) => remove(`/user/education/${id}`, id, t('education.confirmDelete'))}
                            deletingId={deletingId}
                        />
                    </InTab>

                    {/* Skills (with endorsements) and certificates */}
                    <InTab name="details" tab={tab}>
                        <ProfileCredentials
                            userId={userId}
                            skills={user.skills || []}
                            isOwner
                            onAddSkill={() => show('skill')}
                            onRemoveSkill={removeSkill}
                            removingSkill={deletingSkill}
                        />
                    </InTab>

                    <InTab name="details" tab={tab}>
                        <ProjectsSection
                            user={user}
                            onAdd={() => open('project')}
                            onEdit={(p) => { setEditingProject(p); show('project'); }}
                            onDelete={(id) => remove(`/user/project/${id}`, id, t('projects.confirmDelete'))}
                            deletingId={deletingId}
                        />
                    </InTab>

                    {/* Resume recruiters can download, if the member allows it */}
                    <InTab name="details" tab={tab}>
                        <ProfileResume />
                    </InTab>

                    <InTab name="overview" tab={tab} order="max-lg:order-2">
                        <JobsForYou city={user.city} skills={user.skills} areas={user.preferred_areas} />
                    </InTab>

                    <InTab name="network" tab={tab} order="max-lg:order-3">
                        <InterestsSection />
                    </InTab>
                </div>

                {/* Side column */}
                <aside className="min-w-0 max-lg:contents lg:col-span-4 lg:space-y-5">
                    <InTab name="overview" tab={tab} order="max-lg:order-1">
                        <WalletSummaryCard />
                    </InTab>
                    <InTab name="overview" tab={tab} order="max-lg:order-5">
                        <ProfileLinkCard handle={profileHandle(user)} onEditUrl={() => setUrlModal(true)} />
                    </InTab>
                    <InTab name="overview" tab={tab} order="max-lg:order-4">
                        <ProfileViewers userId={userId} />
                    </InTab>
                    <InTab name="network" tab={tab} order="max-lg:order-1">
                        <ExpertsCard selfId={userId} />
                    </InTab>
                    <InTab name="network" tab={tab} order="max-lg:order-2">
                        <TopEmployersWidget />
                    </InTab>
                </aside>
            </div>

            {completion && (
                <ProgressPanel
                    open={panelOpen}
                    onClose={() => setPanelOpen(false)}
                    completion={completion}
                    expertStatus={expertStatus}
                    onAdd={(key) => {
                        setPanelOpen(false);
                        open(key);
                    }}
                />
            )}

            {/* Dialogs */}
            <EducationModal
                isOpen={modals.education}
                educationToEdit={editingEducation}
                onClose={() => { hide('education'); setEditingEducation(null); }}
                onSuccess={(u) => { saved(u); setEditingEducation(null); }}
            />
            <ExperienceModal
                isOpen={modals.experience}
                experienceToEdit={editingExperience}
                onClose={() => { hide('experience'); setEditingExperience(null); }}
                onSuccess={(u) => { saved(u); setEditingExperience(null); }}
            />
            <SkillModal isOpen={modals.skill} onClose={() => hide('skill')} onSuccess={saved} />
            <EditIntroModal isOpen={modals.intro} user={user} onClose={() => hide('intro')} onSuccess={saved} />
            <EditAboutModal isOpen={modals.about} user={user} onClose={() => hide('about')} onSuccess={saved} />
            <ProfilePhotoModal isOpen={modals.photo} imageUrl={user.profile_image} onClose={() => hide('photo')} onSuccess={saved} />
            <AddBackgroundModal isOpen={modals.background} onClose={() => hide('background')} onSuccess={saved} />
            <EditContactInfoModal
                isOpen={modals.contact}
                user={user}
                onClose={() => hide('contact')}
                onSuccess={saved}
                onVerifyEmail={() => { hide('contact'); show('emailVerify'); }}
            />
            <EmailVerificationModal isOpen={modals.emailVerify} currentEmail={user.email} onClose={() => hide('emailVerify')} onSuccess={saved} />
            <ProjectModal
                isOpen={modals.project}
                projectToEdit={editingProject}
                onClose={() => { hide('project'); setEditingProject(null); }}
                onSuccess={(u) => { saved(u); setEditingProject(null); }}
            />
            <PortfolioLinkModal isOpen={modals.portfolioLink} user={user} onClose={() => hide('portfolioLink')} onSuccess={saved} />
            <EditPublicUrlModal
                isOpen={urlModal}
                onClose={() => setUrlModal(false)}
                currentUsername={user.username || ''}
                onUpdated={(username) => {
                    setUser((prev: any) => ({ ...prev, username }));
                    notifyProfileUpdated({ username });
                }}
            />
            <OpenToWorkModal isOpen={openToWorkModal} onClose={() => setOpenToWorkModal(false)} currentPrefs={user.open_to_work} onSuccess={saved} />
            <ProvidingServicesModal isOpen={servicesModal} onClose={() => setServicesModal(false)} currentPrefs={user.providing_services} onSuccess={saved} />
        </div>
    );
}
