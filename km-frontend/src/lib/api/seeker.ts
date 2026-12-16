import api from '@/lib/axios';

// What a job seeker reads and does: job search, a job's page, saved jobs, applications, interviews.

export interface SeekerJob {
    id: string;
    title: string;
    company: string;
    city_name: string;
    area_name?: string;
    location: string;
    salary_min: number;
    salary_max: number;
    job_type: string;
    experience_min: number;
    experience_max: number;
    education?: string;
    gender?: string;
    description?: string;
    requirements?: string[];
    we_offer?: string[];
    status?: string;
    /** False once the job is paused, closed or removed */
    open?: boolean;
    created_at: string;
    recruiter_id?: string;
    applicant_count?: number;
    employer_verified?: boolean;
    company_logo?: string;
}

export interface JobsPage {
    jobs: SeekerJob[];
    total: number;
}

/** Search filters, kept in the page address so refresh, back and share keep them */
export interface JobSearch {
    q?: string;
    city?: string;
    /** Area ids: the industrial areas or sectors to look in */
    areas?: string[];
    types?: string[];
    salary?: number;
    exp?: number;
    gender?: string;
    edu?: string;
    posted?: number;
    /** 'applicants' sorts the shown page only: the count is worked out per job, not stored */
    sort?: 'newest' | 'salary' | 'applicants';
    page?: number;
}

export const JOB_TYPES = ['Full-time', 'Part-time', 'Contract', 'Freelance', 'Internship'] as const;
export const SALARY_STEPS = [5000, 10000, 15000, 20000, 30000] as const;
export const EXPERIENCE_STEPS = [0, 1, 2, 3, 5, 10] as const;
export const POSTED_STEPS = [1, 3, 7, 15] as const;
export const GENDERS = ['Male', 'Female'] as const;
/** Lowest to highest. A job seeker sees jobs asking for their level or below. */
export const EDUCATION_LEVELS = ['10th Pass', '12th Pass', 'Diploma', 'Graduation', 'Post Graduation'] as const;

/** The education values a job may ask for, for someone with this qualification */
export function educationUpTo(level: string): string[] {
    const i = EDUCATION_LEVELS.indexOf(level as (typeof EDUCATION_LEVELS)[number]);
    if (i < 0) return [];
    // "^" makes each an exact start match, so "Graduation" doesn't also pick "Post Graduation"
    return EDUCATION_LEVELS.slice(0, i + 1).map((e) => `^${e}`);
}

export const PAGE_SIZE = 10;

const num = (v: string | null) => {
    if (v === null || v.trim() === '') return undefined;
    const n = Number(v);
    return Number.isFinite(n) && n >= 0 ? n : undefined;
};

export function readSearch(sp: URLSearchParams): JobSearch {
    const types = (sp.get('type') || '').split(',').filter((t) => (JOB_TYPES as readonly string[]).includes(t));
    const areas = (sp.get('area') || '').split(',').filter((a) => /^[0-9a-f]{24}$/.test(a)).slice(0, 20);
    const gender = sp.get('gender') || '';
    const edu = sp.get('edu') || '';
    return {
        q: sp.get('q')?.trim() || undefined,
        city: sp.get('city')?.trim() || undefined,
        areas: areas.length ? areas : undefined,
        types: types.length ? types : undefined,
        salary: num(sp.get('salary')),
        exp: num(sp.get('exp')),
        gender: (GENDERS as readonly string[]).includes(gender) ? gender : undefined,
        edu: (EDUCATION_LEVELS as readonly string[]).includes(edu) ? edu : undefined,
        posted: num(sp.get('posted')),
        sort: sp.get('sort') === 'salary' || sp.get('sort') === 'applicants' ? (sp.get('sort') as 'salary' | 'applicants') : undefined,
        page: Math.max(1, num(sp.get('page')) || 1),
    };
}

export function writeSearch(s: JobSearch): string {
    const sp = new URLSearchParams();
    if (s.q) sp.set('q', s.q);
    if (s.city) sp.set('city', s.city);
    if (s.areas?.length) sp.set('area', s.areas.join(','));
    if (s.types?.length) sp.set('type', s.types.join(','));
    if (s.salary) sp.set('salary', String(s.salary));
    if (s.exp !== undefined) sp.set('exp', String(s.exp));
    if (s.gender) sp.set('gender', s.gender);
    if (s.edu) sp.set('edu', s.edu);
    if (s.posted) sp.set('posted', String(s.posted));
    if (s.sort === 'salary' || s.sort === 'applicants') sp.set('sort', s.sort);
    if (s.page && s.page > 1) sp.set('page', String(s.page));
    return sp.toString();
}

