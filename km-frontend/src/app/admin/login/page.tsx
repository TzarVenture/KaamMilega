'use client';

import React, { useState } from 'react';
import { useRouter } from 'next/navigation';
import { CircleNotchIcon } from '@phosphor-icons/react';
import api from '@/lib/axios';
import { errorText } from "@/lib/notify";
import { normalizeMobile } from '@/components/auth/AuthUI';
import { btn, field } from '@/components/admin/ui';
import { CodeStepForm, EMAIL_CODE_LENGTH, SMS_CODE_LENGTH, StaffAuthCard, emptyCode, finishStaffSignIn, type StaffStepResult } from '@/components/admin/StaffSignIn';

// Staff sign-in: a code by SMS to the mobile, then a code by email. Both are needed.
export default function AdminLoginPage() {
    const router = useRouter();
    const [mobile, setMobile] = useState('');
    const [code, setCode] = useState<string[]>(emptyCode());
    const [step, setStep] = useState<'MOBILE' | 'SMS' | 'EMAIL' | 'NOTICE'>('MOBILE');
    const [challengeId, setChallengeId] = useState('');
    const [emailHint, setEmailHint] = useState('');
    const [notice, setNotice] = useState('');
    const [isLoading, setIsLoading] = useState(false);
    const [error, setError] = useState('');

    const restart = () => {
        setStep('MOBILE');
        setCode(emptyCode());
        setError('');
    };

    const sendSMS = async (e: React.FormEvent) => {
        e.preventDefault();
        setIsLoading(true);
        setError('');
        try {
            const res = await api.post<unknown, { challenge_id: string }>('/staff/auth/start', { mobile });
            setChallengeId(res.challenge_id);
            setCode(emptyCode(SMS_CODE_LENGTH));
            setStep('SMS');
        } catch (err) {
            setError(errorText(err, "Couldn't send the code. Check the number and try again."));
        } finally {
            setIsLoading(false);
        }
    };

    const verify = async (value: string) => {
        setIsLoading(true);
        setError('');
        try {
            const path = step === 'SMS' ? '/staff/auth/verify-sms' : '/staff/auth/verify-email';
            const res = await api.post<unknown, StaffStepResult>(path, { challenge_id: challengeId, code: value });
            setCode(emptyCode());
            if (res.step === 'email') {
                setEmailHint(res.email_hint || 'your email');
                setStep('EMAIL');
                return;
            }
            if (!finishStaffSignIn(res)) {
                setError('Something went wrong. Try again.');
                return;
            }
            if (res.notice) {
                setNotice(res.notice);
                setStep('NOTICE');
                return;
            }
            router.push('/admin');
        } catch (err) {
            setError(errorText(err, "That code didn't work. Try again."));
            setCode(emptyCode());
        } finally {
            setIsLoading(false);
        }
    };

    const subtitle = {
        MOBILE: 'Use the mobile number on your admin account. We will send a code by SMS, then one by email.',
        SMS: `Step 1 of 2: enter the 4-digit code sent by SMS to ${mobile}.`,
        EMAIL: `Step 2 of 2: enter the 6-digit code sent to ${emailHint}.`,
        NOTICE: 'You are signed in.',
    }[step];

    return (
        <StaffAuthCard title="Admin sign in" subtitle={subtitle} error={error}>
            {step === 'MOBILE' && (
                <form onSubmit={sendSMS} className="mt-6 space-y-5">
                    <label className="block">
                        <span className={field.label}>Mobile number</span>
                        <input
                            type="tel"
                            inputMode="numeric"
                            autoComplete="tel"
                            required
                            autoFocus
                            placeholder="98765 43210"
                            value={mobile}
                            onChange={(e) => setMobile(normalizeMobile(e.target.value))}
                            className={`${field.input} font-inter`}
                        />
                    </label>
                    <button type="submit" disabled={isLoading || mobile.length < 10} className={`${btn.primary} w-full`}>
                        {isLoading && <CircleNotchIcon size={16} className="animate-spin" aria-hidden="true" />}
                        Send code
                    </button>
                </form>
            )}
            {(step === 'SMS' || step === 'EMAIL') && (
                <CodeStepForm
                    key={step}
                    length={step === 'SMS' ? SMS_CODE_LENGTH : EMAIL_CODE_LENGTH}
                    label={step === 'SMS' ? 'SMS code' : 'Email code'}
                    code={code}
                    setCode={(next) => { setCode(next); setError(''); }}
                    busy={isLoading}
                    invalid={Boolean(error)}
                    onSubmit={verify}
                    onBack={restart}
                    backLabel={step === 'SMS' ? 'Change number' : 'Start again'}
                    submitLabel={step === 'SMS' ? 'Check code' : 'Sign in'}
                />
            )}
            {step === 'NOTICE' && (
                <div className="mt-6 space-y-5">
                    <p className="rounded-xl border border-amber-200 bg-amber-50 px-3 py-2.5 text-sm text-amber-800">{notice}</p>
                    <button type="button" onClick={() => router.push('/admin')} className={`${btn.primary} w-full`}>
                        Continue to admin
                    </button>
                </div>
            )}
        </StaffAuthCard>
    );
}
