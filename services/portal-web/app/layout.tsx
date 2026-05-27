import type { Metadata } from "next";
import "./globals.css";
import { SessionRefresher } from "@/components/SessionRefresher";
import { getDictionary, getLocale, htmlLangFor } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";

export async function generateMetadata(): Promise<Metadata> {
  const dict = await getDictionary();
  return {
    title: `${dict.brand.name} ${dict.brand.role}`.trim(),
    description: dict.brand.tagline,
  };
}

// Tiny blocking script that reads the theme cookie and sets data-theme
// before first paint, preventing a flash of wrong theme if the server-
// rendered HTML is served from a cache without the cookie context.
const THEME_INIT_SCRIPT = `(function(){try{var m=document.cookie.match(/portal-theme=([^;]+)/);if(m&&m[1]==='light')document.documentElement.setAttribute('data-theme','light')}catch(e){}})()`;

export default async function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const locale = await getLocale();
  const theme = await getTheme();
  return (
    <html lang={htmlLangFor(locale)} data-theme={theme}>
      <head>
        <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
      </head>
      <body>
        <SessionRefresher />
        {children}
      </body>
    </html>
  );
}
