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
    viewport: { width: 1280, height: 900 },
  },
});
