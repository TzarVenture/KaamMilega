import type { BadgeTone } from '@/components/admin/ui';

/** Instant Milega worker KYC, as the staff endpoints under /admin/instant-kyc return it */
export type KycStatus = 'pending' | 'under_review' | 'verified' | 'rejected' | 'resubmission_required' | 'expired';

export interface WorkerKyc {
    user_id: string;
    /** The status with expiry applied */
    effective_status: KycStatus;
    name: string;
    mobile: string;
    id_type: string;
    id_last4: string;
    id_back_file?: string;
    dl_last4?: string;
    dl_front_file?: string;
    dl_back_file?: string;
    dl_expires_on?: string;
    submitted_at: string;
    reviewed_at?: string;
    reason?: string;
    expires_at?: string;
}

export const KYC_PATH = '/admin/instant-kyc';

export const KYC_STATUS: Record<KycStatus, { tone: BadgeTone; label: string }> = {
    pending: { tone: 'amber', label: 'Waiting' },
    under_review: { tone: 'blue', label: 'Being checked' },
    verified: { tone: 'green', label: 'Approved' },
    rejected: { tone: 'red', label: 'Rejected' },
    resubmission_required: { tone: 'orange', label: 'Asked to send again' },
    expired: { tone: 'neutral', label: 'Expired' },
};

const ID_TYPES: Record<string, string> = {
    aadhaar: 'Aadhaar',
    pan: 'PAN card',
    voter_id: 'Voter ID',
    passport: 'Passport',
    driving_licence: 'Driving licence',
};

export const idTypeName = (type: string) => ID_TYPES[type] || type;

export const workerName = (k: Pick<WorkerKyc, 'name'>) => k.name || 'Worker without a name';

/** Only these can be approved, rejected or sent back */
export const canDecide = (status: KycStatus) => status === 'pending' || status === 'under_review';

export const kycDay = (iso: string) =>
    new Date(iso).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'Asia/Kolkata' });
