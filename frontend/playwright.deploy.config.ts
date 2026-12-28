import { defineConfig } from "@playwright/test";

// 配備のあとの、本番の画面の確認（docs/adr/0078-check-after-deploy.md）。ふだんの E2E（playwright.config.ts）とは別に流す。
// 実行のログと成果物はだれでも読めるので、入力した文字が残る trace は取らない
export default defineConfig({
  testDir: "./deploy-check",
  reporter: [["list"]],
  workers: 1,
  retries: 1, // 本物の AI なので、1 回だけやり直す
  timeout: 120_000,
  expect: { timeout: 20_000 },
  use: {
    baseURL: process.env.DEPLOY_CHECK_URL ?? "https://storechat-web-s33nbbb4da-an.a.run.app",
    locale: "ja-JP",
    timezoneId: "Asia/Tokyo",
    viewport: { width: 1440, height: 1000 },
    screenshot: "only-on-failure",
    trace: "off",
  },
});
