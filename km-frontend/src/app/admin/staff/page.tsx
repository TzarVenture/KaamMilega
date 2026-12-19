'use client';

import React, { useCallback, useEffect, useState } from 'react';
import {
    ArrowClockwiseIcon,
    EnvelopeSimpleIcon,
    LockKeyIcon,
    PaperPlaneTiltIcon,
    PencilSimpleIcon,
    ProhibitIcon,
    SignOutIcon,
    UserCheckIcon,
    UserGearIcon,
    UserMinusIcon,
    UserPlusIcon,
    UsersIcon,
    WarningCircleIcon,
    XCircleIcon,
} from '@phosphor-icons/react';
import {
    AdminModal,
    AdminPageHeader,
    AdminPanel,
    ConfirmDialog,
    EmptyState,
    FilterTabs,
    MenuItem,
    RowMenu,
    SkeletonRows,
    StatusBadge,
    btn,
    cx,
    field,
    table,
} from '@/components/admin/ui';
import api from '@/lib/axios';
import { errorText, notify } from '@/lib/notify';

interface Member {
    id: string;
    user_id: string;
    name: string;
    email: string;
    mobile: string;
    status: 'active' | 'invited' | 'disabled' | 'removed';
    role_id: string;
    role_key: string;
    role_name: string;
    created_at: string;
    last_login_at?: string;
    active_sessions: number;
    removed_at?: string;
}

interface Invite {
    id: string;
    email: string;
    name: string;
    role_id: string;
    role_name: string;
    expires_at: string;
    created_at: string;
    expired: boolean;
}

interface Role {
    id: string;
    key: string;
    name: string;
    description: string;
}

interface Session {
    id: string;
    created_at: string;
    last_seen_at: string;
    expires_at: string;
    revoked_at?: string;
    ip: string;
    user_agent: string;
    active: boolean;
}

interface StaffData {
    members: Member[];
    invites: Invite[];
    roles: Role[];
    givable_role_ids: string[];
    login_required: boolean;
    not_ready_ids: string[];
    me: { staff_id: string; role_key: string; staff_session: boolean };
}

type Confirm =
    | { kind: 'disable' | 'enable' | 'logout'; member: Member }
    | { kind: 'cancel-invite'; invite: Invite }
    | { kind: 'switch'; on: boolean };

const STATUS: Record<Member['status'], { label: string; tone: 'green' | 'amber' | 'neutral' }> = {
    active: { label: 'Active', tone: 'green' },
    invited: { label: 'Invited', tone: 'amber' },
    disabled: { label: 'Disabled', tone: 'neutral' },
    removed: { label: 'Removed', tone: 'neutral' },
};

