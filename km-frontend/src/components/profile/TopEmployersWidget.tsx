'use client';

import React from 'react';
import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { ArrowSquareOutIcon, BuildingOfficeIcon, CaretRightIcon, CheckCircleIcon } from '@phosphor-icons/react';
import api from '@/lib/axios';
import { HiringCompany, companiesFromApi } from '@/lib/constants/companies';
import CompanyLogo from '@/components/ui/CompanyLogo';

interface TopEmployersWidgetProps {
    companies?: HiringCompany[];
    limit?: number;
    className?: string;
}

export const TopEmployersWidget: React.FC<TopEmployersWidgetProps> = ({
    companies,
    limit = 3,
    className = '',
}) => {
    const t = useTranslations('profileForms');
    // Registered employers only. Without a `companies` prop the widget loads them itself, and it
    // renders nothing when there are none (no showcase list or invented ratings).
    const [loaded, setLoaded] = React.useState<HiringCompany[] | null>(null);

    React.useEffect(() => {
        if (companies) return;
        let alive = true;
        api.get(`/companies/top?limit=${limit}`)
            .then((res) => alive && setLoaded(companiesFromApi(res)))
            .catch(() => alive && setLoaded([]));
        return () => {
            alive = false;
        };
    }, [companies, limit]);

    const list = (companies ?? loaded ?? []).slice(0, limit);
    if (list.length === 0) return null;

    return (
        <div className={`bg-km-surface-card rounded-2xl p-5 border border-km-border font-sans ${className}`}>
            <div className="flex justify-between items-center mb-4">
                <div className="flex items-center gap-2">
                    <BuildingOfficeIcon size={20} className="text-km-text-secondary" aria-hidden="true" />
                    <h3 className="font-semibold text-km-heading text-base">{t('topEmployers.title')}</h3>
                </div>
                <Link
                    href="/jobs"
                    className="text-xs font-bold text-km-heading hover:text-km-primary-dark hover:underline inline-flex items-center gap-0.5 dark:hover:text-km-link"
                >
                    <span>{t('topEmployers.browseJobs')}</span>
                    <CaretRightIcon weight="bold" size={14} />
                </Link>
            </div>

            <div className="space-y-3.5">
                {list.map((comp) => {
                    // The company page and its jobs when we know the company, else a job search for its name
                    const pageHref = comp.id ? `/company/${comp.id}` : `/jobs?q=${encodeURIComponent(comp.name)}`;
                    const searchHref = comp.id ? `/company/${comp.id}/jobs` : pageHref;

                    return (
                        <div
                            key={comp.name}
                            className="p-3 rounded-xl border border-km-border bg-km-surface flex flex-col gap-2.5"
                        >
                            <div className="flex items-start gap-3">
                                <CompanyLogo src={comp.logo} name={comp.name} className="w-11 h-11" />

                                <div className="min-w-0 flex-1">
                                    <div className="flex items-center gap-1.5">
                                        <Link
                                            href={pageHref}
                                            className="font-semibold text-sm text-km-heading hover:underline truncate"
                                        >
                                            {comp.name}
                                        </Link>
                                        {comp.verified && (
                                            <span title={t('topEmployers.verified')} className="shrink-0 text-blue-500 dark:text-blue-400">
                                                <CheckCircleIcon weight="fill" size={13} className="fill-blue-500 text-white" />
                                            </span>
                                        )}
                                    </div>
                                    {comp.category && (
                                        <p className="text-xs text-km-text-secondary truncate mt-0.5">{comp.category}</p>
                                    )}
                                    {comp.location && (
                                        <p className="text-xs text-km-text-secondary mt-0.5">{comp.location}</p>
                                    )}
                                </div>
                            </div>

                            <Link href={searchHref} className="w-full h-9 px-3 bg-km-surface-card hover:bg-km-primary text-km-heading hover:text-white border border-km-border hover:border-km-primary rounded-lg text-xs font-semibold transition-colors flex items-center justify-center gap-1">
                                <span>{t('topEmployers.viewJobs')}</span>
                                <ArrowSquareOutIcon size={12} aria-hidden="true" />
                            </Link>
                        </div>
                    );
                })}
            </div>
        </div>
    );
};

export default TopEmployersWidget;
