import type { NextConfig } from "next";

const config: NextConfig = {
  experimental: { useTypeScriptCli: false, workerThreads: true },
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
