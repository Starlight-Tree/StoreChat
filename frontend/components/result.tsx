import { memo } from "react";
import type { ChatResponse } from "@/lib/api";
import { CalculationResultView } from "./calculation-result";
import { EventDeadlineResultView } from "./event-deadlines";
import { ExplorationResultView } from "./exploration-result";
import { ForecastResultView } from "./forecast-result";
import {
  AccuracyResultView,
  InventoryResultView,
  RankingResultView,
  RepeatResultView,
  SpendResultView,
  StockoutResultView,
} from "./report-results";
import { SalesChangeResultView } from "./sales-change";
import { SalesResultView } from "./sales-result";
import { StockoutRiskResultView } from "./stockout-risk";

/** 答えの中身を、種類に合う形で見せる。質問を 1 文字打つたびに親が描き直されるので、結果が同じ間は描き直さない（memo）。 */
export const Result = memo(function Result({ result }: { result: NonNullable<ChatResponse["result"]> }) {
  switch (result.kind) {
    case "sales":
      return <SalesResultView result={result} />;
    case "ranking":
      return <RankingResultView result={result} />;
    case "inventory":
      return <InventoryResultView result={result} />;
    case "stockouts":
      return <StockoutResultView result={result} />;
    case "spend":
      return <SpendResultView result={result} />;
    case "repeat":
      return <RepeatResultView result={result} />;
    case "event_deadlines":
      return <EventDeadlineResultView result={result} />;
    case "sales_change":
      return <SalesChangeResultView result={result} />;
    case "stockout_risk":
      return <StockoutRiskResultView result={result} />;
    case "forecast":
      return <ForecastResultView result={result} />;
    case "forecast_accuracy":
      return <AccuracyResultView result={result} />;
    case "calculation":
      return <CalculationResultView result={result} />;
    case "exploration":
      return <ExplorationResultView result={result} />;
  }
});
