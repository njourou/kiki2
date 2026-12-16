import type { Metadata, Viewport } from 'next'
import { Inter } from 'next/font/google'
import './globals.css'

const inter = Inter({ subsets: ['latin'], variable: '--font-inter' })

export const metadata: Metadata = {
  title: 'Kiki Inbox',
  description: 'A calmer place for all your conversations.',
}

export const viewport: Viewport = { themeColor: '#111821', colorScheme: 'dark' }

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="en" className={`${inter.variable} bg-background`}><body className="font-sans antialiased">{children}</body></html>
}
