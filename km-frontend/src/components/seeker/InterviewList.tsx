"use client";

import { useTranslations } from "next-intl";
import InterviewCard from "@/components/seeker/InterviewCard";
import SeekerEmpty from "@/components/seeker/SeekerEmpty";
import type { MyInterview } from "@/lib/api/seeker";

export const INTERVIEWS_ART = "/seeker-interviews-art.svg";
const ART = INTERVIEWS_ART;
/** An interview stays under "Upcoming" until an hour after its start */
const GRACE = 60 * 60 * 1000;

/** Splits interviews into upcoming (soonest first) and past or cancelled (latest first) */
export function splitInterviews(list: MyInterview[], now: number) {
    const upcoming = list
        .filter((iv) => iv.status !== "Cancelled" && iv.status !== "Completed" && new Date(iv.scheduled_at).getTime() + GRACE >= now)
        .sort((a, b) => +new Date(a.scheduled_at) - +new Date(b.scheduled_at));
    const past = list.filter((iv) => !upcoming.includes(iv)).sort((a, b) => +new Date(b.scheduled_at) - +new Date(a.scheduled_at));
    return { upcoming, past };
}

/** The interview list once loaded: the next one featured, the rest upcoming, then past and cancelled */
export function InterviewList({ list, now }: { list: MyInterview[]; now: number }) {
    const t = useTranslations("seekerJobs");
    const { upcoming, past } = splitInterviews(list, now);
    const [next, ...later] = upcoming;

    return (
        <div className="space-y-8">
            {next ? (
                <section aria-labelledby="iv-upcoming" className="space-y-3">
                    <h2 id="iv-upcoming" className="text-lg font-semibold text-km-heading">{t("interviews.upcoming", { count: upcoming.length })}</h2>
                    <InterviewCard iv={next} past={false} featured now={now} />
                    {later.map((iv) => <InterviewCard key={iv.id} iv={iv} past={false} now={now} />)}
                </section>
            ) : (
                <SeekerEmpty art={ART} title={t("interviews.emptyTitle")} text={t("interviews.emptyText")} action={{ href: "/applications", label: t("interviews.myApplications") }} />
            )}
            {past.length > 0 && (
                <section aria-labelledby="iv-past" className="space-y-3">
                    <h2 id="iv-past" className="text-lg font-semibold text-km-heading">{t("interviews.past")}</h2>
                    {past.map((iv) => <InterviewCard key={iv.id} iv={iv} past now={now} />)}
                </section>
            )}
        </div>
    );
}

