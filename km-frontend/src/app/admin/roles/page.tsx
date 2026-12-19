'use client';

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
    ArrowClockwiseIcon,
    CheckIcon,
    KeyIcon,
    LockKeyIcon,
    PlusIcon,
    TrashIcon,
    WarningCircleIcon,
} from '@phosphor-icons/react';
import {
    AdminPageHeader,
    AdminPanel,
    ConfirmDialog,
    FilterTabs,
    SkeletonRows,
    StatusBadge,
    btn,
    cx,
    field,
    table,
} from '@/components/admin/ui';
import api from '@/lib/axios';
import { errorText, notify } from '@/lib/notify';

// The roles grid (admin platform phase A03). Super admin (or anyone with roles.manage) changes
// what each role may do and adds custom roles. The backend refuses: the Super admin role, your own
// role, roles with permissions you don't have, and permissions you don't have.

interface Role {
    id: string;
    key: string;
    name: string;
    description: string;
    permissions: string[];
    is_system: boolean;
    members: number;
    open_invites: number;
}
interface Permission { key: string; group: string; label: string }
interface RolesResponse {
    roles: Role[];
    permissions: Permission[];
    locked: Record<string, string>; // role id -> why it can't be changed ("" = it can)
    me: { role_key: string; permissions: string[] };
}

type Draft = { name: string; description: string; permissions: string[] };
const NEW = 'new';

function groupsOf(perms: Permission[]) {
    const out: { group: string; items: Permission[] }[] = [];
    for (const p of perms) {
        const last = out[out.length - 1];
        if (last && last.group === p.group) last.items.push(p);
        else out.push({ group: p.group, items: [p] });
    }
    return out;
}

