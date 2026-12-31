"use client";

import type { ReactNode } from "react";
import type { StockReorderResult } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import { SHOP } from "@/lib/shop";
import { asOfDay, type HomeData, metricsOf, type Tracked } from "./home-data";
import { BAR, HOME_PILL } from "./page-bar";
import { Growth } from "./report-parts";
import { isStale } from "./stale-stock";
import { Button } from "./ui/button";

/** 題の時点（売上の最後の日）と在庫の日が違うときに添える、いつの在庫か（docs/adr/0089-forecast-after-batch.md） */
const stockDay = (reorder: StockReorderResult) => (isStale(reorder) ? `（${dayLabel(reorder.as_of)} の在庫から）` : "");

/**
 * 会話のページの上の帯（docs/adr/0086-conversation-page.md）。最初の画面へ戻るボタンと、何のお店の・いつの時点のデータかと、追っている指標の数。
 * children は、右の端に置くボタン（ガイドと「パネルに戻す」）。数は、最初の画面と同じ読み込みを使う。値まで出すのは、前年比のある最初の指標（最初の画面の大きい指標）だけで、ほかは前年比だけ
 */
export function HomeStrip({ data, tracked, disabled, onHome, children }: { data: HomeData; tracked: Tracked; disabled: boolean; onHome: () => void; children?: ReactNode }) {
  const { report, reorder } = data;
  const asOf = asOfDay(data);
  const metrics = report ? metricsOf(tracked ?? []) : [];
  const lead = metrics.find((metric) => metric.growth);
  return (
    <div className={`home-strip ${BAR} pr-4`}>
      <Button type="button" variant="ghost" size="none" className={HOME_PILL} disabled={disabled} onClick={onHome}>
        <span aria-hidden="true">←</span>
        ホーム
      </Button>
      {report && (
        <span className="text-[12px] text-muted-foreground">
          {SHOP.name} {report.scope?.store_name ?? "全店舗"}
          {asOf && `・${dayLabel(asOf)} 時点`}
        </span>
      )}
      <div className="ml-auto flex items-center gap-3">
        {report && metrics.length > 0 && (
          <ul aria-label="ホームの数字" className="flex flex-wrap gap-2 text-[12px]">
            {metrics.map((metric) => {
              const value = metric.id === "risk" ? reorder && `高 ${formatAmount(reorder.high_risk)}${stockDay(reorder)}` : metric.value?.(report);
              const ratio = metric.growth?.(report);
              // 前年比のある指標は、最初の 1 つだけ値も出す
              const shown = ratio === undefined || metric === lead ? value : undefined;
              if (shown === undefined && ratio === undefined) return null;
              return (
                <li key={metric.id} className="flex items-baseline gap-1.5 rounded-full bg-card px-3 py-1 whitespace-nowrap">
                  <span className="text-muted-foreground">{metric.label}</span>
                  {shown !== undefined && (
                    <strong className="font-semibold text-strong tabular-nums">
                      {shown}
                      {metric.unit && ` ${metric.unit}`}
                    </strong>
                  )}
                  {ratio !== undefined && <Growth ratio={ratio} />}
                </li>
              );
            })}
          </ul>
        )}
        {children}
      </div>
    </div>
  );
}
