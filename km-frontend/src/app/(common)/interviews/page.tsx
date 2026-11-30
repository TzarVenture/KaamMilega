"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { CalendarBlankIcon, CalendarCheckIcon, CheckCircleIcon, ClipboardTextIcon, ClockIcon, WarningCircleIcon } from "@phosphor-icons/react";
import PageHero, { HeroAccent } from "@/components/km/PageHero";
import { InterviewList, splitInterviews } from "@/components/seeker/InterviewList";
import SeekerEmpty, { HERO_BTN_OUTLINE } from "@/components/seeker/SeekerEmpty";
import { useSignedIn } from "@/lib/useSignedIn";
import { seekerApi, type MyInterview } from "@/lib/api/seeker";

const ART = "/seeker-interviews-art.svg";
const WEEK = 7 * 24 * 60 * 60 * 1000;

export default function UserInterviewsPage() {
    const t = useTranslations("seekerJobs");
    const [list, setList] = useState<MyInterview[] | null>(null);
    const [failed, setFailed] = useState(false);
    const signedIn = useSignedIn();
    const [reload, setReload] = useState(0);
    const [now] = useState(Date.now);

    useEffect(() => {
        if (!signedIn) return;
        let alive = true;
        seekerApi.myInterviews()
            .then((res) => { if (alive) { setList(res || []); setFailed(false); } })
            .catch(() => alive && setFailed(true));
        return () => { alive = false; };
    }, [signedIn, reload]);

    const { upcoming, past } = splitInterviews(list || [], now);
    const thisWeek = upcoming.filter((iv) => new Date(iv.scheduled_at).getTime() - now < WEEK).length;
    const done = past.filter((iv) => iv.status === "Completed").length;

    let body: React.ReactNode;
    if (!signedIn) {
        body = <SeekerEmpty art={ART} title={t("interviews.signInTitle")} action={{ href: "/login?redirect=/interviews", label: t("signIn") }} />;
    } else if (failed) {
        body = (
            <div role="alert" className="flex flex-col items-center rounded-2xl border border-km-border bg-km-surface-card px-6 py-12 text-center">
                <WarningCircleIcon size={32} weight="duotone" className="mb-2 text-red-600" aria-hidden="true" />
                <p className="font-semibold text-km-heading">{t("interviews.loadFailed")}</p>
                <button type="button" onClick={() => { setFailed(false); setList(null); setReload((n) => n + 1); }} className="btn-outline mt-4 h-11 px-5 text-sm">{t("retry")}</button>
            </div>
        );
    } else if (list === null) {
        body = (
            <div className="space-y-3" aria-busy="true">
                {[0, 1].map((n) => <div key={n} className="h-48 animate-shimmer rounded-2xl border border-km-border bg-km-surface-card" />)}
            </div>
        );
    } else {
        body = <InterviewList list={list} now={now} />;
    }

    return (
        <div className="min-h-screen bg-km-surface pb-24 font-sans">
            <PageHero
                width="max-w-5xl"
                kicker={{ label: t("interviews.kicker"), Icon: CalendarBlankIcon, tone: "jobs" }}
                title={t.rich("interviews.heroTitle", { accent: (c) => <HeroAccent>{c}</HeroAccent> })}
                description={t("interviews.heroText")}
                highlights={signedIn && list?.length ? [
                    { Icon: CalendarCheckIcon, label: t("interviews.statUpcoming", { count: upcoming.length }) },
                    { Icon: ClockIcon, label: t("interviews.statWeek", { count: thisWeek }) },
                    { Icon: CheckCircleIcon, label: t("interviews.statDone", { count: done }) },
                ] : undefined}
                art={{ src: ART, alt: "" }}
            >
                {signedIn && (
                    <Link href="/applications" className={HERO_BTN_OUTLINE}>
                        <ClipboardTextIcon size={16} weight="bold" aria-hidden="true" />
                        {t("interviews.myApplications")}
                    </Link>
                )}
            </PageHero>
            <div className="mx-auto max-w-3xl px-4 pt-6 sm:px-6">{body}</div>
        </div>
    );
}
