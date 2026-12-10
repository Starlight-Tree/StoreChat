import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Cloud Run に載せる。.next/standalone/server.js に、動くのに要る依存だけがまとまる
  output: "standalone",
  // `next dev` が AGENTS.md を自動で作るのを止める（このリポジトリの AGENTS.md は手で書く）
  agentRules: false,
  devIndicators: false,
  poweredByHeader: false,
};

export default nextConfig;