export default function RolesPage() {
    const [data, setData] = useState<RolesResponse | null>(null);
    const [loadError, setLoadError] = useState('');
    const [selected, setSelected] = useState<string>('');
    const [draft, setDraft] = useState<Draft>({ name: '', description: '', permissions: [] });
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState('');
    const [confirmDelete, setConfirmDelete] = useState(false);
    const [view, setView] = useState<'edit' | 'compare'>('edit');

    const load = useCallback(async (keep?: string) => {
        setLoadError('');
        try {
            const res = await api.get<unknown, RolesResponse>('/admin/roles');
            setData(res);
            const pick = keep && (keep === NEW || res.roles.some((r) => r.id === keep)) ? keep : res.roles[0]?.id ?? '';
            setSelected(pick);
        } catch (err) {
            setLoadError(errorText(err, "Couldn't load the roles."));
        }
    }, []);

    useEffect(() => { load(); }, [load]);

    const role = data?.roles.find((r) => r.id === selected) ?? null;
    const isNew = selected === NEW;
    const lockReason = isNew ? '' : role ? data?.locked[role.id] ?? '' : '';
    const mine = useMemo(() => new Set(data?.me.permissions ?? []), [data]);

    // Reset the form whenever another role is picked
    useEffect(() => {
        setFormError('');
        if (isNew) setDraft({ name: '', description: '', permissions: ['dashboard.view'].filter((p) => mine.has(p)) });
        else if (role) setDraft({ name: role.name, description: role.description, permissions: [...role.permissions] });
    }, [selected, role, isNew, mine]);

    const dirty = isNew || (role !== null && (
        draft.name !== role.name || draft.description !== role.description
        || draft.permissions.length !== role.permissions.length
        || draft.permissions.some((p) => !role.permissions.includes(p))
    ));

    const toggle = (key: string) => {
        setDraft((d) => ({
            ...d,
            permissions: d.permissions.includes(key) ? d.permissions.filter((p) => p !== key) : [...d.permissions, key],
        }));
    };
    const toggleGroup = (items: Permission[], on: boolean) => {
        const keys = items.filter((p) => mine.has(p.key)).map((p) => p.key);
        setDraft((d) => ({
            ...d,
            permissions: on ? Array.from(new Set([...d.permissions, ...keys])) : d.permissions.filter((p) => !keys.includes(p)),
        }));
    };

    const save = async () => {
        setFormError('');
        const name = draft.name.trim();
        if (name.length < 2 || name.length > 60) {
            setFormError('Please give the role a name of 2 to 60 characters.');
            return;
        }
        setSaving(true);
        try {
            const body = { name, description: draft.description.trim(), permissions: draft.permissions };
            if (isNew) {
                const created = await api.post<unknown, Role>('/admin/roles', body);
                notify.success(`Role "${created.name}" created`);
                await load(created.id);
            } else if (role) {
                await api.put(`/admin/roles/${role.id}`, body);
                notify.success(`Saved. Everyone with "${name}" has the new permissions within 15 seconds.`);
                await load(role.id);
            }
        } catch (err) {
            setFormError(errorText(err, "Couldn't save the role. Try again."));
        } finally {
            setSaving(false);
        }
    };

    const remove = async () => {
        if (!role) return;
        setSaving(true);
        try {
            await api.delete(`/admin/roles/${role.id}`);
            notify.success(`Role "${role.name}" deleted`);
            setConfirmDelete(false);
            await load();
        } catch (err) {
            setConfirmDelete(false);
            setFormError(errorText(err, "Couldn't delete the role."));
        } finally {
            setSaving(false);
        }
    };

    const groups = useMemo(() => groupsOf(data?.permissions ?? []), [data]);
    const readOnly = Boolean(lockReason);

    return (
        <div>
            <AdminPageHeader
                title="Roles"
                description="What each admin role can do. Changes reach everyone with the role within 15 seconds."
                actions={
                    <>
                        <button type="button" onClick={() => load(selected)} className={btn.secondary}>
                            <ArrowClockwiseIcon size={16} aria-hidden="true" />
                            Refresh
                        </button>
                        <button type="button" onClick={() => { setView('edit'); setSelected(NEW); }} className={btn.primary} disabled={!data}>
                            <PlusIcon size={16} aria-hidden="true" />
                            New role
                        </button>
                    </>
                }
            />

            {loadError && (
                <div role="alert" className="mb-4 flex items-center gap-2 px-4 py-3 rounded-xl bg-red-50 border border-red-200 text-sm text-red-700">
                    <WarningCircleIcon size={18} className="shrink-0" aria-hidden="true" />
                    {loadError}
                </div>
            )}

            {!data && !loadError && <AdminPanel><SkeletonRows rows={6} /></AdminPanel>}

            {data && (
                <>
                    <div className="mb-4">
                        <FilterTabs
                            value={view}
                            onChange={setView}
                            options={[{ value: 'edit', label: 'Edit a role' }, { value: 'compare', label: 'Compare roles' }]}
                        />
                    </div>

                    {view === 'compare' ? (
                        <CompareGrid roles={data.roles} groups={groups} />
                    ) : (
                        <div className="grid gap-4 lg:grid-cols-[18rem_minmax(0,1fr)] items-start">
                            {/* Role list: a picker on phones, a list from lg up */}
                            <div className="lg:hidden">
                                <label htmlFor="role-pick" className={field.label}>Role</label>
                                <select id="role-pick" value={selected} onChange={(e) => setSelected(e.target.value)} className={field.input}>
                                    {data.roles.map((r) => <option key={r.id} value={r.id}>{r.name} ({r.members})</option>)}
                                    <option value={NEW}>New role</option>
                                </select>
                            </div>
                            <AdminPanel className="hidden lg:block" bodyClassName="p-2">
                                <ul className="space-y-0.5">
                                    {data.roles.map((r) => {
                                        const active = r.id === selected;
                                        return (
                                            <li key={r.id}>
                                                <button
                                                    type="button"
                                                    onClick={() => setSelected(r.id)}
                                                    aria-current={active ? 'true' : undefined}
                                                    className={cx(
                                                        'w-full text-left px-3 py-2.5 rounded-xl transition-colors cursor-pointer',
                                                        active ? 'bg-km-surface' : 'hover:bg-km-surface',
                                                    )}
                                                >
                                                    <span className="flex items-center gap-2">
                                                        <span className={cx('text-sm truncate', active ? 'font-semibold text-km-heading' : 'font-medium text-km-text-primary')}>{r.name}</span>
                                                        {data.locked[r.id] && <LockKeyIcon size={14} className="shrink-0 text-km-text-muted" aria-label="Can't be changed by you" />}
                                                    </span>
                                                    <span className="block text-xs text-km-text-secondary mt-0.5">
                                                        {r.permissions.length} permissions, {r.members} {r.members === 1 ? 'person' : 'people'}
                                                    </span>
                                                </button>
                                            </li>
                                        );
                                    })}
                                    {isNew && (
                                        <li><span className="block px-3 py-2.5 rounded-xl bg-km-surface text-sm font-semibold text-km-heading">New role</span></li>
                                    )}
                                </ul>
                            </AdminPanel>

                            {(role || isNew) && (
                                <AdminPanel
                                    title={isNew ? 'New role' : role?.name}
                                    description={isNew ? 'Pick what people with this role may do.' : role?.description || undefined}
                                    actions={!isNew && role && (
                                        <span className="flex flex-wrap gap-1.5 justify-end">
                                            {role.is_system && <StatusBadge tone="neutral" dot={false}>Built-in</StatusBadge>}
                                            {role.key === data.me.role_key && <StatusBadge tone="blue" dot={false}>Your role</StatusBadge>}
                                        </span>
                                    )}
                                    bodyClassName="p-5 space-y-5"
                                >
                                    {readOnly && (
                                        <p className="flex items-start gap-2 px-3 py-2.5 rounded-xl bg-km-surface border border-km-border text-sm text-km-text-secondary">
                                            <LockKeyIcon size={18} className="shrink-0 mt-0.5" aria-hidden="true" />
                                            {lockReason}
                                        </p>
                                    )}

                                    <div className="grid gap-4 sm:grid-cols-2">
                                        <div>
                                            <label htmlFor="role-name" className={field.label}>Name</label>
                                            <input id="role-name" className={field.input} value={draft.name} maxLength={60} disabled={readOnly}
                                                onChange={(e) => setDraft((d) => ({ ...d, name: e.target.value }))} />
                                        </div>
                                        <div>
                                            <label htmlFor="role-desc" className={field.label}>Description</label>
                                            <input id="role-desc" className={field.input} value={draft.description} maxLength={200} disabled={readOnly}
                                                onChange={(e) => setDraft((d) => ({ ...d, description: e.target.value }))} />
                                            <p className={field.hint}>Optional. What this role is for.</p>
                                        </div>
                                    </div>

                                    <div className="space-y-4">
                                        {groups.map((g) => {
                                            const usable = g.items.filter((p) => mine.has(p.key));
                                            const allOn = usable.length > 0 && usable.every((p) => draft.permissions.includes(p.key));
                                            return (
                                                <fieldset key={g.group} className="border border-km-border-subtle rounded-xl">
                                                    <legend className="sr-only">{g.group}</legend>
                                                    <div className="flex items-center justify-between gap-3 px-4 py-2.5 border-b border-km-border-subtle">
                                                        <span className="text-sm font-semibold text-km-heading">{g.group}</span>
                                                        {!readOnly && usable.length > 0 && (
                                                            <button type="button" onClick={() => toggleGroup(g.items, !allOn)}
                                                                className="text-xs font-semibold text-km-link hover:underline cursor-pointer">
                                                                {allOn ? 'Clear all' : 'Select all'}
                                                            </button>
                                                        )}
                                                    </div>
                                                    <ul className="divide-y divide-km-border-subtle">
                                                        {g.items.map((p) => {
                                                            const lacks = !mine.has(p.key);
                                                            const disabled = readOnly || lacks;
                                                            const id = `perm-${p.key}`;
                                                            return (
                                                                <li key={p.key}>
                                                                    <label htmlFor={id} className={cx('flex items-start gap-3 px-4 py-3 min-h-11', disabled ? 'cursor-not-allowed' : 'cursor-pointer hover:bg-km-surface')}>
                                                                        <input id={id} type="checkbox" className="mt-0.5 w-4 h-4 accent-km-primary shrink-0"
                                                                            checked={draft.permissions.includes(p.key)} disabled={disabled} onChange={() => toggle(p.key)} />
                                                                        <span className="min-w-0">
                                                                            <span className={cx('block text-sm', disabled ? 'text-km-text-secondary' : 'text-km-text-primary')}>{p.label}</span>
                                                                            <span className="block text-xs text-km-text-muted font-inter break-all">
                                                                                {p.key}{lacks && !readOnly ? ' (your role does not have this, so you can’t give it)' : ''}
                                                                            </span>
                                                                        </span>
                                                                    </label>
                                                                </li>
                                                            );
                                                        })}
                                                    </ul>
                                                </fieldset>
                                            );
                                        })}
                                    </div>

                                    {formError && <p role="alert" className="text-sm text-red-600">{formError}</p>}

                                    {!readOnly && (
                                        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between pt-1">
                                            <div>
                                                {!isNew && role && !role.is_system && (
                                                    <button type="button" onClick={() => setConfirmDelete(true)} className={cx(btn.ghost, 'text-red-600 hover:text-red-700 w-full sm:w-auto')}
                                                        disabled={saving}>
                                                        <TrashIcon size={16} aria-hidden="true" />
                                                        Delete role
                                                    </button>
                                                )}
                                            </div>
                                            <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                                                {!isNew && role && role.members > 0 && (
                                                    <span className="text-xs text-km-text-secondary">
                                                        {role.members} {role.members === 1 ? 'person has' : 'people have'} this role
                                                    </span>
                                                )}
                                                <button type="button" onClick={save} disabled={saving || !dirty} className={cx(btn.primary, 'w-full sm:w-auto')}>
                                                    <CheckIcon size={16} aria-hidden="true" />
                                                    {saving ? 'Saving' : isNew ? 'Create role' : 'Save changes'}
                                                </button>
                                            </div>
                                        </div>
                                    )}
                                </AdminPanel>
                            )}
                        </div>
                    )}
                </>
            )}

            {confirmDelete && role && (
                <ConfirmDialog
                    title={`Delete the role "${role.name}"?`}
                    description="Nobody has this role, so nobody loses access. This can't be undone."
                    confirmLabel="Delete role"
                    busy={saving}
                    onCancel={() => setConfirmDelete(false)}
                    onConfirm={remove}
                />
            )}
        </div>
    );
}

