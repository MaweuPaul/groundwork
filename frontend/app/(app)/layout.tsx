import { AppSidebar } from '@/components/shared/app-sidebar';
import DemoBanner from '@/components/shared/demo-banner';
import Header from '@/components/shared/header';
import SnapshotNotifier from '@/components/shared/snapshot-notifier';
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar';
import { getMe } from '@/lib/api';

export default async function AppLayout({ children }: { children: React.ReactNode }) {
  // A missing or rejected session already redirected to /login inside getMe.
  const me = await getMe();
  if (!me.ok) throw new Error(me.error);

  return (
    <SidebarProvider>
      <AppSidebar user={me.data} />
      {/* min-w-0: lets wide content (tables) scroll inside the page instead of widening it. */}
      <SidebarInset className="min-w-0">
        <Header />
        {me.data.demo_expires_at && <DemoBanner expiresAt={me.data.demo_expires_at} />}
        {children}
      </SidebarInset>
      {me.data.role === 'asset_holder' && <SnapshotNotifier />}
    </SidebarProvider>
  );
}
