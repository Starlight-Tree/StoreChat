package warehouse

// System は、データの出どころのシステム（docs/adr/0046-source-systems.md）。置き場のフォルダの名前になる。
type System string

const (
	SystemPOS       System = "pos"       // レジ
	SystemInventory System = "inventory" // 在庫
	SystemMembers   System = "members"   // 会員
)

// Systems は、全部のシステム。
var Systems = []System{SystemPOS, SystemInventory, SystemMembers}

// FileName は、置き場のデータのファイルの名前。月ごとの表は「システム/表/2026-09.csv」、
// 一覧の表（month がゼロ値）は「システム/表/all.csv」。
func FileName(system System, table string, month Month) string {
	base := "all"
	if month != (Month{}) {
		base = month.String()
	}
	return string(system) + "/" + table + "/" + base + ".csv"
}