/** Every role side by side, read-only. Scrolls sideways on narrow screens. */
function CompareGrid({ roles, groups }: { roles: Role[]; groups: { group: string; items: Permission[] }[] }) {
    return (
        <AdminPanel>
            <div className={cx(table.wrap, 'max-h-[70vh] overflow-y-auto')}>
                <table className={table.table}>
                    <caption className="sr-only">Permissions of every role</caption>
                    <thead className="sticky top-0 z-10">
                        <tr>
                            <th scope="col" className={cx(table.th, 'sticky left-0 z-20 min-w-[12rem]')}>Permission</th>
                            {roles.map((r) => (
                                <th key={r.id} scope="col" className={cx(table.th, 'text-center')}>{r.name}</th>
                            ))}
                        </tr>
                    </thead>
                    <tbody>
                        {groups.map((g) => (
                            <React.Fragment key={g.group}>
                                <tr>
                                    <th scope="colgroup" colSpan={roles.length + 1} className="sticky left-0 px-5 pt-4 pb-1.5 text-left text-xs font-semibold text-km-text-secondary bg-km-surface-card">
                                        {g.group}
                                    </th>
                                </tr>
                                {g.items.map((p) => (
                                    <tr key={p.key} className={table.row}>
                                        <th scope="row" className={cx(table.td, 'sticky left-0 bg-km-surface-card font-normal text-left')}>
                                            <span className="block">{p.label}</span>
                                            <span className="block text-xs text-km-text-muted font-inter">{p.key}</span>
                                        </th>
                                        {roles.map((r) => (
                                            <td key={r.id} className={cx(table.td, 'text-center')}>
                                                {r.permissions.includes(p.key)
                                                    ? <CheckIcon size={18} weight="bold" className="inline text-emerald-600" aria-label="Yes" />
                                                    : <span className="text-km-text-muted" aria-label="No">&ndash;</span>}
                                            </td>
                                        ))}
                                    </tr>
                                ))}
                            </React.Fragment>
                        ))}
                    </tbody>
                </table>
            </div>
            {roles.length === 0 && <p className="p-5 text-sm text-km-text-secondary flex items-center gap-2"><KeyIcon size={16} aria-hidden="true" />No roles yet.</p>}
        </AdminPanel>
    );
}
