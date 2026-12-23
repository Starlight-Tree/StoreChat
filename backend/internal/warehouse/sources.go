package warehouse

import "strings"

// System は、データの出どころのシステム（docs/adr/0046-source-systems.md）。置き場のフォルダの名前になる。
type System string

const (
	SystemPOS       System = "pos"       // レジ
	SystemInventory System = "inventory" // 在庫
	SystemMembers   System = "members"   // 会員
	SystemWeather   System = "weather"   // 気象（気象データの配信元の代わり。docs/adr/0062-weather.md）
)

// Systems は、全部のシステム。
var Systems = []System{SystemPOS, SystemInventory, SystemMembers, SystemWeather}

// FileName は、置き場のデータのファイルの名前。月ごとの表は「システム/表/2026-09.csv」、
// 一覧の表（month がゼロ値）は「システム/表/all.csv」。
func FileName(system System, table string, month Month) string {
	base := "all"
	if month != (Month{}) {
		base = month.String()
	}
	return string(system) + "/" + table + "/" + base + ".csv"
}

// ManifestName は、データのファイルの送り状の名前（同じ名前で、末尾が .manifest.json）。
func ManifestName(file string) string {
	return strings.TrimSuffix(file, ".csv") + ".manifest.json"
}

// Manifest は、送り状。データのファイルの件数と、表ごとに決めた列の合計。一覧の表は、件数だけ。
type Manifest struct {
	Rows int64            `json:"rows"`
	Sums map[string]int64 `json:"sums,omitempty"`
}
