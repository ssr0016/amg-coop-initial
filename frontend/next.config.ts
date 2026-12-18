import type { NextConfig } from "next";

const config: NextConfig = {
  output: process.env.MARKET_STANDALONE_BUILD === "1" ? "standalone" : undefined,
  experimental: { useTypeScriptCli: false, workerThreads: true },
  async redirects() {
    const origin = process.env.MARKET_ORIGIN ?? "";
    if (process.env.NODE_ENV !== "development" || !/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) return [];
    return [{
      source: "/:path*",
      has: [
        { type: "host", value: "localhost" },
        { type: "header", key: "accept", value: ".*text/html.*" },
      ],
      destination: `${origin}/:path*`,
      permanent: false,
    }];
  },
  async rewrites() {
    const backend = process.env.MARKET_API_URL ?? "http://127.0.0.1:8080";
    return [{ source: "/api/:path*", destination: `${backend}/api/:path*` }];
  },
  webpack(config) {
    config.module.rules.push({
      test: /globals\.css$/,
      enforce: "pre",
      use: ["@tailwindcss/turbopack"],
    });
    return config;
  },
};

export default config;
