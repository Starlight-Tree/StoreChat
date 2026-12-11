// 表の並べ替えと CSV 保存（C-11）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { readFile } from "node:fs/promises";
import { expect, test } from "@playwright/test";
import { ask, login } from "./helpers";

test("T-88: 結果の表を並べ替えられ、CSV で保存できる", async ({ page }) => {
  await login(page);
  await ask(page, "月別の店舗売上を見せて");
  await page.getByRole("button", { name: "表", exact: true }).click();

  const table = page.getByRole("table");
  const months = table.locator("tbody tr td:first-child");
  const amounts = table.locator("tbody tr td:last-child");
  const month = table.getByRole("columnheader", { name: "月", exact: true });
  const amount = table.getByRole("columnheader", { name: "売上（円）" });

  // 月は、文字の順ではなく、数の順に並ぶ（9 月は 10 月より前）
  await month.getByRole("button").click();
  await month.getByRole("button").click();
  await expect(months).toHaveText(["2026年11月", "2026年11月", "2026年10月", "2026年10月", "2026年9月", "2026年9月"]);
  await expect(month).toHaveAttribute("aria-sort", "descending");

  await amount.getByRole("button").click();
  await expect(amounts).toHaveText(["900", "1,000", "1,200", "1,400", "1,800", "2,600"]);
  await expect(amount).toHaveAttribute("aria-sort", "ascending");
  await expect(month).not.toHaveAttribute("aria-sort");

  await amount.getByRole("button").click();
  await expect(amounts).toHaveText(["2,600", "1,800", "1,400", "1,200", "1,000", "900"]);

  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "CSV で保存" }).click();
  const download = await downloading;
  expect(download.suggestedFilename()).toBe("storechat.csv");

  // 並びは画面と同じ。数は桁区切りなし。先頭の BOM は、Excel で日本語が化けないように付ける
  const lines = [
    "月,店舗,売上（円）",
    "2026年9月,新宿店,2600",
    "2026年11月,渋谷店,1800",
    "2026年10月,新宿店,1400",
    "2026年10月,渋谷店,1200",
    "2026年9月,渋谷店,1000",
    "2026年11月,新宿店,900",
  ];
  expect(await readFile(await download.path(), "utf8")).toBe(`﻿${lines.join("\r\n")}\r\n`);
});

test("T-109: 質問に「表にして」とあれば最初から表が出て、なければグラフが出る", async ({ page }) => {
  await login(page);
  const answer = (index: number) => page.locator(".exchange").nth(index);

  await ask(page, "毎月の、店ごとの売上を表にして");
  await expect(answer(0).getByRole("button", { name: "表", exact: true })).toHaveAttribute("aria-pressed", "true");
  await expect(answer(0).getByRole("table")).toBeVisible();

  // 「表示して」は、表の指定ではない
  await ask(page, "月別の店舗売上を表示して");
  await expect(answer(1).getByRole("button", { name: "グラフ", exact: true })).toHaveAttribute("aria-pressed", "true");
});
