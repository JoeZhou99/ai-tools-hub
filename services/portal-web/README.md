# portal-web

> The browser-facing portal for searching, publishing, and managing MCPs and Skills.

## Status

**M1 catalog read-only.** Boots, talks to a running `portal-api`, lists
packages, renders detail + version history. Auth, publish-from-browser, and
the approval inbox land in M2.

## Design system

Linear-inspired. The full token sheet lives at [`./DESIGN.md`](./DESIGN.md)
(via [VoltAgent/awesome-design-md](https://github.com/VoltAgent/awesome-design-md)) — anything chromatic that isn't the
brand indigo / accent violet token is a bug. Re-check the file before
adding new components.

Concretely:

| Token | Value |
|---|---|
| Page background | `#08090a` |
| Panel background | `#0f1011` |
| Surface (card / dropdown) | `#191a1b` |
| Primary text | `#f7f8f8` (never pure white) |
| Brand indigo (CTA) | `#5e6ad2` |
| Accent violet (links / active) | `#7170ff` |
| Default border | `rgba(255, 255, 255, 0.08)` |

All Inter Variable text runs with OpenType `cv01` and `ss03` enabled — these
features are *not* decoration; without them you get generic Inter, not
Linear's Inter.

## Tech stack

| Concern | Choice |
|---|---|
| Framework | Next.js 15 (App Router) |
| Language | TypeScript |
| UI | Tailwind CSS v4 + hand-rolled atoms |
| Data | Server Components → REST against `portal-api` |
| Build | `next build` (Bazel wiring lands in M2) |

## Local development

```bash
cd services/portal-web
npm install
PORTAL_API_URL=http://localhost:8080 npm run dev
# → http://localhost:3000
```

Make sure the rest of the stack is running first:

```bash
docker compose -f deploy/local/docker-compose.yml up -d
```

## Layout

```
portal-web/
├── DESIGN.md                      # source-of-truth tokens (Linear-inspired)
├── app/
│   ├── layout.tsx
│   ├── page.tsx                   # catalog (consumes /api/v1/packages)
│   ├── globals.css                # Tailwind v4 + tokens transcribed from DESIGN.md
│   ├── packages/[kind]/[ns]/[name]/page.tsx
│   ├── subscriptions/page.tsx
│   ├── publish/page.tsx
│   ├── settings/page.tsx
│   └── login/page.tsx
├── components/
│   ├── AppShell.tsx               # top bar + sidebar
│   └── ui.tsx                     # Card / Pill / Badge / Button / Code …
├── lib/
│   └── api.ts                     # tiny portal-api client
├── package.json
├── next.config.mjs
├── postcss.config.mjs
└── tsconfig.json
```
