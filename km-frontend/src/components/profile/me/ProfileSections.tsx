'use client';

import type { ReactNode } from 'react';
import { useFormatter, useTranslations } from 'next-intl';
import { ArrowSquareOutIcon, BriefcaseIcon, FolderIcon, GraduationCapIcon, PencilSimpleIcon, PlusIcon, TrashIcon } from '@phosphor-icons/react';

/* eslint-disable @typescript-eslint/no-explicit-any */

/** Card shell shared by every profile section: title, one add/edit action, body */
export function SectionCard({ id, title, action, children }: { id: string; title: string; action?: ReactNode; children: ReactNode }) {
    return (
        <section id={id} aria-labelledby={`${id}-title`} className="scroll-mt-32 lg:scroll-mt-24 rounded-2xl border border-km-border bg-km-surface-card p-5 sm:p-6">
            <div className="flex items-center justify-between gap-3">
                <h2 id={`${id}-title`} className="text-lg font-semibold text-km-heading">{title}</h2>
                {action}
            </div>
            <div className="mt-4">{children}</div>
        </section>
    );
}

export function AddButton({ label, onClick }: { label: string; onClick: () => void }) {
    return (
        <button type="button" onClick={onClick} className="inline-flex h-9 shrink-0 cursor-pointer items-center gap-1.5 rounded-lg border border-km-border px-3 text-sm font-semibold text-km-heading hover:bg-km-surface">
            <PlusIcon size={16} weight="bold" aria-hidden="true" />
            <span className="hidden sm:inline">{label}</span>
            <span className="sr-only sm:hidden">{label}</span>
        </button>
    );
}

function IconButton({ label, onClick, danger, disabled, children }: { label: string; onClick: () => void; danger?: boolean; disabled?: boolean; children: ReactNode }) {
    return (
        <button
            type="button"
            onClick={onClick}
            disabled={disabled}
            aria-label={label}
            title={label}
            className={`flex h-9 w-9 cursor-pointer items-center justify-center rounded-lg text-km-text-secondary disabled:opacity-50 ${danger ? 'hover:bg-red-50 hover:text-red-600 dark:hover:bg-[#2A1215] dark:hover:text-red-400' : 'hover:bg-km-surface hover:text-km-heading'}`}
        >
            {children}
        </button>
    );
}

/** Empty section: one line and the action */
function Empty({ text, action, onClick }: { text: string; action: string; onClick: () => void }) {
    return (
        <div className="rounded-xl border border-dashed border-km-border px-4 py-6 text-center">
            <p className="mx-auto max-w-sm text-sm text-km-text-secondary">{text}</p>
            <button type="button" onClick={onClick} className="btn-primary mt-3 inline-flex h-10 cursor-pointer items-center gap-1.5 px-4 text-sm">
                <PlusIcon size={16} weight="bold" aria-hidden="true" />
                {action}
            </button>
        </div>
    );
}

/** "Mar 2024" from "2024-03" (or the text as typed), "Present" for an open end */
function useMonth() {
    const t = useTranslations('myProfile');
    const format = useFormatter();
    return (v?: string, open = false) => {
        if (!v) return open ? t('present') : '';
        if (v.toLowerCase() === 'present') return t('present');
        const m = /^(\d{4})-(\d{2})/.exec(v);
        if (!m) return v;
        return format.dateTime(new Date(Date.UTC(+m[1], +m[2] - 1, 1)), { month: 'short', year: 'numeric', timeZone: 'UTC' });
    };
}

function Chips({ items }: { items: string[] }) {
    return (
        <ul className="mt-2 flex flex-wrap gap-1.5">
            {items.map((s, i) => (
                <li key={`${s}-${i}`} className="rounded-full border border-km-border bg-km-surface px-2.5 py-0.5 text-xs font-medium text-km-heading">{s}</li>
            ))}
        </ul>
    );
}

