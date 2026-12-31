import { defineConfig } from "@playwright/test";

// サーバーは scripts/e2e.sh が起動する
export default defineConfig({
  testDir: "./e2e",
  reporter: [["list"]],
  workers: 1,
  timeout: 30_000,
  expect: { timeout: 5_000 },
  use: {
    baseURL: process.env.E2E_BASE_URL ?? "http://localhost:13000",
    locale: "ja-JP",
    timezoneId: "Asia/Tokyo",
    // 1280px 以上では、最初の画面で聞いた答えが右のパネルに出る（docs/adr/0094-conversation-panel.md）。既定は、会話のページへ移る幅にする
    viewport: { width: 1279, height: 900 },
  },
});
