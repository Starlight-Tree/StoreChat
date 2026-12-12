// プライバシーのレビューで直した所（6-4。#43）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, login } from "./helpers";

const NOTE = "データはすべて架空のサンプルです。アカウントは共用なので、入力した質問はほかの人にも見えます。";

test("T-157: 空の画面と、続けるときの入力欄の下に、アカウントは共用で、入力した質問がほかの人にも見えることが出る", async ({ page }) => {
  const note = page.locator(".dock .note");
  const belowInput = async () => {
    const input = await page.locator("form.composer").boundingBox();
    const text = await note.boundingBox();
    return input !== null && text !== null && text.y >= input.y + input.height;
  };

  await login(page);
  await expect(note).toHaveText(NOTE);
  expect(await belowInput()).toBe(true);

  await ask(page, "月別の店舗売上を見せて");
  await expect(page.locator(".exchange .answer")).toBeVisible();
  await expect(note).toHaveText(NOTE);
  expect(await belowInput()).toBe(true);
});
