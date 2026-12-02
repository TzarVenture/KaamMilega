import localFont from 'next/font/local';

// Anek (SIL OFL, src/app/fonts/OFL-Anek.txt) for the InstantMilega page only. One family drawn for
// Latin, Devanagari (Hindi, Marathi), Gujarati and Bengali, so every language reads as the same
// voice. Only the Latin file is preloaded; a script's file loads when that script is on screen.
const anekLatin = localFont({
    src: '../../fonts/anek-latin-latin-wght-normal.woff2',
    weight: '100 800',
    display: 'swap',
});

const anekDevanagari = localFont({
    src: '../../fonts/anek-devanagari-devanagari-wght-normal.woff2',
    weight: '100 800',
    display: 'swap',
    preload: false,
});

const anekGujarati = localFont({
    src: '../../fonts/anek-gujarati-gujarati-wght-normal.woff2',
    weight: '100 800',
    display: 'swap',
    preload: false,
});

const anekBangla = localFont({
    src: '../../fonts/anek-bangla-bengali-wght-normal.woff2',
    weight: '100 800',
    display: 'swap',
    preload: false,
});

/** font-family for the page: Latin first, then each script, then the site's own stack */
export const anekFamily = [
    anekLatin.style.fontFamily,
    anekDevanagari.style.fontFamily,
    anekGujarati.style.fontFamily,
    anekBangla.style.fontFamily,
    'var(--font-poppins)',
    'system-ui',
    'sans-serif',
].join(', ');
