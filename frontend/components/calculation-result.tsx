import { Fragment } from "react";
import type { CalculationResult } from "@/lib/api";

/** 直前の結果の計算方法。条件の名前と中身を並べる。 */
export function CalculationResultView({ result }: { result: CalculationResult }) {
  const items = [
    ...result.conditions,
    { label: "使ったデータの範囲", value: `${result.data_period.from} 〜 ${result.data_period.to}` },
    ...(result.updated_on ? [{ label: "データの更新日", value: result.updated_on }] : []),
  ];
  return (
    <div className="card">
      <dl className="calculation" aria-label="計算方法">
        {items.map((item) => (
          <Fragment key={item.label}>
            <dt>{item.label}</dt>
            <dd>{item.value}</dd>
          </Fragment>
        ))}
      </dl>
    </div>
  );
}
