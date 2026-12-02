import type { Metadata } from 'next';
import { AuthProvider } from '@/lib/auth-context';
import { ContentUpdateProvider } from '@/lib/content-update-context';
import { AppUpdateProvider } from '@/lib/app-update-context';
import ContentUpdateNotifier from '@/components/ContentUpdateNotifier';
import AppUpdateNotifier from '@/components/AppUpdateNotifier';
import './globals.css';

export const metadata: Metadata = {
  title: 'DevOps Learning Platform',
  description: 'DevOps learning platform built with Next.js.',
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className="dark">
      <head>
        <link rel="preconnect" href="https://fonts.googleapis.com" />
        <link rel="preconnect" href="https://fonts.gstatic.com" crossOrigin="anonymous" />
        <link href="https://fonts.googleapis.com/css2?family=IBM+Plex+Sans:wght@400;500;600;700&family=Space+Grotesk:wght@400;500;600;700&display=swap" rel="stylesheet" />
      </head>
      <body className="bg-bg text-text antialiased">
        <AuthProvider>
          <ContentUpdateProvider>
            <AppUpdateProvider>
              {children}
              <div className="pointer-events-none fixed bottom-5 right-5 z-50 flex flex-col items-end gap-2.5">
                <AppUpdateNotifier />
                <ContentUpdateNotifier />
              </div>
            </AppUpdateProvider>
          </ContentUpdateProvider>
        </AuthProvider>
      </body>
    </html>
  );
}
