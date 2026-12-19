'use client';

import React from 'react';
import type { StaffMe } from '@/lib/adminNav';

/** The signed-in staff member (GET /api/staff/me), loaded once by the admin layout. null while it
 * loads or if it failed. */
export const StaffContext = React.createContext<{ me: StaffMe | null; loaded: boolean }>({ me: null, loaded: false });

export function useStaffMe() {
    return React.useContext(StaffContext);
}
