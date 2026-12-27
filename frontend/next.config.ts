import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Cloud Run に載せる。.next/standalone/server.js に、動くのに要る依存だけがまとまる
  output: "standalone",
  // `next dev` が AGENTS.md を自動で作るのを止める（AI への指示は CLAUDE.md に手で書く。docs/adr/0073-claude-md-only.md）
  agentRules: false,
  devIndicators: false,
  poweredByHeader: false,
};

export default nextConfig;
