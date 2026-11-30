"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { ChatTextIcon, PencilSimpleIcon, PlusIcon, TrashIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { AdminModal, EmptyState, SkeletonRows, btn, cx, field } from "@/components/admin/ui";
import { recruiterApi, type ReplyTemplate } from "@/lib/api/recruiter";
import { notify } from "@/lib/notify";

const TITLE_MAX = 60;
const BODY_MAX = 1000;
const MAX_TEMPLATES = 30;
/** Shown as-is in the help text: they are filled in only when sending */
const TOKENS = { name: "{name}", job: "{job}" };
const STARTERS = ["shortlisted", "interview", "notSelected"] as const;

type Editing = { id?: string; title: string; body: string };

/** The employer's saved messages, used from Quick reply and Send message on the Applicants page */
export default function TemplatesPage() {
    const t = useTranslations("recruiterTemplates");
    const [list, setList] = useState<ReplyTemplate[] | null>(null);
    const [failed, setFailed] = useState(false);
    const [reload, setReload] = useState(0);
    const [editing, setEditing] = useState<Editing | null>(null);
    const [saving, setSaving] = useState(false);
    const [deleting, setDeleting] = useState<ReplyTemplate | null>(null);
    const [adding, setAdding] = useState(false);

    useEffect(() => {
        let alive = true;
        recruiterApi.templates()
            .then((res) => { if (alive) { setList(res || []); setFailed(false); } })
            .catch(() => { if (alive) setFailed(true); });
        return () => { alive = false; };
    }, [reload]);

    const save = async () => {
        if (!editing) return;
        const title = editing.title.trim();
        const body = editing.body.trim();
        if (!title || !body) return;
        setSaving(true);
        try {
            const saved = editing.id
                ? await recruiterApi.updateTemplate(editing.id, { title, body })
                : await recruiterApi.createTemplate({ title, body });
            setList((prev) => [saved, ...(prev || []).filter((x) => x.id !== saved.id)]);
            setEditing(null);
            notify.success(t("saved"));
        } catch (err) {
            notify.error(err, t("saveFailed"));
        } finally {
            setSaving(false);
        }
    };

    const remove = async () => {
        if (!deleting) return;
        const target = deleting;
        setDeleting(null);
        const before = list;
        setList((prev) => (prev || []).filter((x) => x.id !== target.id));
        try {
            await recruiterApi.deleteTemplate(target.id);
            notify.success(t("deleted"));
        } catch (err) {
            setList(before);
            notify.error(err, t("deleteFailed"));
        }
    };

    // Three ready-made messages to start from
    const addStarters = async () => {
        setAdding(true);
        const made: ReplyTemplate[] = [];
        for (const key of STARTERS) {
            try {
                made.push(await recruiterApi.createTemplate({ title: t(`starter.${key}.title`), body: t(`starter.${key}.body`, TOKENS) }));
            } catch (err) {
                notify.error(err, t("saveFailed"));
                break;
            }
        }
        setList((prev) => [...made.reverse(), ...(prev || [])]);
        setAdding(false);
    };

    const full = (list?.length ?? 0) >= MAX_TEMPLATES;

    return (
        <div className="max-w-4xl mx-auto space-y-4">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
                <div className="min-w-0">
                    <h1 className="text-2xl font-bold text-km-heading tracking-tight">{t("title")}</h1>
                    <p className="mt-1 text-sm text-km-text-secondary">{t("description", TOKENS)}</p>
                </div>
                <button type="button" onClick={() => setEditing({ title: "", body: "" })} disabled={!list || full} className={cx(btn.accent, "self-start sm:self-auto")}>
                    <PlusIcon size={18} aria-hidden="true" />{t("new")}
                </button>
            </div>
            {full && <p className="text-sm text-km-text-secondary">{t("full", { max: MAX_TEMPLATES })}</p>}

            <div className="bg-km-surface-card border border-km-border rounded-2xl overflow-hidden">
                {failed ? (
                    <div className="flex flex-col items-center text-center py-12 px-6" role="alert">
                        <WarningCircleIcon size={32} weight="duotone" className="text-red-500 mb-2" aria-hidden="true" />
                        <p className="text-sm font-semibold text-km-heading">{t("loadFailed")}</p>
                        <button type="button" onClick={() => { setFailed(false); setList(null); setReload((n) => n + 1); }} className={cx(btn.secondary, "mt-4")}>{t("retry")}</button>
                    </div>
                ) : list === null ? (
                    <SkeletonRows rows={4} />
                ) : list.length === 0 ? (
                    <EmptyState
                        icon={ChatTextIcon}
                        title={t("emptyTitle")}
                        description={t("emptyText")}
                        action={
                            <div className="flex flex-wrap justify-center gap-2">
                                <button type="button" onClick={addStarters} disabled={adding} className={btn.accent}>{adding ? t("adding") : t("addStarters")}</button>
                                <button type="button" onClick={() => setEditing({ title: "", body: "" })} className={btn.secondary}>{t("writeOwn")}</button>
                            </div>
                        }
                    />
                ) : (
                    <ul className="divide-y divide-km-border-subtle">
                        {list.map((tpl) => (
                            <li key={tpl.id} className="flex items-start gap-3 px-5 py-4">
                                <div className="min-w-0 flex-1">
                                    <h2 className="text-sm font-semibold text-km-heading break-words">{tpl.title}</h2>
                                    <p className="mt-1 text-sm text-km-text-secondary whitespace-pre-line break-words line-clamp-3">{tpl.body}</p>
                                </div>
                                <div className="flex shrink-0 gap-1">
                                    <button type="button" onClick={() => setEditing({ id: tpl.id, title: tpl.title, body: tpl.body })} className={btn.icon} aria-label={t("edit", { title: tpl.title })}>
                                        <PencilSimpleIcon size={18} aria-hidden="true" />
                                    </button>
                                    <button type="button" onClick={() => setDeleting(tpl)} className={cx(btn.icon, "hover:text-red-600")} aria-label={t("delete", { title: tpl.title })}>
                                        <TrashIcon size={18} aria-hidden="true" />
                                    </button>
                                </div>
                            </li>
                        ))}
                    </ul>
                )}
            </div>
            <p className="text-xs text-km-text-secondary">{t("whereUsed")}</p>

            <AdminModal isOpen={!!editing} onClose={() => { if (!saving) setEditing(null); }} title={editing?.id ? t("editTitle") : t("newTitle")}>
                {editing && (
                    <div className="space-y-4">
                        <div>
                            <label htmlFor="tpl-name" className={field.label}>{t("name")}</label>
                            <input id="tpl-name" value={editing.title} maxLength={TITLE_MAX} onChange={(e) => setEditing({ ...editing, title: e.target.value })} placeholder={t("namePlaceholder")} className={field.input} autoFocus />
                        </div>
                        <div>
                            <label htmlFor="tpl-text" className={field.label}>{t("message")}</label>
                            <textarea id="tpl-text" rows={6} value={editing.body} maxLength={BODY_MAX} onChange={(e) => setEditing({ ...editing, body: e.target.value })} placeholder={t("messagePlaceholder", TOKENS)} className={field.textarea} />
                            <p className={field.hint}>{t("hint", TOKENS)}</p>
                        </div>
                        <div className="flex flex-col-reverse sm:flex-row sm:justify-end gap-2 pt-2">
                            <button type="button" onClick={() => setEditing(null)} disabled={saving} className={btn.secondary}>{t("cancel")}</button>
                            <button type="button" onClick={save} disabled={saving || !editing.title.trim() || !editing.body.trim()} className={btn.accent}>{saving ? t("saving") : t("save")}</button>
                        </div>
                    </div>
                )}
            </AdminModal>

            <AdminModal isOpen={!!deleting} onClose={() => setDeleting(null)} title={t("deleteTitle")}>
                <p className="text-sm text-km-text-secondary">{t("deleteText", { title: deleting?.title || "" })}</p>
                <div className="mt-6 flex flex-col-reverse sm:flex-row sm:justify-end gap-2">
                    <button type="button" onClick={() => setDeleting(null)} className={btn.secondary}>{t("cancel")}</button>
                    <button type="button" onClick={remove} className={btn.danger}>{t("confirmDelete")}</button>
                </div>
            </AdminModal>
        </div>
    );
}
