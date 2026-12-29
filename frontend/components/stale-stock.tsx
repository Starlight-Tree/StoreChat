import { dayLabel } from "@/lib/format";

/** 在庫と予測を使う返事の、日の部分。stock_through は、前に保存した会話の答えには無い */
type Days = { as_of: string; stock_through?: string };

/** 在庫のデータが、予測を作った日より新しいか（夜のバッチは終わり、予測がまだできていない。docs/adr/0089-forecast-after-batch.md） */
export const isStale = ({ as_of, stock_through }: Days) => stock_through !== undefined && stock_through > as_of;

/** いつの時点の数かの知らせ。日がそろっていれば、出さない */
export function StaleStock({ days, className = "mb-2.5" }: { days: Days; className?: string }) {
  if (!isStale(days) || !days.stock_through) return null;
  return (
    <p className={`text-[12px] text-body ${className}`}>
      在庫のデータは {dayLabel(days.stock_through)} まであります。予測ができるまで、{dayLabel(days.as_of)} 時点で出しています。
    </p>
  );
}
