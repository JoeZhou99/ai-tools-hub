/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  // Standalone output bundles the Node server + minimal node_modules into
  // .next/standalone/. The production Dockerfile copies just that folder and
  // .next/static, so the runtime image is ~150MB instead of dragging the
  // whole monorepo node_modules tree along.
  output: "standalone",
  // portal-api lives at :8080 in dev; portal-web reads catalog data from it
  // both server-side (RSC fetches) and through optional rewrites for any
  // browser-side calls we add later.
  async rewrites() {
    const target = process.env.PORTAL_API_URL ?? "http://localhost:8080";
    return [{ source: "/api/portal/:path*", destination: `${target}/api/v1/:path*` }];
  },
};

export default nextConfig;
