// 用意した集計で答えられない質問を調べる（docs/adr/0072-bigquery-fallback.md）。Claude と調べる AI は、backend/e2e/fakeai の決まった返事。
import { expect, test, type Page } from "@playwright/test";
import type { ChatResponse } from "../lib/api";
import { ask, expectNoViolations, login } from "./helpers";

const EXPLORABLE = "店舗の立地ごとの、今月の客単価は？";
const UNEXPLORABLE = "調べても答えられない質問";
const REFUSAL = "その集計は、まだできません。売上・在庫・お客さんの数字と、販売数の予測なら聞けます。";
const EXPLORED = "確かめていない答えです。用意した集計に無いので、AI が SQL を書いて調べました。";
const WAITING = "用意した集計に無いので、データを調べています（20 秒ほど）";

const exchange = (page: Page) => page.locator(".exchange").last();
const answer = (page: Page) => exchange(page).locator(".answer");
const pastConversation = (page: Page, title: string) => page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: title }).first();

test("T-578: 調べている間は、そのことが出て、答えが返ると、印・表・期間・SQL に替わる", async ({ page }) => {
  await login(page);
  // 調べる求めを、合図まで止める
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/chat/explore", async (route) => {
    await held;
    await route.continue();
  });
  await ask(page, EXPLORABLE);
  await expect(exchange(page).getByRole("status")).toHaveText(WAITING);
  await expect(answer(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "送信" })).toBeDisabled();

  release();
  await expect(answer(page)).toHaveText(EXPLORED);
  await expect(exchange(page).getByText("確かめていない答え", { exact: true })).toBeVisible();
  const table = exchange(page).getByRole("table");
  await expect(table.getByRole("columnheader")).toHaveText([/^立地/, /^客単価/]);
  await expect(table.locator("tbody tr")).toHaveText([/駅前\s*1,312\.7/, /郊外\s*1,545\.7/]);
  await expect(exchange(page).getByRole("group", { name: "根拠" })).toContainText("期間: 2026-11-01 〜 2026-11-30");

  // SQL は畳んであり、押すと開く
  const sql = exchange(page).getByText("SELECT location_type");
  await expect(sql).toBeHidden();
  await exchange(page).getByText("使った SQL").click();
  await expect(sql).toBeVisible();
  await expectNoViolations(page, "調べた答え");

  // 過去の会話として開いても、同じ答えが出る。調べ直さない
  let again = 0;
  page.on("request", (request) => (again += request.url().endsWith("/api/chat/explore") ? 1 : 0));
  await page.reload();
  await pastConversation(page, EXPLORABLE).click();
  await expect(answer(page)).toHaveText(EXPLORED);
  await expect(exchange(page).getByRole("table")).toBeVisible();
  expect(again).toBe(0);
});

test("T-579: 調べられなかったときは、断りのままで、エラーは出ない。過去の会話の断りを開いても、調べ直さない", async ({ page }) => {
  await login(page);
  const failed = page.waitForResponse("**/api/chat/explore");
  await ask(page, UNEXPLORABLE);
  expect((await failed).status()).toBe(502);
  await expect(answer(page)).toHaveText(REFUSAL);
  await expect(exchange(page).getByRole("alert")).toHaveCount(0);
  await expect(exchange(page).getByRole("table")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "もう一度送る" })).toHaveCount(0);
  // 続けて質問できる
  await expect(page.getByLabel("質問を入力")).toBeFocused();

  let again = 0;
  page.on("request", (request) => (again += request.url().endsWith("/api/chat/explore") ? 1 : 0));
  await page.reload();
  await pastConversation(page, UNEXPLORABLE).click();
  await expect(answer(page)).toHaveText(REFUSAL);
  expect(again).toBe(0);
});

test("T-580: 調べた答えには、CSV の保存と A3 のレポートのボタンが出ない。値の種類と行の上限が、表に出る", async ({ page }) => {
  await login(page);
  const reply: Omit<ChatResponse, "conversation_id"> = {
    outcome: "answered",
    message: EXPLORED,
    answer_id: 1,
    result: {
      kind: "exploration",
      period: { from: "2025-01-01", to: "2026-11-30" },
      columns: [
        { name: "年", type: "number" },
        { name: "特売", type: "boolean" },
        { name: "売上", type: "number" },
        { name: "備考", type: "text" },
      ],
      rows: [
        ["2025", "true", "1342789715", "1,000 円引き"],
        ["2026", "false", "0.126", ""],
      ],
      truncated: true,
      sql: "SELECT 1",
    },
  };
  await page.route("**/api/chat/explore", (route) =>
    route.fulfill({ json: { conversation_id: (route.request().postDataJSON() as { conversation_id: string }).conversation_id, ...reply } }),
  );
  await ask(page, EXPLORABLE);
  const rows = exchange(page).locator("tbody tr");
  await expect(rows.nth(0).getByRole("cell")).toHaveText(["2025", "はい", "1,342,789,715", "1,000 円引き"]);
  await expect(rows.nth(1).getByRole("cell")).toHaveText(["2026", "いいえ", "0.13", "—"]);
  await expect(exchange(page)).toContainText("初めの 200 行だけを出しています。");
  await expect(exchange(page).getByRole("button", { name: "CSV で保存" })).toHaveCount(0);
  await expect(exchange(page).getByRole("button", { name: "A3 レポートにする" })).toHaveCount(0);
});
