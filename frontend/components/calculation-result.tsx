import { Fragment } from "react";
import type { CalculationResult } from "@/lib/api";
import { CARD } from "./result-card";

/** 直前の結果の計算方法。条件の名前と中身を並べる。 */
export function CalculationResultView({ result }: { result: CalculationResult }) {
  const items = [
    ...result.conditions,
    { label: "データがある期間", value: `${result.data_period.from} 〜 ${result.data_period.to}` },
    ...(result.updated_on ? [{ label: "データの更新日", value: result.updated_on }] : []),
  ];
  return (
    <div className={CARD}>
      <dl className="grid grid-cols-[max-content_1fr] gap-x-5 gap-y-1.5 pt-4 text-[14px]" aria-label="計算方法">
        {items.map((item) => (
          <Fragment key={item.label}>
            <dt className="text-muted-foreground">{item.label}</dt>
            <dd>{item.value}</dd>
          </Fragment>
        ))}
      </dl>
    </div>
  );
}
