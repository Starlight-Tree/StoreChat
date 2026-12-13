// 画面の E2E（MVP）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test, type Page } from "@playwright/test";

async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

async function ask(page: Page, question: string) {
  await page.getByLabel("質問を入力").fill(question);
  await page.getByRole("button", { name: "送信" }).click();
}

test("T-51: グラフの値と、表の値が一致する", async ({ page }) => {
  await login(page);
  await ask(page, "月別の店舗売上を見せて");

  const chart = page.getByRole("img", { name: /月別・店舗別の売上の棒グラフ/ });
  await expect(chart).toBeVisible();
  // 棒 1 本ごとに「月 店舗 金額円」を持つ
  const fromChart = await chart.locator("[data-bar]").evaluateAll((bars) => bars.map((bar) => bar.getAttribute("data-bar") ?? ""));

  await page.getByRole("button", { name: "表", exact: true }).click();
  const rows = page.getByRole("table").locator("tbody tr");
  await expect(rows).toHaveCount(6);
  const fromTable = await rows.evaluateAll((trs) =>
    trs.map((tr) => `${Array.from(tr.querySelectorAll("th, td"), (cell) => cell.textContent?.trim()).join(" ")}円`),
  );

  expect(fromChart.sort()).toEqual(fromTable.sort());
  expect(fromChart).toContain("2026年9月 新宿店 2,600円");
});

test("T-52: 断る質問を送ると、理由が出て、グラフも表も出ない", async ({ page }) => {
  await login(page);
  await ask(page, "競合店の売上は？");

  await expect(page.getByText("競合店の売上は、このアプリのデータにありません。推測では答えません。")).toBeVisible();
  await expect(page.getByRole("img", { name: /棒グラフ/ })).toHaveCount(0);
  await expect(page.getByRole("table")).toHaveCount(0);
});

test("T-53: ログインせずに質問の画面を開くと、ログイン画面になる", async ({ page }) => {
  await page.goto("/");

  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByRole("button", { name: "ログイン", exact: true })).toBeVisible();
});
