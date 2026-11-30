'use client';

import { useState } from 'react';
import { ApplicationDetail, ApplicationListItem } from '@/components/seeker/ApplicationViews';
import { InterviewList } from '@/components/seeker/InterviewList';
import type { AppStatus, MatchProfile, MyApplication, MyInterview } from '@/lib/api/seeker';

const D = 24 * 60 * 60 * 1000;
const iso = (offsetDays: number) => new Date(Date.now() + offsetDays * D).toISOString();

const job = (title: string, company: string, extra: Partial<NonNullable<MyApplication['job']>> = {}): MyApplication['job'] => ({
    id: 'job-' + title, title, company, location: 'Andheri East', city_name: 'Mumbai', salary_min: 18000, salary_max: 25000,
    job_type: 'Full-time', open: true, employer_verified: true, education: '12th Pass', experience_min: 0, experience_max: 2,
    requirements: ['Field sales', 'Two-wheeler'], posted_at: iso(-12), ...extra,
});

const app = (id: string, status: AppStatus, path: AppStatus[], j: MyApplication['job'], more: Partial<MyApplication> = {}): MyApplication => ({
    id, job_id: j?.id || '', recruiter_id: '6a0000000000000000000001', status, cover_letter: '', resume_url: 'x',
    created_at: iso(-10), updated_at: iso(-2), can_withdraw: status === 'Applied' || status === 'Shortlisted' || status === 'Interviewing',
    timeline: path.map((s, i) => ({ status: s, at: iso(-10 + i * 3) })), job: j, ...more,
});

const APPS: MyApplication[] = [
    app('a1', 'Interviewing', ['Applied', 'Shortlisted', 'Interviewing'], job('Field Sales Executive', 'Aura Farming Agency'), { cover_letter: 'I can join from Monday. I have my own bike.' }),
    app('a2', 'Applied', ['Applied'], job('Delivery Partner', 'Swift Logistics', { employer_verified: false, education: '10th Pass' })),
    app('a3', 'Shortlisted', ['Applied', 'Shortlisted'], job('Customer Support Executive', 'Aura Farming Agency', { open: false, city_name: 'Pune' })),
    app('a4', 'Hired', ['Applied', 'Shortlisted', 'Interviewing', 'Hired'], job('Warehouse Associate', 'Amar Services')),
    app('a5', 'Rejected', ['Applied', 'Shortlisted', 'Rejected'], job('Telecaller', 'Bright Calls')),
    app('a6', 'Withdrawn', ['Applied', 'Withdrawn'], undefined),
];

const PROFILE: MatchProfile = { city: 'Mumbai', work_experience: '1 Year', education_level: '12th Pass', skills: ['Field sales'], gender: '' };

const iv = (id: string, days: number, type: string, location: string, status: string, notes = '', changed = false): MyInterview => ({
    id, application_id: 'a1', candidate_id: 'me', scheduled_at: iso(days), type, location, status, notes,
    created_at: iso(-5), updated_at: changed ? iso(-1) : iso(-5),
    job: { id: 'j', title: 'Field Sales Executive', company: 'Aura Farming Agency' }, recruiter: { id: '6a0000000000000000000001', name: 'Priya' },
});

const INTERVIEWS: MyInterview[] = [
    iv('i1', 1, 'Video', 'https://meet.google.com/abc-defg-hij', 'Scheduled', 'Keep your Aadhaar and resume ready. The call takes about 20 minutes.', true),
    iv('i2', 4, 'In-person', 'Aura Farming Agency, 3rd floor, Andheri East, Mumbai', 'Scheduled'),
    iv('i3', 6, 'Phone', '', 'Scheduled'),
    iv('i4', -3, 'In-person', 'Lower Parel, Mumbai', 'Completed'),
    iv('i5', -6, 'Video', 'https://meet.google.com/xyz', 'Cancelled'),
];

/** Fills the applications and interviews parts with sample data, to judge the design (dev only) */
export default function SeekerPreview({ view }: { view: string }) {
    const [pick, setPick] = useState('a1');
    const [now] = useState(Date.now);
    if (view === 'interviews') {
        return <div className="mx-auto max-w-3xl bg-km-surface px-4 py-6"><InterviewList list={INTERVIEWS} now={now} /></div>;
    }
    const selected = APPS.find((a) => a.id === pick)!;
    return (
        <div className="mx-auto max-w-6xl bg-km-surface px-4 py-6 lg:grid lg:grid-cols-12 lg:items-start lg:gap-6">
            <ul className="space-y-3 lg:col-span-5">
                {APPS.map((a) => <li key={a.id}><ApplicationListItem app={a} active={a.id === pick} onOpen={() => setPick(a.id)} /></li>)}
            </ul>
            <div className="mt-6 lg:col-span-7 lg:mt-0">
                <ApplicationDetail key={selected.id} app={selected} profile={PROFILE} onBack={() => undefined} onWithdrawn={() => undefined} />
            </div>
        </div>
    );
}