/** A dated entry (job, course, project): icon slot, text, edit and delete */
function Entry({ Icon, title, lines, children, onEdit, onDelete, deleting, editLabel, deleteLabel }: {
    Icon: typeof BriefcaseIcon; title: string; lines: string[]; children?: ReactNode;
    onEdit: () => void; onDelete: () => void; deleting: boolean; editLabel: string; deleteLabel: string;
}) {
    return (
        <li className="flex gap-3 py-4 first:pt-0 last:pb-0">
            <span className="flex h-10 w-10 shrink-0 items-start justify-center pt-0.5" aria-hidden="true">
                <Icon size={28} weight="duotone" className="text-km-heading" />
            </span>
            <div className="min-w-0 flex-1">
                <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                        <h3 className="font-semibold leading-snug text-km-heading">{title}</h3>
                        {lines.filter(Boolean).map((l, i) => (
                            <p key={i} className={i === 0 ? 'text-sm text-km-text-primary' : 'text-[13px] text-km-text-secondary'}>{l}</p>
                        ))}
                    </div>
                    <div className="-mr-2 -mt-1.5 flex shrink-0">
                        <IconButton label={editLabel} onClick={onEdit}><PencilSimpleIcon size={18} aria-hidden="true" /></IconButton>
                        <IconButton label={deleteLabel} onClick={onDelete} danger disabled={deleting}><TrashIcon size={18} aria-hidden="true" /></IconButton>
                    </div>
                </div>
                {children}
            </div>
        </li>
    );
}

export function AboutSection({ user, onEdit }: { user: any; onEdit: () => void }) {
    const t = useTranslations('myProfile.about');
    return (
        <SectionCard
            id="about"
            title={t('title')}
            action={user.about ? (
                <IconButton label={t('edit')} onClick={onEdit}><PencilSimpleIcon size={18} aria-hidden="true" /></IconButton>
            ) : undefined}
        >
            {user.about ? (
                <p className="whitespace-pre-line text-sm leading-relaxed text-km-text-primary">{user.about}</p>
            ) : (
                <Empty text={t('empty')} action={t('add')} onClick={onEdit} />
            )}
            {user.top_skills?.length > 0 && (
                <div className="mt-4 border-t border-km-border pt-4">
                    <p className="text-sm font-semibold text-km-heading">{t('topSkills')}</p>
                    <Chips items={user.top_skills} />
                </div>
            )}
        </SectionCard>
    );
}

interface ListProps {
    user: any;
    onAdd: () => void;
    onEdit: (item: any) => void;
    onDelete: (id: string) => void;
    deletingId: string | null;
}

export function ExperienceSection({ user, onAdd, onEdit, onDelete, deletingId }: ListProps) {
    const t = useTranslations('myProfile.experience');
    const tm = useTranslations('myProfile');
    const month = useMonth();
    const list: any[] = user.experience || [];
    return (
        <SectionCard id="experience" title={t('title')} action={list.length > 0 && <AddButton label={t('add')} onClick={onAdd} />}>
            {list.length ? (
                <ul className="divide-y divide-km-border">
                    {list.map((exp, i) => (
                        <Entry
                            key={exp.id || i}
                            Icon={BriefcaseIcon}
                            title={exp.title}
                            lines={[
                                [exp.company_name, exp.employment_type].filter(Boolean).join(' · '),
                                [tm('dateRange', { start: month(exp.start_date), end: month(exp.end_date, true) }), exp.location].filter(Boolean).join(' · '),
                            ]}
                            onEdit={() => onEdit(exp)}
                            onDelete={() => onDelete(exp.id)}
                            deleting={deletingId === exp.id}
                            editLabel={tm('editItem', { name: exp.title })}
                            deleteLabel={tm('deleteItem', { name: exp.title })}
                        >
                            {exp.description && <p className="mt-2 whitespace-pre-line text-sm leading-relaxed text-km-text-primary">{exp.description}</p>}
                            {exp.skills && <Chips items={Array.isArray(exp.skills) ? exp.skills : [exp.skills]} />}
                        </Entry>
                    ))}
                </ul>
            ) : (
                <Empty text={t('empty')} action={t('add')} onClick={onAdd} />
            )}
        </SectionCard>
    );
}

