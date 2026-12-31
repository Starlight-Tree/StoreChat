import type { StockReorderRow } from "@/lib/api";
import { dayLabel } from "@/lib/format";

/**
 * 行の状態（docs/adr/0069-stockout-terms.md）。欠品中（現在庫が 0。事実なので確率は付けない）か、在庫が 1 以上の組の欠品リスクの段階。
 * 分け方は API の件数（out_of_stock・high_risk・medium_risk・low_risk）と同じで、重ならない
 */
export type StockState = {
  /** 表の「状態」の列の 1 段目（「欠品中」「高 62%」） */
  label: string;
  /** 列の名前が無い場所の言葉（「欠品中」「欠品リスク 高 62%」） */
  long: string;
  /** 2 段目（「12/3 の入荷まで」「12/2 から」） */
  detail?: string;
  color: string;
  /** 欠品中か（赤の文字にする） */
  out: boolean;
};

/** 列の名前が無い場所で、段階が無い（5% 未満の）組の言葉 */
export const NO_RISK = "欠品リスク 5% 未満";

/** 表とグラフの下に書く、欠品の言葉の説明。文の終わりは、使う側が続ける */
export const STOCKOUT_TERMS = "切れる日 = 届く日に発注済みを足しながら、現在庫から予測を 1 日ずつ引いて、足りなくなる日。欠品中 = 現在庫が 0。欠品リスク = 在庫が 1 以上の組で、次回発注の入荷の前の日までに、在庫が 0 になる確率（予測と、多めに売れたときの数から）。高は 50% 以上、中は 20% 以上、低は 5% 以上";

const TIER = {
  high: { label: "高", color: "var(--destructive)" },
  medium: { label: "中", color: "var(--chart-2)" },
  low: { label: "低", color: "var(--muted-foreground)" },
} as const;

/**
 * 行の状態。欠品リスクは、段階と確率（切り捨ての %。段階の境と食い違わないように）と、おそれが出る日。
 * 5% 未満（段階なし）は undefined（表では「—」、列の名前が無い場所では NO_RISK）
 */
export function stateOf(
  row: Pick<StockReorderRow, "stock" | "stockout_risk" | "risk_tier" | "risk_from" | "next_orderable_delivery">,
): StockState | undefined {
  // 日付は、次回発注の入荷（発注点も欠品リスクも、その前の日まで見る。docs/adr/0066-order-lead-time.md）
  if (row.risk_tier === "out" || row.stock === 0) {
    return { label: "欠品中", long: "欠品中", detail: `${dayLabel(row.next_orderable_delivery)} の入荷まで`, color: "var(--destructive)", out: true };
  }
  // 段階が無い返事（配備の途中で API が古い版のときなど）でも、表を壊さずに「—」にする
  const tier = row.risk_tier === "none" ? undefined : TIER[row.risk_tier];
  if (!tier) return undefined;
  // 0.29 * 100 が 28.999… になるので、わずかに足してから切り捨てる
  const label = `${tier.label} ${Math.floor(row.stockout_risk * 100 + 1e-9)}%`;
  return { label, long: `欠品リスク ${label}`, detail: row.risk_from ? `${dayLabel(row.risk_from)} から` : undefined, color: tier.color, out: false };
}

/** 状態の印（丸と段階）。表の列の中で使う。2 段目（detail）は、使う側が出す */
export function StateMark({ status }: { status: StockState }) {
  return (
    <span className={`flex items-center gap-1.5 font-semibold ${status.out ? "text-destructive" : ""}`}>
      <span className="inline-block size-2 rounded-full" style={{ background: status.color }} />
      {status.label}
    </span>
  );
}
