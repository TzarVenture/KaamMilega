"use client";

import { Suspense, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { CalendarCheckIcon, ClipboardTextIcon, HourglassMediumIcon, MagnifyingGlassIcon, SealCheckIcon, WarningCircleIcon } from "@phosphor-icons/react";
import PageHero, { HeroAccent } from "@/components/km/PageHero";
import { ApplicationDetail, ApplicationListItem } from "@/components/seeker/ApplicationViews";
import SeekerEmpty, { HERO_BTN_ACCENT, HERO_BTN_OUTLINE } from "@/components/seeker/SeekerEmpty";
import { useSignedIn } from "@/lib/useSignedIn";
import { isActiveStatus, seekerApi, type AppStatus, type MatchProfile, type MyApplication } from "@/lib/api/seeker";

const ART = "/seeker-applications-art.svg";

type Tab = "all" | "replied" | "active" | "ended";
const TABS: Tab[] = ["all", "active", "replied", "ended"];
/** The employer has acted on it (moved it forward or turned it down) */
const employerReplied = (s: AppStatus) => s !== "Applied" && s !== "Withdrawn";
const inTab = (tab: Tab, s: AppStatus) =>
    tab === "all" || (tab === "replied" ? employerReplied(s) : tab === "active" ? isActiveStatus(s) : !isActiveStatus(s));

function ListSkeleton() {
    return (
        <div className="space-y-3" aria-hidden="true">
            {[0, 1, 2].map((n) => (
                <div key={n} className="space-y-3 rounded-2xl border border-km-border bg-km-surface-card p-4">
                    <div className="flex gap-3">
                        <div className="h-11 w-11 animate-shimmer rounded-xl bg-km-surface" />
                        <div className="flex-1 space-y-2">
                            <div className="h-4 w-2/3 animate-shimmer rounded bg-km-surface" />
                            <div className="h-3 w-1/3 animate-shimmer rounded bg-km-surface" />
                        </div>
                    </div>
                    <div className="h-1.5 animate-shimmer rounded-full bg-km-surface" />
                </div>
            ))}
        </div>
    );
}

function ApplicationsContent() {
    const t = useTranslations("seekerJobs");
    const router = useRouter();
    const pathname = usePathname();
    const params = useSearchParams();
    const selectedId = params.get("id");
    const tab = (TABS.includes(params.get("tab") as Tab) ? params.get("tab") : "all") as Tab;
    const signedIn = useSignedIn();

    const [apps, setApps] = useState<MyApplication[] | null>(null);
    const [failed, setFailed] = useState(false);
    const [reload, setReload] = useState(0);
    const [profile, setProfile] = useState<MatchProfile | null>(null);

    useEffect(() => {
        if (!signedIn) return;
        let alive = true;
        seekerApi.myApplications()
            .then((res) => { if (alive) { setApps(res || []); setFailed(false); } })
            .catch(() => { if (alive) setFailed(true); });
        return () => { alive = false; };
    }, [signedIn, reload]);

    // The profile, to show how well each application matches its job
    useEffect(() => {
        if (!signedIn) return;
        let alive = true;
        seekerApi.profile().then((p) => alive && setProfile(p || null)).catch(() => undefined);
        return () => { alive = false; };
    }, [signedIn]);

    const setQuery = (next: { id?: string | null; tab?: Tab }) => {
        const sp = new URLSearchParams(params.toString());
        if (next.id !== undefined) { if (next.id) sp.set("id", next.id); else sp.delete("id"); }
        if (next.tab) { if (next.tab === "all") sp.delete("tab"); else sp.set("tab", next.tab); }
        const qs = sp.toString();
        router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
    };

    const counts = useMemo(() => {
        const list = apps || [];
        return Object.fromEntries(TABS.map((k) => [k, list.filter((a) => inTab(k, a.status)).length])) as Record<Tab, number>;
    }, [apps]);
    const interviews = (apps || []).filter((a) => a.status === "Interviewing").length;
    const hired = (apps || []).filter((a) => a.status === "Hired").length;

    const shown = (apps || []).filter((a) => inTab(tab, a.status));
    const selected = apps?.find((a) => a.id === selectedId) || null;
    // Desktop shows the first application when none is picked
    const desktopPick = selected || shown[0] || null;

    const open = (id: string) => {
        setQuery({ id });
        if (window.matchMedia("(max-width: 1023px)").matches) window.scrollTo({ top: 0 });
    };
    const replaceApp = (a: MyApplication) => setApps((list) => (list || []).map((x) => (x.id === a.id ? a : x)));

    const hasList = signedIn && !failed && !!apps?.length;

    let body: React.ReactNode;
    if (!signedIn) {
        body = <SeekerEmpty art={ART} title={t("apps.signInTitle")} text={t("apps.signInText")} action={{ href: "/login?redirect=/applications", label: t("signIn") }} />;
    } else if (failed) {
        body = (
            <div role="alert" className="flex flex-col items-center rounded-2xl border border-km-border bg-km-surface-card px-6 py-12 text-center">
                <WarningCircleIcon size={32} weight="duotone" className="mb-2 text-red-600" aria-hidden="true" />
                <p className="font-semibold text-km-heading">{t("apps.loadFailed")}</p>
                <button type="button" onClick={() => { setFailed(false); setApps(null); setReload((n) => n + 1); }} className="btn-outline mt-4 h-11 px-5 text-sm">{t("retry")}</button>
            </div>
        );
    } else if (apps === null) {
        body = <ListSkeleton />;
    } else if (apps.length === 0) {
        body = <SeekerEmpty art={ART} title={t("apps.emptyTitle")} text={t("apps.emptyText")} action={{ href: "/jobs", label: t("apps.findJobs") }} />;
    } else {
        const list = shown.length === 0 ? (
            <p className="rounded-2xl border border-km-border bg-km-surface-card p-8 text-center text-sm text-km-text-secondary">{t(`apps.emptyTab.${tab}`)}</p>
        ) : (
            <ul className="space-y-3">
                {shown.map((a) => (
                    <li key={a.id}>
                        <ApplicationListItem app={a} active={desktopPick?.id === a.id} onOpen={() => open(a.id)} />
                    </li>
                ))}
            </ul>
        );

        body = (
            <div className="lg:grid lg:grid-cols-12 lg:items-start lg:gap-6">
                {/* Phones: the list, or one application full width */}
                <div className={`lg:col-span-5 ${selected ? "hidden lg:block" : ""}`}>{list}</div>
                <div className={`lg:col-span-7 lg:sticky lg:top-20 ${selected ? "" : "hidden lg:block"}`}>
                    {desktopPick && <ApplicationDetail key={desktopPick.id} app={desktopPick} profile={profile} onBack={() => setQuery({ id: null })} onWithdrawn={replaceApp} />}
                </div>
            </div>
        );
    }

    return (
        <div className="min-h-screen bg-km-surface pb-24 font-sans">
            {/* On a phone, an open application hides the hero so the details start at the top */}
            <div className={selected ? "hidden lg:block" : ""}>
                <PageHero
                    width="max-w-6xl"
                    overlap={hasList}
                    kicker={{ label: t("apps.kicker"), Icon: ClipboardTextIcon, tone: "jobs" }}
                    title={t.rich("apps.heroTitle", { accent: (c) => <HeroAccent>{c}</HeroAccent> })}
                    description={t("apps.heroText")}
                    highlights={hasList ? [
                        { Icon: HourglassMediumIcon, label: t("apps.statActive", { count: counts.active }) },
                        { Icon: CalendarCheckIcon, label: t("apps.statInterviews", { count: interviews }) },
                        { Icon: SealCheckIcon, label: t("apps.statHired", { count: hired }) },
                    ] : undefined}
                    art={{ src: ART, alt: "" }}
                >
                    <div className="flex flex-wrap gap-3">
                        <Link href="/jobs" className={HERO_BTN_ACCENT}>
                            <MagnifyingGlassIcon size={16} weight="bold" aria-hidden="true" />
                            {t("apps.findJobs")}
                        </Link>
                        {signedIn && (
                            <Link href="/interviews" className={HERO_BTN_OUTLINE}>
                                <CalendarCheckIcon size={16} weight="bold" aria-hidden="true" />
                                {t("apps.myInterviews")}
                            </Link>
                        )}
                    </div>
                </PageHero>
            </div>

            <div className={`relative z-20 mx-auto max-w-6xl px-4 sm:px-6 lg:px-8 ${!hasList ? "pt-6" : selected ? "pt-4 lg:-mt-10 lg:pt-0" : "-mt-10"}`}>
                {/* Filters, overlapping the hero */}
                {hasList && (
                    <div className={`mb-4 rounded-2xl border border-km-border bg-km-surface-card p-1.5 shadow-sm ${selected ? "hidden lg:block" : ""}`}>
                        <div role="tablist" aria-label={t("apps.title")} className="flex gap-1 overflow-x-auto">
                            {TABS.map((k) => (
                                <button
                                    key={k}
                                    type="button"
                                    role="tab"
                                    aria-selected={tab === k}
                                    onClick={() => setQuery({ tab: k, id: null })}
                                    className={`flex h-11 shrink-0 cursor-pointer items-center gap-2 rounded-xl px-4 text-sm font-semibold transition-colors sm:flex-1 sm:justify-center ${
                                        tab === k ? "bg-[#071A4D] text-white dark:bg-km-link" : "text-km-text-secondary hover:bg-km-surface hover:text-km-heading"
                                    }`}
                                >
                                    {t(`apps.tab.${k}`)}
                                    <span className={`min-w-6 rounded-full px-1.5 text-xs ${tab === k ? "bg-[#0B5ED7] text-white" : "bg-km-surface text-km-text-secondary"}`}>{counts[k]}</span>
                                </button>
                            ))}
                        </div>
                    </div>
                )}
                {body}
            </div>
        </div>
    );
}

export default function MyApplicationsPage() {
    return (
        <Suspense fallback={<div className="min-h-screen bg-km-surface" />}>
            <ApplicationsContent />
        </Suspense>
    );
}