/** How many filters (not the search words, city or sort) are on */
export function filterCount(s: JobSearch) {
    return (s.areas?.length || 0) + (s.types?.length || 0) + (s.salary ? 1 : 0) + (s.exp !== undefined ? 1 : 0) + (s.gender ? 1 : 0) + (s.edu ? 1 : 0) + (s.posted ? 1 : 0);
}

export type AppStatus = 'Applied' | 'Shortlisted' | 'Interviewing' | 'Hired' | 'Rejected' | 'Withdrawn';

export interface ApplyState {
    applied: boolean;
    application_id?: string;
    status?: AppStatus;
    can_withdraw?: boolean;
    applied_at?: string;
}

export interface StageEvent {
    status: AppStatus;
    at: string;
}

export interface MyApplication {
    id: string;
    job_id: string;
    recruiter_id: string;
    status: AppStatus;
    cover_letter?: string;
    resume_url?: string;
    created_at: string;
    updated_at: string;
    timeline: StageEvent[];
    can_withdraw: boolean;
    job?: {
        id: string;
        title: string;
        company: string;
        company_logo?: string;
        employer_verified?: boolean;
        location: string;
        city_name: string;
        salary_min: number;
        salary_max: number;
        job_type: string;
        open: boolean;
        education?: string;
        gender?: string;
        experience_min?: number;
        experience_max?: number;
        requirements?: string[];
        posted_at?: string;
    };
}

/** The parts of the member's profile used to show how well they match a job */
export interface MatchProfile {
    city?: string;
    work_experience?: string;
    education_level?: string;
    skills?: string[];
    gender?: string;
}

export interface MyInterview {
    id: string;
    application_id: string;
    candidate_id: string;
    scheduled_at: string;
    type: string;
    location: string;
    status: 'Scheduled' | 'Completed' | 'Cancelled' | string;
    notes?: string;
    created_at: string;
    updated_at: string;
    job?: { id: string; title: string; company: string };
    recruiter?: { id: string; name: string; email?: string; mobile?: string; profile_image?: string };
}

export const seekerApi = {
    jobs: (s: JobSearch, limit = PAGE_SIZE) => {
        const params: Record<string, string | number> = { page: s.page || 1, limit };
        if (s.q) params.search = s.q;
        if (s.city) params.city = s.city;
        if (s.areas?.length) params.area_ids = s.areas.join(',');
        if (s.types?.length) params.job_types = s.types.join(',');
        if (s.salary) params.salary_min = s.salary;
        if (s.exp !== undefined) params.experience = s.exp;
        if (s.gender) params.genders = s.gender;
        if (s.edu) params.education = educationUpTo(s.edu).join(',');
        if (s.posted) params.posted_within = s.posted;
        if (s.sort === 'salary') params.sort = 'salary';
        return api.get<unknown, JobsPage>('/jobs', { params });
    },
    companyJobs: (recruiterId: string, page: number, limit = 20) =>
        api.get<unknown, JobsPage>('/jobs', { params: { recruiter_id: recruiterId, page, limit } }),
    job: (id: string) => api.get<unknown, SeekerJob>(`/jobs/${id}`),
    savedJobs: (ids: string[]) =>
        ids.length ? api.get<unknown, JobsPage>('/jobs/saved', { params: { ids: ids.join(',') } }) : Promise.resolve({ jobs: [], total: 0 } as JobsPage),
    savedIds: () => api.get<unknown, { bookmarked_jobs?: string[] }>('/user/bookmarks').then((r) => r?.bookmarked_jobs || []),
    /** Saves or un-saves; returns the new saved list when the server sends it */
    toggleSaved: (jobId: string) => api.post<unknown, { bookmarked_jobs?: string[] }>(`/user/bookmark/${jobId}`),
    applyState: (jobId: string) => api.get<unknown, ApplyState>(`/applications/check/${jobId}`),
    myApplications: () => api.get<unknown, MyApplication[]>('/applications/my'),
    withdraw: (id: string) => api.post<unknown, { status: AppStatus; updated_at: string; timeline: StageEvent[]; can_withdraw: boolean }>(`/applications/${id}/withdraw`),
    profile: () => api.get<unknown, MatchProfile>('/user/profile'),
    myInterviews: () => api.get<unknown, MyInterview[]>('/interviews/my', { params: { as: 'candidate' } }),
};

/** Applications that are still going (not hired, not rejected, not withdrawn) */
export const isActiveStatus = (s: AppStatus) => s === 'Applied' || s === 'Shortlisted' || s === 'Interviewing';
