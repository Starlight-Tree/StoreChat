"use client";

import type { MonthlyReport } from "@/lib/api";
import { SalesPanel } from "./report-sales";
import { ProductsPanel } from "./report-products";
import { StockPanel } from "./report-stock";
import { MembersPanel } from "./report-members";

/** 集計の 4 つのページ。左の欄の「レポート」の区画で切り替える */
export const VIEWS = [
  { id: "sales", name: "売上" },
  { id: "products", name: "商品" },
  { id: "stock", name: "在庫" },
  { id: "members", name: "会員の来店" },
] as const;

export type ViewId = (typeof VIEWS)[number]["id"];

/** 選んでいるページの中身。数は、API が割り算まで済ませたものを、そのまま出す */
export function ReportPanel({ view, tab, report }: { view: ViewId; tab?: string; report: MonthlyReport }) {
  return (
    <div className="mt-[1.1rem]">
      {view === "sales" && <SalesPanel report={report} />}
      {view === "products" && <ProductsPanel report={report} />}
      {view === "stock" && <StockPanel report={report} tab={tab} />}
      {view === "members" && <MembersPanel report={report} />}
    </div>
  );
}
