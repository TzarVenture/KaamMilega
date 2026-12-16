'use client';

import { useTranslations } from 'next-intl';
import { EDUCATION_LEVELS, EXPERIENCE_STEPS, GENDERS, JOB_TYPES, POSTED_STEPS, SALARY_STEPS, type JobSearch } from '@/lib/api/seeker';
import { useJobText } from '@/components/jobs/useJobText';
import AreaPicker from '@/components/km/AreaPicker';
import { findCity, useAreas, useCities } from '@/lib/api/locations';
import InstantMilegaPromo from '@/components/jobs/InstantMilegaPromo';

interface Props {
    value: JobSearch;
    onChange: (next: Partial<JobSearch>) => void;
}

function Pill({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) {
    return (
        <button
            type="button"
            onClick={onClick}
            aria-pressed={on}
            className={`min-h-10 rounded-xl border px-3.5 text-sm font-medium transition-colors ${
                on
                    ? 'border-km-link bg-[#EBF3FE] text-km-link dark:bg-[#172A50]'
                    : 'border-km-border bg-km-surface-card text-km-text-secondary hover:border-km-link/50 hover:text-km-heading'
            }`}
        >
            {children}
        </button>
    );
}

function Group({ title, children }: { title: string; children: React.ReactNode }) {
    return (
        <fieldset className="border-b border-km-border py-4 first:pt-0 last:border-0">
            <legend className="mb-2.5 text-sm font-semibold text-km-heading">{title}</legend>
            <div className="flex flex-wrap gap-2">{children}</div>
        </fieldset>
    );
}

const rupees = (n: number) => `₹${n.toLocaleString('en-IN')}`;

/** The job search filters, as tappable choices. Used in the desktop side panel and the phone sheet. */
export default function JobFilters({ value, onChange }: Props) {
    const t = useTranslations('seekerJobs.filters');
    const { jobType, education, gender } = useJobText();
    const types = value.types || [];
    const ta = useTranslations('areas');
    const { list: cities } = useCities();
    const city = findCity(cities, value.city);
    const { list: areas } = useAreas(city?.id);
    const picked = value.areas || [];
    const pickedNames = areas.filter((a) => picked.includes(a.id)).map((a) => a.name);

    return (
        <div>
            <Group title={ta('label')}>
                {areas.length > 0 ? (
                    <AreaPicker
                        key={city?.id}
                        areas={areas}
                        selected={picked}
                        onToggle={(a) => {
                            const next = picked.includes(a.id) ? picked.filter((x) => x !== a.id) : [...picked, a.id];
                            onChange({ areas: next.length ? next : undefined });
                        }}
                        label={!picked.length ? ta('anyArea') : pickedNames.length === 1 && picked.length === 1 ? pickedNames[0] : ta('count', { count: picked.length })}
                        empty={!picked.length}
                        clearLabel={ta('anyArea')}
                        onClear={() => onChange({ areas: undefined })}
                        multiple
                    />
                ) : (
                    <p className="text-sm text-km-text-secondary">{city ? ta('cityHasNone') : ta('cityFirst')}</p>
                )}
            </Group>

            <Group title={t('jobType')}>
                {JOB_TYPES.map((jt) => (
                    <Pill
                        key={jt}
                        on={types.includes(jt)}
                        onClick={() => onChange({ types: types.includes(jt) ? types.filter((x) => x !== jt) : [...types, jt] })}
                    >
                        {jobType(jt)}
                    </Pill>
                ))}
                <div className="w-full"><InstantMilegaPromo /></div>
            </Group>

            <Group title={t('salary')}>
                <Pill on={!value.salary} onClick={() => onChange({ salary: undefined })}>{t('any')}</Pill>
                {SALARY_STEPS.map((s) => (
                    <Pill key={s} on={value.salary === s} onClick={() => onChange({ salary: s })}>{t('salaryAtLeast', { amount: rupees(s) })}</Pill>
                ))}
            </Group>

            <Group title={t('experience')}>
                <Pill on={value.exp === undefined} onClick={() => onChange({ exp: undefined })}>{t('any')}</Pill>
                {EXPERIENCE_STEPS.map((y) => (
                    <Pill key={y} on={value.exp === y} onClick={() => onChange({ exp: y })}>{y === 0 ? t('fresher') : t('years', { count: y })}</Pill>
                ))}
            </Group>

            <Group title={t('posted')}>
                <Pill on={!value.posted} onClick={() => onChange({ posted: undefined })}>{t('anyTime')}</Pill>
                {POSTED_STEPS.map((d) => (
                    <Pill key={d} on={value.posted === d} onClick={() => onChange({ posted: d })}>{d === 1 ? t('last24h') : t('lastDays', { count: d })}</Pill>
                ))}
            </Group>

            <Group title={t('education')}>
                <Pill on={!value.edu} onClick={() => onChange({ edu: undefined })}>{t('any')}</Pill>
                {EDUCATION_LEVELS.map((e) => (
                    <Pill key={e} on={value.edu === e} onClick={() => onChange({ edu: e })}>{education(e)}</Pill>
                ))}
            </Group>

            <Group title={t('gender')}>
                <Pill on={!value.gender} onClick={() => onChange({ gender: undefined })}>{t('any')}</Pill>
                {GENDERS.map((g) => (
                    <Pill key={g} on={value.gender === g} onClick={() => onChange({ gender: g })}>{gender(g)}</Pill>
                ))}
            </Group>
            <p className="-mt-1 text-xs text-km-text-secondary">{t('hint')}</p>
        </div>
    );
}
