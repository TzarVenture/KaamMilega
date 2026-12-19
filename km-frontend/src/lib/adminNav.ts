// The admin menu and who sees what (admin platform phase A03). Each item names the permission its
// page needs to load; an item with `all` needs every one listed, `any` at least one. Hiding an item
// is only for looks: the backend checks every request.

export type StaffMe = {
    staff: { id: string; name: string; email?: string; role_key: string; role_name: string };
    permissions: string[];
    session: { id: string; created_at: string; expires_at: string; last_seen_at: string } | null;
    login_required: boolean;
    idle_limit_sec: number;
};

export type NavRule = {
    perm?: string;
    all?: string[];
    any?: string[];
    /** Only Super admins (the audit log) */
    superOnly?: boolean;
};

export const SUPER_ADMIN = 'super_admin';

/** Whether a staff member with these permissions and role may see an item. Nothing is visible
 * before the permissions load (me is null). */
export function allowed(rule: NavRule, me: Pick<StaffMe, 'permissions'> & { role_key?: string } | null): boolean {
    if (!me) return false;
    const has = (p: string) => me.permissions.includes(p);
    if (rule.superOnly && me.role_key !== SUPER_ADMIN) return false;
    if (rule.perm && !has(rule.perm)) return false;
    if (rule.all && !rule.all.every(has)) return false;
    if (rule.any && !rule.any.some(has)) return false;
    return true;
}

/** Keeps the items a staff member may see, and drops groups left empty. */
export function filterNav<T extends NavRule, G extends { items: T[] }>(groups: G[], me: Parameters<typeof allowed>[1]): G[] {
    return groups
        .map((g) => ({ ...g, items: g.items.filter((i) => allowed(i, me)) }))
        .filter((g) => g.items.length > 0);
}

/** The menu's permission per page (the permission of the data each page loads first). */
export const NAV_RULES: Record<string, NavRule> = {
    '/admin': { perm: 'dashboard.view' },
    '/admin/notifications': { perm: 'dashboard.view' },
    '/admin/reports': { any: ['users.export', 'payments.view'] },
    '/admin/users': { perm: 'users.view' },
    '/admin/companies': { perm: 'companies.verify' },
    '/admin/expert-requests': { perm: 'experts.approve' },
    '/admin/certifications': { perm: 'credentials.verify' },
    '/admin/police-verifications': { perm: 'credentials.verify' },
    '/admin/worker-kyc': { perm: 'workers.verify' },
    '/admin/staff': { perm: 'staff.manage' },
    '/admin/roles': { perm: 'roles.manage' },
    '/admin/audit': { perm: 'audit.view', superOnly: true },
    '/admin/jobs': { perm: 'jobs.moderate' },
    '/admin/job-city': { all: ['jobs.moderate', 'catalog.manage'] },
    '/admin/cities': { perm: 'catalog.manage' },
    '/admin/areas': { perm: 'catalog.manage' },
    '/admin/service-areas': { perm: 'catalog.manage' },
    '/admin/professions': { perm: 'catalog.manage' },
    '/admin/events': { perm: 'content.manage' },
    '/admin/learn-videos': { perm: 'content.manage' },
    '/admin/testimonials': { perm: 'content.manage' },
    '/admin/questions': { perm: 'content.manage' },
    '/admin/policies': { perm: 'content.manage' },
    '/admin/recruiter-plans': { perm: 'finance.config' },
    '/admin/coupons': { perm: 'finance.config' },
    '/admin/referrals': { perm: 'finance.config' },
    '/admin/ads': { perm: 'ads.manage' },
    '/admin/recruiter-ads': { perm: 'ads.manage' },
    '/admin/app-waitlist': { perm: 'users.view' },
    '/admin/payouts': { perm: 'payouts.manage' },
    '/admin/topup-refunds': { perm: 'payouts.manage' },
    '/admin/finance': { perm: 'payments.view' },
    '/admin/payments': { perm: 'payments.view' },
    '/admin/post-reports': { perm: 'reports.view' },
    '/admin/story-reports': { perm: 'reports.view' },
    '/admin/chat-reports': { perm: 'reports.view' },
    '/admin/disputes': { perm: 'disputes.resolve' },
    '/admin/session-reports': { perm: 'reports.view' },
    '/admin/experts-on-hold': { perm: 'experts.approve' },
};

/** The rule for an admin path (a detail page follows its list page). Unknown pages: no rule. */
export function ruleFor(pathname: string): NavRule | undefined {
    let best: string | undefined;
    for (const href of Object.keys(NAV_RULES)) {
        const match = href === '/admin' ? pathname === '/admin' : pathname === href || pathname.startsWith(href + '/');
        if (match && (!best || href.length > best.length)) best = href;
    }
    return best ? NAV_RULES[best] : undefined;
}
