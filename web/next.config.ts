import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Cache Components makes data fetching dynamic by default. This app never
  // opts anything into "use cache": availability must be evaluated by the API
  // on every request.
  cacheComponents: true,
  partialPrefetching: true,
  poweredByHeader: false,
  experimental: {
    // Evidence uploads (10 MB limit enforced by the API) pass through a server action.
    serverActions: { bodySizeLimit: "11mb" },
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
