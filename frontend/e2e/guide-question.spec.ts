// ガイドの質問の文が、API と同じになるか（#64）。表は backend/internal/chat/testdata/guide-questions.json で、API のテスト（T-150）と同じ。画面は開かない。
import { readFileSync } from "node:fs";
import { expect, test } from "@playwright/test";
import type { Catalog, GuideRequest } from "../lib/api";
import { guideQuestion, type Answers } from "../lib/guide";

// product は、予測する商品か、売上を絞った商品の呼び名。store は、予測の題に出る店舗。manager は、店長が店舗を選ばずに見る形（店舗の選択肢が 1 つ）
type Case = { request: GuideRequest; product?: string; store?: string; manager?: boolean; question: string };

const table = new URL("../../backend/internal/chat/testdata/guide-questions.json", import.meta.url);
const cases: Case[] = JSON.parse(readFileSync(table, "utf8"));

/** 送った条件を、画面の選んだ内容に戻す（toRequest の逆）。 */
function answersOf({ request: r, product }: Case): Answers {
  return {
    topic: r.topic,
    first: r.group_by?.[0],
    groupBy: r.group_by,
    period: r.period,
    compare: r.compare ?? "",
    // 売上を絞った商品。題に出るのは、呼び名と商品の数だけ
    filter: r.product_ids && { label: product ?? "", word: r.product_word, products: r.product_ids.map((id) => ({ product_id: id, product_name: "" })) },
    n: r.n as Answers["n"],
    month: r.month,
    product: r.product_id,
    store: r.store_id ?? "",
    days: r.days as Answers["days"],
  };
}

/** 題に要る名前だけの選択肢。店長は、担当の店舗 1 つと、その番号。本部は、店舗が 2 つ以上。 */
function catalogOf(c: Case): Catalog {
  const stores = c.manager
    ? [{ store_id: 1, store_name: c.store ?? "" }]
    : [{ store_id: c.request.store_id ?? 1, store_name: c.store ?? "新宿店" }, { store_id: 99, store_name: "ほかの店" }];
  const products = c.product ? [{ product_id: c.request.product_id ?? 0, product_name: c.product, category_id: 1 }] : [];
  return { stores, products, ...(c.manager ? { assigned_store_id: 1 } : {}) } as unknown as Catalog;
}

test("T-151: 画面が作るガイドの質問の文が、8 種類すべてで、同じ表と同じになる", () => {
  for (const c of cases) {
    expect(guideQuestion(answersOf(c), catalogOf(c)), JSON.stringify(c.request)).toBe(c.question);
  }
  expect(new Set(cases.map((c) => c.request.topic)).size).toBe(8);
});
