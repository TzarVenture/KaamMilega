import { notFound } from 'next/navigation';
import SeekerPreview from './SeekerPreview';

// Design preview for My applications (default) and My interviews (?view=interviews) with sample data;
// never shipped to production
export default async function SeekerPreviewPage({ searchParams }: { searchParams: Promise<{ view?: string }> }) {
    if (process.env.NODE_ENV === 'production') notFound();
    const { view } = await searchParams;
    return <SeekerPreview view={view === 'interviews' ? 'interviews' : 'applications'} />;
}