function when(iso?: string) {
    if (!iso) return '';
    return new Date(iso).toLocaleString('en-IN', { day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit' });
}

export default function StaffPage() {
    const [data, setData] = useState<StaffData | null>(null);
    const [loadError, setLoadError] = useState('');
    const [busy, setBusy] = useState(false);
    const [confirm, setConfirm] = useState<Confirm | null>(null);
    const [inviteOpen, setInviteOpen] = useState(false);
    const [roleFor, setRoleFor] = useState<Member | null>(null);
    const [emailFor, setEmailFor] = useState<Member | null>(null);
    const [sessionsFor, setSessionsFor] = useState<Member | null>(null);
    const [nameFor, setNameFor] = useState<Member | null>(null);
    const [removeFor, setRemoveFor] = useState<Member | null>(null);
    const [view, setView] = useState<'team' | 'removed'>('team');

    const load = useCallback(async () => {
        try {
            setData(await api.get<unknown, StaffData>('/admin/staff'));
            setLoadError('');
        } catch (err) {
            setLoadError(errorText(err, "Couldn't load the team."));
        }
    }, []);

    useEffect(() => { void load(); }, [load]);

    const run = async (fn: () => Promise<unknown>, success: string) => {
        setBusy(true);
        try {
            await fn();
            notify.success(success);
            setConfirm(null);
            await load();
            return true;
        } catch (err) {
            notify.error(err, 'That did not work. Try again.');
            return false;
        } finally {
            setBusy(false);
        }
    };

    const onConfirm = () => {
        if (!confirm) return;
        switch (confirm.kind) {
            case 'disable':
                return run(() => api.post(`/admin/staff/${confirm.member.id}/disable`), `${confirm.member.name || 'Staff member'} is disabled and signed out`);
            case 'enable':
                return run(() => api.post(`/admin/staff/${confirm.member.id}/enable`), `${confirm.member.name || 'Staff member'} is active again`);
            case 'logout':
                return run(() => api.post(`/admin/staff/${confirm.member.id}/logout`), `${confirm.member.name || 'Staff member'} is signed out everywhere`);
            case 'cancel-invite':
                return run(() => api.delete(`/admin/staff/invites/${confirm.invite.id}`), 'Invite cancelled');
            case 'switch':
                return run(() => api.put('/admin/staff/login-required', { on: confirm.on }),
                    confirm.on ? 'Staff sign-in is now required' : 'The old admin sign-in works again');
        }
    };

    const isSuper = data?.me.role_key === 'super_admin';
    const notReady = data ? data.members.filter((m) => data.not_ready_ids.includes(m.id)) : [];
    const givableRoles = data ? data.roles.filter((r) => data.givable_role_ids.includes(r.id)) : [];
    // People taken off the team stay listed (for the record) under their own tab
    const removedCount = data ? data.members.filter((m) => m.status === 'removed').length : 0;
    const shown = data ? data.members.filter((m) => (view === 'removed') === (m.status === 'removed')) : [];

    return (
        <div>
            <AdminPageHeader
                title="Staff"
                description="Who can use the admin area, with which role. New staff join through an email invite."
                actions={
                    <button type="button" className={btn.primary} onClick={() => setInviteOpen(true)} disabled={!data || givableRoles.length === 0}>
                        <UserPlusIcon size={18} aria-hidden="true" />
                        Invite staff
                    </button>
                }
            />

            {loadError && (
                <AdminPanel className="mb-6">
                    <EmptyState icon={WarningCircleIcon} title="Couldn't load the team" description={loadError}
                        action={<button type="button" className={btn.secondary} onClick={() => void load()}><ArrowClockwiseIcon size={16} aria-hidden="true" />Try again</button>} />
                </AdminPanel>
            )}

            {data && (
                <AdminPanel
                    className="mb-6"
                    title="Two-code staff sign-in"
                    description={data.login_required
                        ? 'Required: the admin area only opens after the SMS code and the email code.'
                        : 'Not required yet: staff with no email can still sign in with the SMS code alone.'}
                    actions={isSuper && (
                        <button type="button" className={data.login_required ? btn.secondary : btn.primary}
                            onClick={() => setConfirm({ kind: 'switch', on: !data.login_required })}
                            disabled={!data.login_required && (notReady.length > 0 || !data.me.staff_session)}>
                            <LockKeyIcon size={16} aria-hidden="true" />
                            {data.login_required ? 'Turn off' : 'Require it'}
                        </button>
                    )}
                    bodyClassName="px-5 py-4 text-sm text-km-text-secondary space-y-2"
                >
                    {notReady.length > 0 ? (
                        <>
                            <p className="flex items-start gap-2 text-amber-700">
                                <WarningCircleIcon size={18} className="shrink-0 mt-px" aria-hidden="true" />
                                Before it can be required, these staff need an email and one sign-in with both codes:
                            </p>
                            <ul className="pl-7 list-disc space-y-0.5">
                                {notReady.map((m) => (
                                    <li key={m.id}>
                                        <span className="font-medium text-km-heading">{m.name || 'No name'}</span>
                                        {' '}({m.email ? 'has not signed in with both codes yet' : 'no email'})
                                    </li>
                                ))}
                            </ul>
                        </>
                    ) : (
                        <p>Every active staff member has an email and has used the two-code sign-in.</p>
                    )}
                    {!data.login_required && !data.me.staff_session && isSuper && (
                        <p>To require it, first sign out and sign in again with both codes.</p>
                    )}
                </AdminPanel>
            )}

            <AdminPanel title="Team" bodyClassName=""
                actions={removedCount > 0 && (
                    <FilterTabs value={view} onChange={setView} options={[
                        { value: 'team', label: 'Team', count: (data?.members.length ?? 0) - removedCount },
                        { value: 'removed', label: 'Removed', count: removedCount },
                    ]} />
                )}>
                {!data && !loadError && <SkeletonRows rows={3} />}
                {data && shown.length === 0 && (view === 'removed'
                    ? <EmptyState icon={UsersIcon} title="Nobody removed" />
                    : <EmptyState icon={UsersIcon} title="No staff yet" />)}
                {data && shown.length > 0 && (
                    <div className={table.wrap}>
                        <table className={table.table}>
                            <thead>
                                <tr>
                                    <th className={table.th}>Name</th>
                                    <th className={table.th}>Role</th>
                                    <th className={table.th}>Status</th>
                                    <th className={table.th}>Last two-code sign-in</th>
                                    <th className={cx(table.th, 'sticky right-0')}><span className="sr-only">Actions</span></th>
                                </tr>
                            </thead>
                            <tbody>
                                {shown.map((m) => {
                                    const isMe = m.id === data.me.staff_id;
                                    return (
                                        <tr key={m.id} className={table.row}>
                                            <td className={table.td}>
                                                <p className="font-medium text-km-heading">{m.name || 'No name'}{isMe && <span className="ml-2 text-xs font-normal text-km-text-secondary">You</span>}</p>
                                                <p className="text-xs text-km-text-secondary">
                                                    {m.email || <span className="text-amber-700">No email</span>}
                                                    {m.mobile && <span className="font-inter"> · {m.mobile}</span>}
                                                </p>
                                            </td>
                                            <td className={table.td}>{m.role_name}</td>
                                            <td className={table.td}>
                                                <StatusBadge tone={STATUS[m.status].tone}>{STATUS[m.status].label}</StatusBadge>
                                                {m.active_sessions > 0 && <span className="ml-2 text-xs text-km-text-secondary">Signed in</span>}
                                                {m.removed_at && <span className="block mt-1 text-xs text-km-text-secondary whitespace-nowrap">{when(m.removed_at)}</span>}
                                            </td>
                                            <td className={cx(table.td, 'whitespace-nowrap text-km-text-secondary')}>{when(m.last_login_at) || 'Never'}</td>
                                            {/* Pinned to the right edge so the menu button stays in view when the table scrolls */}
                                            <td className={cx(table.td, 'text-right sticky right-0 bg-km-surface-card')}>
                                                {m.status === 'removed' ? (
                                                    <span className="text-xs text-km-text-secondary whitespace-nowrap">Invite again to bring back</span>
                                                ) : (
                                                <RowMenu label={`Actions for ${m.name || 'staff member'}`}>
                                                    {() => (
                                                        <>
                                                            <MenuItem icon={UsersIcon} onClick={() => setSessionsFor(m)}>Sessions</MenuItem>
                                                            {!isMe && (
                                                                <>
                                                                    <MenuItem icon={PencilSimpleIcon} onClick={() => setNameFor(m)}>Edit name</MenuItem>
                                                                    <MenuItem icon={UserGearIcon} onClick={() => setRoleFor(m)}>Change role</MenuItem>
                                                                    <MenuItem icon={EnvelopeSimpleIcon} onClick={() => setEmailFor(m)}>{m.email ? 'Change email' : 'Add email'}</MenuItem>
                                                                    <MenuItem icon={SignOutIcon} onClick={() => setConfirm({ kind: 'logout', member: m })}>Sign out everywhere</MenuItem>
                                                                    {m.status === 'disabled'
                                                                        ? <MenuItem icon={UserCheckIcon} onClick={() => setConfirm({ kind: 'enable', member: m })}>Enable</MenuItem>
                                                                        : <MenuItem icon={ProhibitIcon} danger onClick={() => setConfirm({ kind: 'disable', member: m })}>Disable</MenuItem>}
                                                                    {m.status === 'disabled' && (
                                                                        <MenuItem icon={UserMinusIcon} danger onClick={() => setRemoveFor(m)}>Remove from team</MenuItem>
                                                                    )}
                                                                </>
                                                            )}
                                                        </>
                                                    )}
                                                </RowMenu>
                                                )}
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                )}
            </AdminPanel>

            {data && data.invites.length > 0 && (
                <AdminPanel title="Invites waiting" description="Each link works once, for 48 hours." className="mt-6">
                    <div className={table.wrap}>
                        <table className={table.table}>
                            <thead>
                                <tr>
                                    <th className={table.th}>Invited</th>
                                    <th className={table.th}>Role</th>
                                    <th className={table.th}>Link</th>
                                    <th className={table.th}><span className="sr-only">Actions</span></th>
                                </tr>
                            </thead>
                            <tbody>
                                {data.invites.map((inv) => (
                                    <tr key={inv.id} className={table.row}>
                                        <td className={table.td}>
                                            <p className="font-medium text-km-heading">{inv.name}</p>
                                            <p className="text-xs text-km-text-secondary">{inv.email}</p>
                                        </td>
                                        <td className={table.td}>{inv.role_name}</td>
                                        <td className={cx(table.td, 'whitespace-nowrap')}>
                                            {inv.expired
                                                ? <StatusBadge tone="neutral">Expired</StatusBadge>
                                                : <span className="text-km-text-secondary">Works until {when(inv.expires_at)}</span>}
                                        </td>
                                        <td className={cx(table.td, 'text-right')}>
                                            <RowMenu label={`Actions for the invite to ${inv.email}`}>
                                                {() => (
                                                    <>
                                                        <MenuItem icon={PaperPlaneTiltIcon} onClick={() => void run(() => api.post(`/admin/staff/invites/${inv.id}/resend`), `Invite sent again to ${inv.email}`)}>Send again</MenuItem>
                                                        <MenuItem icon={XCircleIcon} danger onClick={() => setConfirm({ kind: 'cancel-invite', invite: inv })}>Cancel invite</MenuItem>
                                                    </>
                                                )}
                                            </RowMenu>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </AdminPanel>
            )}

            {inviteOpen && data && (
                <InviteModal roles={givableRoles} onClose={() => setInviteOpen(false)}
                    onDone={async () => { setInviteOpen(false); await load(); }} />
            )}
            {roleFor && data && (
                <RoleModal member={roleFor} roles={givableRoles} onClose={() => setRoleFor(null)}
                    onSave={async (roleId) => { if (await run(() => api.put(`/admin/staff/${roleFor.id}/role`, { role_id: roleId }), 'Role changed')) setRoleFor(null); }}
                    busy={busy} />
            )}
            {emailFor && (
                <EmailModal member={emailFor} onClose={() => setEmailFor(null)} busy={busy}
                    onSave={async (email) => { if (await run(() => api.put(`/admin/staff/${emailFor.id}/email`, { email }), 'Email saved')) setEmailFor(null); }} />
            )}
            {nameFor && (
                <NameModal member={nameFor} onClose={() => setNameFor(null)} busy={busy}
                    onSave={async (name) => { if (await run(() => api.put(`/admin/staff/${nameFor.id}/name`, { name }), 'Name saved')) setNameFor(null); }} />
            )}
            {removeFor && (
                <RemoveModal member={removeFor} onClose={() => setRemoveFor(null)} busy={busy}
                    onRemove={async (confirmName, reason) => {
                        if (await run(() => api.post(`/admin/staff/${removeFor.id}/remove`, { confirm_name: confirmName, reason }),
                            `${removeFor.name || 'Staff member'} is removed from the team`)) setRemoveFor(null);
                    }} />
            )}
            {sessionsFor && <SessionsModal member={sessionsFor} canEnd={sessionsFor.id !== data?.me.staff_id} onClose={() => setSessionsFor(null)} />}

            {confirm && (
                <ConfirmDialog
                    busy={busy}
                    onCancel={() => setConfirm(null)}
                    onConfirm={onConfirm}
                    tone={confirm.kind === 'enable' || (confirm.kind === 'switch' && confirm.on) ? 'primary' : 'danger'}
                    {...confirmText(confirm)}
                />
            )}
        </div>
    );
}

function confirmText(c: Confirm): { title: string; description: string; confirmLabel: string } {
    switch (c.kind) {
        case 'disable':
            return { title: `Disable ${c.member.name || 'this staff member'}?`, description: 'They are signed out at once and can no longer open the admin area. You can enable them again later.', confirmLabel: 'Disable' };
        case 'enable':
            return { title: `Enable ${c.member.name || 'this staff member'}?`, description: 'They can sign in to the admin area again with their role.', confirmLabel: 'Enable' };
        case 'logout':
            return { title: `Sign out ${c.member.name || 'this staff member'} everywhere?`, description: 'Every admin session they have ends now. They can sign in again with both codes.', confirmLabel: 'Sign out' };
        case 'cancel-invite':
            return { title: `Cancel the invite to ${c.invite.email}?`, description: 'The link stops working. You can invite them again later.', confirmLabel: 'Yes, cancel it' };
        case 'switch':
            return c.on
                ? { title: 'Require the two-code sign-in?', description: 'From now on the admin area only opens after the SMS code and the email code. Anyone signed in the old way is asked to sign in again.', confirmLabel: 'Require it' }
                : { title: 'Turn off the two-code requirement?', description: 'The old one-code admin sign-in will open the admin area again. Only do this if staff are locked out.', confirmLabel: 'Turn off' };
    }
}

function InviteModal({ roles, onClose, onDone }: { roles: Role[]; onClose: () => void; onDone: () => void }) {
    const [name, setName] = useState('');
    const [email, setEmail] = useState('');
    const [roleId, setRoleId] = useState(roles.find((r) => r.key !== 'super_admin')?.id ?? roles[0]?.id ?? '');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const role = roles.find((r) => r.id === roleId);

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setBusy(true);
        setError('');
        try {
            await api.post('/admin/staff/invites', { name, email, role_id: roleId });
            notify.success(`Invite sent to ${email.trim()}`);
            onDone();
        } catch (err) {
            setError(errorText(err, "Couldn't send the invite. Try again."));
        } finally {
            setBusy(false);
        }
    };

    return (
        <AdminModal isOpen onClose={onClose} title="Invite staff">
            <form onSubmit={submit} className="space-y-4">
                <label className="block">
                    <span className={field.label}>Name</span>
                    <input className={field.input} value={name} onChange={(e) => setName(e.target.value)} required maxLength={100} autoFocus />
                </label>
                <label className="block">
                    <span className={field.label}>Email</span>
                    <input type="email" className={field.input} value={email} onChange={(e) => setEmail(e.target.value)} required maxLength={200} />
                    <span className={field.hint}>The invite goes here, and this email receives the second sign-in code every time.</span>
                </label>
                <label className="block">
                    <span className={field.label}>Role</span>
                    <select className={field.input} value={roleId} onChange={(e) => setRoleId(e.target.value)} required>
                        {roles.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
                    </select>
                    {role?.description && <span className={field.hint}>{role.description}</span>}
                </label>
                {error && <p role="alert" className="text-sm text-red-600">{error}</p>}
                <div className="flex justify-end gap-2 pt-2">
                    <button type="button" className={btn.secondary} onClick={onClose} disabled={busy}>Cancel</button>
                    <button type="submit" className={btn.primary} disabled={busy || !roleId}>
                        <PaperPlaneTiltIcon size={16} aria-hidden="true" />
                        {busy ? 'Sending…' : 'Send invite'}
                    </button>
                </div>
            </form>
        </AdminModal>
    );
}

function RoleModal({ member, roles, busy, onClose, onSave }: {
    member: Member;
    roles: Role[];
    busy: boolean;
    onClose: () => void;
    onSave: (roleId: string) => void;
}) {
    const [roleId, setRoleId] = useState(roles.some((r) => r.id === member.role_id) ? member.role_id : roles[0]?.id ?? '');
    const role = roles.find((r) => r.id === roleId);
    return (
        <AdminModal isOpen onClose={onClose} title={`Change role for ${member.name || 'staff member'}`}>
            <form onSubmit={(e) => { e.preventDefault(); onSave(roleId); }} className="space-y-4">
                <p className="text-sm text-km-text-secondary">Now: {member.role_name}. The new role applies within 15 seconds.</p>
                <label className="block">
                    <span className={field.label}>New role</span>
                    <select className={field.input} value={roleId} onChange={(e) => setRoleId(e.target.value)} required>
                        {roles.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
                    </select>
                    {role?.description && <span className={field.hint}>{role.description}</span>}
                </label>
                <div className="flex justify-end gap-2 pt-2">
                    <button type="button" className={btn.secondary} onClick={onClose} disabled={busy}>Cancel</button>
                    <button type="submit" className={btn.primary} disabled={busy || !roleId || roleId === member.role_id}>
                        {busy ? 'Saving…' : 'Save role'}
                    </button>
                </div>
            </form>
        </AdminModal>
    );
}

function EmailModal({ member, busy, onClose, onSave }: {
    member: Member;
    busy: boolean;
    onClose: () => void;
    onSave: (email: string) => void;
}) {
    const [email, setEmail] = useState(member.email);
    return (
        <AdminModal isOpen onClose={onClose} title={`${member.email ? 'Change' : 'Add'} email for ${member.name || 'staff member'}`}>
            <form onSubmit={(e) => { e.preventDefault(); onSave(email); }} className="space-y-4">
                <label className="block">
                    <span className={field.label}>Email</span>
                    <input type="email" className={field.input} value={email} onChange={(e) => setEmail(e.target.value)} required maxLength={200} autoFocus />
                    <span className={field.hint}>Their second sign-in code goes here. Saving signs them out, so they sign in again with the new email.</span>
                </label>
                <div className="flex justify-end gap-2 pt-2">
                    <button type="button" className={btn.secondary} onClick={onClose} disabled={busy}>Cancel</button>
                    <button type="submit" className={btn.primary} disabled={busy || !email.trim()}>
                        {busy ? 'Saving…' : 'Save email'}
                    </button>
                </div>
            </form>
        </AdminModal>
    );
}

function NameModal({ member, busy, onClose, onSave }: {
    member: Member;
    busy: boolean;
    onClose: () => void;
    onSave: (name: string) => void;
}) {
    const [name, setName] = useState(member.name);
    return (
        <AdminModal isOpen onClose={onClose} title={`Edit name for ${member.name || 'staff member'}`}>
            <form onSubmit={(e) => { e.preventDefault(); onSave(name); }} className="space-y-4">
                <label className="block">
                    <span className={field.label}>Name</span>
                    <input className={field.input} value={name} onChange={(e) => setName(e.target.value)} required maxLength={100} autoFocus />
                    <span className={field.hint}>How the admin area and the audit log show them. Their member profile keeps its own name.</span>
                </label>
                <div className="flex justify-end gap-2 pt-2">
                    <button type="button" className={btn.secondary} onClick={onClose} disabled={busy}>Cancel</button>
                    <button type="submit" className={btn.primary} disabled={busy || !name.trim() || name.trim() === member.name}>
                        {busy ? 'Saving…' : 'Save name'}
                    </button>
                </div>
            </form>
        </AdminModal>
    );
}

// Removing asks for the name typed out, as removal is the last step of offboarding
function RemoveModal({ member, busy, onClose, onRemove }: {
    member: Member;
    busy: boolean;
    onClose: () => void;
    onRemove: (confirmName: string, reason: string) => void;
}) {
    const [typed, setTyped] = useState('');
    const [reason, setReason] = useState('');
    const norm = (s: string) => s.trim().replace(/\s+/g, ' ').toLowerCase();
    const matches = norm(typed) !== '' && norm(typed) === norm(member.name);
    return (
        <AdminModal isOpen onClose={onClose} title={`Remove ${member.name || 'this staff member'} from the team?`}>
            <form onSubmit={(e) => { e.preventDefault(); if (matches) onRemove(typed, reason); }} className="space-y-4">
                <div className="text-sm text-km-text-secondary space-y-2">
                    <p>They leave the team list and their email is freed. Their past actions stay in the audit log under their name, and their member account is not touched.</p>
                    <p>To bring them back later, send them a new invite.</p>
                </div>
                <label className="block">
                    <span className={field.label}>Type their name to confirm</span>
                    <input className={field.input} value={typed} onChange={(e) => setTyped(e.target.value)} placeholder={member.name} required maxLength={100} autoFocus autoComplete="off" />
                </label>
                <label className="block">
                    <span className={field.label}>Reason (optional)</span>
                    <input className={field.input} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={500} />
                    <span className={field.hint}>Saved in the audit log, such as &ldquo;Left the company&rdquo;.</span>
                </label>
                <div className="flex justify-end gap-2 pt-2">
                    <button type="button" className={btn.secondary} onClick={onClose} disabled={busy}>Cancel</button>
                    <button type="submit" className={btn.danger} disabled={busy || !matches}>
                        <UserMinusIcon size={16} aria-hidden="true" />
                        {busy ? 'Removing…' : 'Remove from team'}
                    </button>
                </div>
            </form>
        </AdminModal>
    );
}

function SessionsModal({ member, canEnd, onClose }: { member: Member; canEnd: boolean; onClose: () => void }) {
    const [sessions, setSessions] = useState<Session[] | null>(null);
    const [error, setError] = useState('');
    const [ending, setEnding] = useState('');

    const load = useCallback(async () => {
        try {
            const res = await api.get<unknown, { sessions: Session[] }>(`/admin/staff/${member.id}/sessions`);
            setSessions(res.sessions);
        } catch (err) {
            setError(errorText(err, "Couldn't load the sessions."));
        }
    }, [member.id]);

    useEffect(() => { void load(); }, [load]);

    const end = async (id: string) => {
        setEnding(id);
        try {
            await api.delete(`/admin/staff/sessions/${id}`);
            notify.success('Session ended');
            await load();
        } catch (err) {
            notify.error(err, "Couldn't end the session.");
        } finally {
            setEnding('');
        }
    };

    return (
        <AdminModal isOpen onClose={onClose} title={`Sessions for ${member.name || 'staff member'}`} size="lg">
            <p className="text-sm text-km-text-secondary mb-4">A session ends after 30 minutes without use, or 12 hours after sign-in at most. Only two-code sign-ins appear here.</p>
            {error && <p role="alert" className="text-sm text-red-600">{error}</p>}
            {!sessions && !error && <SkeletonRows rows={2} />}
            {sessions && sessions.length === 0 && <EmptyState icon={UsersIcon} title="No sessions yet" description="They have not signed in with both codes yet." />}
            {sessions && sessions.length > 0 && (
                <ul className="divide-y divide-km-border-subtle border border-km-border rounded-xl">
                    {sessions.map((s) => (
                        <li key={s.id} className="flex items-start justify-between gap-4 px-4 py-3">
                            <div className="min-w-0 text-sm">
                                <p className="font-medium text-km-heading">
                                    {when(s.created_at)}
                                    <span className="ml-2 align-middle">
                                        {s.active ? <StatusBadge tone="green">Active</StatusBadge> : <StatusBadge tone="neutral">{s.revoked_at ? 'Ended' : 'Expired'}</StatusBadge>}
                                    </span>
                                </p>
                                <p className="text-xs text-km-text-secondary truncate">Last used {when(s.last_seen_at)}{s.ip && ` · ${s.ip}`}</p>
                                {s.user_agent && <p className="text-xs text-km-text-muted truncate" title={s.user_agent}>{s.user_agent}</p>}
                            </div>
                            {s.active && canEnd && (
                                <button type="button" className={btn.secondary} onClick={() => void end(s.id)} disabled={ending === s.id}>
                                    {ending === s.id ? 'Ending…' : 'End'}
                                </button>
                            )}
                        </li>
                    ))}
                </ul>
            )}
        </AdminModal>
    );
}