export function EducationSection({ user, onAdd, onEdit, onDelete, deletingId }: ListProps) {
    const t = useTranslations('myProfile.education');
    const tm = useTranslations('myProfile');
    const month = useMonth();
    const list: any[] = user.education || [];
    return (
        <SectionCard id="education" title={t('title')} action={list.length > 0 && <AddButton label={t('add')} onClick={onAdd} />}>
            {list.length ? (
                <ul className="divide-y divide-km-border">
                    {list.map((edu, i) => (
                        <Entry
                            key={edu.id || i}
                            Icon={GraduationCapIcon}
                            title={edu.school_name}
                            lines={[
                                [edu.degree, edu.field_of_study].filter(Boolean).join(' · '),
                                [edu.start_date || edu.end_date ? tm('dateRange', { start: month(edu.start_date), end: month(edu.end_date, true) }) : '', edu.grade ? t('grade', { grade: edu.grade }) : ''].filter(Boolean).join(' · '),
                            ]}
                            onEdit={() => onEdit(edu)}
                            onDelete={() => onDelete(edu.id)}
                            deleting={deletingId === edu.id}
                            editLabel={tm('editItem', { name: edu.school_name })}
                            deleteLabel={tm('deleteItem', { name: edu.school_name })}
                        >
                            {edu.description && <p className="mt-2 whitespace-pre-line text-sm leading-relaxed text-km-text-primary">{edu.description}</p>}
                        </Entry>
                    ))}
                </ul>
            ) : (
                <Empty text={t('empty')} action={t('add')} onClick={onAdd} />
            )}
        </SectionCard>
    );
}

export function ProjectsSection({ user, onAdd, onEdit, onDelete, deletingId }: ListProps) {
    const t = useTranslations('myProfile.projects');
    const tm = useTranslations('myProfile');
    const month = useMonth();
    const list: any[] = user.projects || [];
    return (
        <SectionCard id="projects" title={t('title')} action={list.length > 0 && <AddButton label={t('add')} onClick={onAdd} />}>
            {list.length ? (
                <ul className="divide-y divide-km-border">
                    {list.map((p) => {
                        const url = p.project_url ? (p.project_url.startsWith('http') ? p.project_url : `https://${p.project_url}`) : '';
                        const dated = p.start_date || p.end_date || p.is_current;
                        return (
                            <Entry
                                key={p.id}
                                Icon={FolderIcon}
                                title={p.title}
                                lines={[
                                    p.associated_with ? t('associated', { name: p.associated_with }) : '',
                                    dated ? (p.start_date ? tm('dateRange', { start: month(p.start_date), end: p.is_current ? tm('present') : month(p.end_date, true) }) : month(p.end_date, p.is_current)) : '',
                                ]}
                                onEdit={() => onEdit(p)}
                                onDelete={() => onDelete(p.id)}
                                deleting={deletingId === p.id}
                                editLabel={tm('editItem', { name: p.title })}
                                deleteLabel={tm('deleteItem', { name: p.title })}
                            >
                                {p.description && <p className="mt-2 whitespace-pre-line text-sm leading-relaxed text-km-text-primary">{p.description}</p>}
                                {p.skills?.length > 0 && <Chips items={p.skills} />}
                                {url && (
                                    <a href={url} target="_blank" rel="noopener noreferrer" className="mt-2.5 inline-flex items-center gap-1.5 text-sm font-semibold text-km-link hover:underline">
                                        {t('open')}
                                        <ArrowSquareOutIcon size={14} aria-hidden="true" />
                                    </a>
                                )}
                            </Entry>
                        );
                    })}
                </ul>
            ) : (
                <Empty text={t('empty')} action={t('add')} onClick={onAdd} />
            )}
        </SectionCard>
    );
}
