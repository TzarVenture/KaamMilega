/**
 * Application Feature Flags
 * Controls feature availability between local development and production.
 *
 * In local development, NEXT_PUBLIC_ENABLE_INSTANT_MILEGA=true in .env.local allows active engineering.
 * In production (live site), it defaults to false so InstantMilega is completely hidden & protected.
 */
export const FEATURES = {
    INSTANT_MILEGA: process.env.NEXT_PUBLIC_ENABLE_INSTANT_MILEGA === 'true',
    // Dark theme (toggle + theme script). Defaults: on for `next dev`, off for production builds.
    // Override with NEXT_PUBLIC_ENABLE_DARK_MODE=true|false; set it to true in production to launch.
    DARK_MODE: process.env.NEXT_PUBLIC_ENABLE_DARK_MODE
        ? process.env.NEXT_PUBLIC_ENABLE_DARK_MODE === 'true'
        : process.env.NODE_ENV !== 'production',
    // Languages (English, Hindi, Marathi, Gujarati: client Q71). Defaults: on for `next dev`, off for
    // production builds until the translations are reviewed; while off, everyone sees English.
    // Override with NEXT_PUBLIC_ENABLE_I18N=true|false.
    I18N: process.env.NEXT_PUBLIC_ENABLE_I18N
        ? process.env.NEXT_PUBLIC_ENABLE_I18N === 'true'
        : process.env.NODE_ENV !== 'production',
    // Footer links to the company and legal pages (FAQs, policies, About, How we work, Support,
    // Career). Off until the client sends their contact details, legal text and terms: the links
    // show but can't be clicked. Set NEXT_PUBLIC_ENABLE_INFO_PAGES=true to turn them on.
    INFO_PAGES: process.env.NEXT_PUBLIC_ENABLE_INFO_PAGES === 'true',
    // Videos on feed posts. Off until set to true; the backend needs ENABLE_VIDEO_POSTS=true too.
    VIDEO_POSTS: process.env.NEXT_PUBLIC_ENABLE_VIDEO_POSTS === 'true',
    // Stories (24-hour photo or video). Off until set to true; the backend needs ENABLE_STORIES=true too.
    STORIES: process.env.NEXT_PUBLIC_ENABLE_STORIES === 'true',
} as const;
