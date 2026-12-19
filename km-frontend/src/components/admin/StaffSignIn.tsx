'use client';

// Shared pieces of the staff sign-in (/admin/login) and invite join (/admin/join): the card,
// the 6-digit code step and the error line. The backend checks a code from the SMS, then one
// from email, and only then signs in.

import React from 'react';
import Link from 'next/link';
import { ArrowLeftIcon, CircleNotchIcon, WarningCircleIcon } from '@phosphor-icons/react';
import BrandLogo from '@/components/km/BrandLogo';
import OtpInput from '@/components/ui/OtpInput';
import { btn } from '@/components/admin/ui';

/** The SMS code has 4 digits (the registered SMS template), the email code 6 */
export const SMS_CODE_LENGTH = 4;
export const EMAIL_CODE_LENGTH = 6;
export const emptyCode = (length = EMAIL_CODE_LENGTH) => Array.from({ length }, () => '');

/** What a code step answers: another code is on its way by email, or the person is signed in */
export interface StaffStepResult {
    step: 'email' | 'done';
    email_hint?: string;
    /** Who signed in (step "done"); the staff cookie itself is HttpOnly */
    staff?: { id: string; name: string; role_key: string; role_name: string };
    /** Signed in with the SMS code alone (no email on the account yet) */
    single_factor?: boolean;
    notice?: string;
}

/**
 * Whether a code step finished the sign-in. The backend set the staff session cookie; nothing is
 * stored in the browser, and the member sign-in on this browser (if any) is left as it is.
 */
export function finishStaffSignIn(res: StaffStepResult): boolean {
    return res.step === 'done' && Boolean(res.staff);
}

export function StaffAuthCard({ title, subtitle, error, children }: {
    title: string;
    subtitle: React.ReactNode;
    error?: string;
    children: React.ReactNode;
}) {
    return (
        <div className="min-h-screen bg-km-surface flex flex-col">
            <div className="p-6">
                <Link href="/" className="inline-flex items-center gap-2 text-sm font-medium text-km-text-secondary hover:text-km-link transition-colors">
                    <ArrowLeftIcon size={16} aria-hidden="true" />
                    Back to Kaammilega
                </Link>
            </div>
            <main className="flex-1 flex items-center justify-center px-4 pb-16">
                <div className="w-full max-w-sm bg-km-surface-card rounded-2xl border border-km-border shadow-sm p-8">
                    <BrandLogo size="md" />
                    <h1 className="mt-6 text-xl font-bold text-km-heading">{title}</h1>
                    <p className="mt-1 text-sm text-km-text-secondary">{subtitle}</p>
                    {error && (
                        <p role="alert" className="mt-5 flex items-start gap-2 rounded-xl border border-red-200 bg-red-50 px-3 py-2.5 text-sm text-red-700">
                            <WarningCircleIcon size={18} className="shrink-0 mt-px" aria-hidden="true" />
                            {error}
                        </p>
                    )}
                    {children}
                </div>
            </main>
        </div>
    );
}

/** One code step: six boxes that submit by themselves when full, plus a button */
export function CodeStepForm({ length, label, code, setCode, busy, invalid, onSubmit, onBack, backLabel, submitLabel }: {
    length: number;
    label: string;
    code: string[];
    setCode: (next: string[]) => void;
    busy: boolean;
    invalid: boolean;
    onSubmit: (code: string) => void;
    onBack: () => void;
    backLabel: string;
    submitLabel: string;
}) {
    const joined = code.join('');
    return (
        <form onSubmit={(e) => { e.preventDefault(); if (joined.length === length) onSubmit(joined); }} className="mt-6 space-y-5">
            <div>
                <div className="flex items-center justify-between mb-1.5">
                    <span className="text-sm font-medium text-km-heading">{label}</span>
                    <button type="button" onClick={onBack} className="text-sm font-medium text-km-link hover:underline cursor-pointer">
                        {backLabel}
                    </button>
                </div>
                <OtpInput
                    length={length}
                    value={code}
                    align="start"
                    disabled={busy}
                    invalid={invalid}
                    onChange={(next) => {
                        setCode(next);
                        if (next.join('').length === length) onSubmit(next.join(''));
                    }}
                />
            </div>
            <button type="submit" disabled={busy || joined.length < length} className={`${btn.primary} w-full`}>
                {busy && <CircleNotchIcon size={16} className="animate-spin" aria-hidden="true" />}
                {submitLabel}
            </button>
        </form>
    );
}
