'use client';

import React, { useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { CircleNotchIcon } from '@phosphor-icons/react';
import api from '@/lib/axios';
import { errorText } from '@/lib/notify';
import { normalizeMobile } from '@/components/auth/AuthUI';
import { btn, field } from '@/components/admin/ui';
import { CodeStepForm, EMAIL_CODE_LENGTH, SMS_CODE_LENGTH, StaffAuthCard, emptyCode, finishStaffSignIn, type StaffStepResult } from '@/components/admin/StaffSignIn';

interface InviteInfo {
    email: string;
    name: string;
    role_name: string;
    expires_at: string;
}

// Join the admin team from an email invite. The link carries its token after "#", which the
// browser never sends to a server; it is read once and taken out of the address bar.
export default function AdminJoinPage() {
    const router = useRouter();
    const [token, setToken] = useState('');
    const [invite, setInvite] = useState<InviteInfo | null>(null);
    const [step, setStep] = useState<'CHECKING' | 'INVALID' | 'MOBILE' | 'SMS' | 'EMAIL'>('CHECKING');
    const [mobile, setMobile] = useState('');
    const [challengeId, setChallengeId] = useState('');
    const [emailHint, setEmailHint] = useState('');
    const [code, setCode] = useState<string[]>(emptyCode());
    const [isLoading, setIsLoading] = useState(false);
    const [error, setError] = useState('');

    const started = useRef(false);
    useEffect(() => {
        // Run once: in development React runs effects twice, and the token is gone after the first
        if (started.current) return;
        started.current = true;
        const fromHash = new URLSearchParams(window.location.hash.slice(1)).get('token') || '';
        const fromQuery = new URLSearchParams(window.location.search).get('token') || '';
        const found = fromHash || fromQuery;
        window.history.replaceState(null, '', '/admin/join');
        if (!found) {
            setStep('INVALID');
            return;
        }
        setToken(found);
        api.post<unknown, InviteInfo>('/staff/join/check', { token: found })
            .then((info) => { setInvite(info); setStep('MOBILE'); })
            .catch((err) => { setError(errorText(err, 'This invite link has expired or was already used.')); setStep('INVALID'); });
    }, []);

    const sendSMS = async (e: React.FormEvent) => {
        e.preventDefault();
        setIsLoading(true);
        setError('');
        try {
            const res = await api.post<unknown, { challenge_id: string }>('/staff/join/start', { token, mobile });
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
                setEmailHint(res.email_hint || invite?.email || 'your email');
                setStep('EMAIL');
                return;
            }
            if (finishStaffSignIn(res)) router.push('/admin');
            else setError('Something went wrong. Try again.');
        } catch (err) {
            setError(errorText(err, "That code didn't work. Try again."));
            setCode(emptyCode());
        } finally {
            setIsLoading(false);
        }
    };

    const restart = () => {
        setStep('MOBILE');
        setCode(emptyCode());
        setError('');
    };

    const subtitle = {
        CHECKING: 'Checking your invite.',
        INVALID: 'This invite link does not work any more. Ask the person who invited you to send a new one.',
        MOBILE: invite ? `You are invited as ${invite.role_name}. Enter your mobile number: we will send a code by SMS, then one to ${invite.email}.` : '',
        SMS: `Step 1 of 2: enter the 4-digit code sent by SMS to ${mobile}.`,
        EMAIL: `Step 2 of 2: enter the 6-digit code sent to ${emailHint}.`,
    }[step];

    return (
        <StaffAuthCard title="Join the admin team" subtitle={subtitle} error={error}>
            {step === 'CHECKING' && (
                <p className="mt-6 flex items-center gap-2 text-sm text-km-text-secondary" role="status">
                    <CircleNotchIcon size={16} className="animate-spin text-km-link" aria-hidden="true" />
                    Checking
                </p>
            )}
            {step === 'INVALID' && (
                <Link href="/admin/login" className={`${btn.secondary} w-full mt-6`}>Go to admin sign in</Link>
            )}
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
                        <span className={field.hint}>If you already use Kaam Milega, use the same number: your account is linked.</span>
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
                    submitLabel={step === 'SMS' ? 'Check code' : 'Join and sign in'}
                />
            )}
        </StaffAuthCard>
    );
}
