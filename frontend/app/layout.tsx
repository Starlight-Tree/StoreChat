import type { Metadata, Viewport } from "next";
import { Inter, Noto_Sans_JP } from "next/font/google";
import type { ReactNode } from "react";
import "./globals.css";

// 字体は、ビルドのときに取り込んで、この画面のサーバーから配る（ブラウザは Google へ取りに行かない）
const inter = Inter({ subsets: ["latin"], variable: "--font-inter", display: "swap" });
const notoSansJp = Noto_Sans_JP({ subsets: ["latin"], variable: "--font-noto", display: "swap" });

export const metadata: Metadata = {
  title: "StoreChat",
  description: "店舗の売上を、文章で聞いて確かめられます。",
};

export const viewport: Viewport = { colorScheme: "light dark" };

// 描画の前に、選んだテーマと、サイドパネル・「集計」の区画の開閉を適用する（ちらつき防止）
const PREPARE = `try{var d=document.documentElement,t=localStorage.getItem("storechat-theme");if(t==="light"||t==="dark")d.dataset.theme=t;if(localStorage.getItem("storechat-sidebar")==="closed")d.dataset.sidebar="closed";if(localStorage.getItem("storechat-reports")==="closed")d.dataset.reports="closed";if(localStorage.getItem("storechat-sessions")==="closed")d.dataset.sessions="closed"}catch(e){}`;

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="ja" className={`${inter.variable} ${notoSansJp.variable}`} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: PREPARE }} />
      </head>
      <body>{children}</body>
    </html>
  );
}
