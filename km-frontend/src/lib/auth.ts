import { unregisterPushOnSignOut } from "@/lib/push/push";
import api from "./axios";
import { isAdminPath } from "./authPaths";

export interface StoredUser {
    id?: string;
    _id?: string;
    name?: string;
    email?: string;
    mobile?: string;
    roles?: string[];
    role?: string;
    is_registered?: boolean;
    avatar?: string;
    [key: string]: any;
}

/**
 * Saves non-sensitive profile display data to localStorage and sets the km_user_role cookie.
 * In accordance with industry standards, the secret JWT authentication token is NEVER stored
 * in localStorage; it is securely managed via the HttpOnly km_auth_token cookie set by the backend.
 */
export function saveSession(user: StoredUser, activeRole?: string) {
    if (typeof window === "undefined") return;

    try {
        // Purge token from localStorage so the secret JWT is never exposed to client-side scripts
        localStorage.removeItem("token");

        // Save harmless display info for instant UI rendering (avatar, name, etc.)
        localStorage.setItem("user", JSON.stringify(user));

        // One account can hold several roles (candidate + employer). The role cookie tracks the
        // portal currently in use: the portal just signed into, else the one already active.
        const roles = Array.isArray(user.roles) ? user.roles : (user.role ? [user.role] : ["user"]);
        const currentRole = getCurrentPortalRole();
        let portalRole = roles[0] || "user";
        if (activeRole && roles.includes(activeRole)) {
            portalRole = activeRole;
        } else if (currentRole && roles.includes(currentRole)) {
            portalRole = currentRole;
        }

        // Set readable role cookie for Next.js Edge Middleware (30 days, renewed by the backend while in use)
        document.cookie = `km_user_role=${portalRole}; Path=/; Max-Age=2592000; SameSite=Lax`;
    } catch (e) {
        console.error("Failed to save auth session:", e);
    }
}

/**
 * Re-saves the km_user_role cookie on each visit while a login is stored. The login itself renews
 * while in use, but this cookie was only written at sign-in and ran out after 30 days; the server
 * redirect in middleware.ts relies on it.
 */
export function refreshRoleCookie() {
    if (typeof window === "undefined") return;
    const user = getCurrentUser();
    if (!user) return;
    const roles = Array.isArray(user.roles) ? user.roles : (user.role ? [user.role] : ["user"]);
    const current = getCurrentPortalRole();
    const role = current && roles.includes(current) ? current : roles[0] || "user";
    document.cookie = `km_user_role=${role}; Path=/; Max-Age=2592000; SameSite=Lax`;
}

/**
 * Clears session credentials locally and on the server via /api/auth/logout.
 */
export async function clearSession() {
    if (typeof window === "undefined") return;

    try {
        localStorage.removeItem("token");
        localStorage.removeItem("user");

        // Expire the client-side role cookie
        document.cookie = "km_user_role=; Path=/; Expires=Thu, 01 Jan 1970 00:00:01 GMT; Max-Age=0;";

        // Remove this browser from push while the session is still valid, so the next person
        // on this device never gets this account’s notifications
        await unregisterPushOnSignOut().catch(() => {});

        // Notify backend to clear HttpOnly km_auth_token cookie
        await api.post("/auth/logout").catch(() => {});
    } catch (e) {
        console.error("Error during session logout:", e);
    }
}

/**
 * Checks if the user is authenticated (checks stored profile and role cookie). Always false on
 * admin pages: the admin area uses the staff sign-in only, so member features (notifications,
 * chat counts, push, language sync) stay off there even when the same browser is signed in as a
 * member.
 */
export function isAuthenticated(): boolean {
    if (typeof window === "undefined") return false;
    if (isAdminPath(window.location.pathname)) return false;
    try {
        const hasUser = Boolean(localStorage.getItem("user"));
        if (hasUser) return true;
        return document.cookie.includes("km_user_role=");
    } catch {
        return false;
    }
}

/**
 * Retrieves the currently logged-in user profile from localStorage.
 */
export function getCurrentUser(): StoredUser | null {
    if (typeof window === "undefined") return null;

    try {
        const stored = localStorage.getItem("user");
        if (!stored) return null;
        return JSON.parse(stored);
    } catch {
        return null;
    }
}

/**
 * Retrieves the primary role of the current user.
 */
export function getCurrentRole(): string {
    const user = getCurrentUser();
    if (!user) return "";
    const roles = Array.isArray(user.roles) ? user.roles : (user.role ? [user.role] : []);
    return roles[0] || "";
}

/**
 * Returns the portal the user is currently signed into (km_user_role cookie), e.g. "user" or "recruiter".
 */
export function getCurrentPortalRole(): string {
    if (typeof window === "undefined") return "";
    return document.cookie.match(/(?:^|;\s*)km_user_role=([^;]*)/)?.[1] || "";
}

/**
 * Checks if the current user has recruiter permissions.
 */
export function isRecruiter(): boolean {
    const user = getCurrentUser();
    if (!user) return false;
    const roles = Array.isArray(user.roles) ? user.roles : (user.role ? [user.role] : []);
    return roles.includes("recruiter");
}
