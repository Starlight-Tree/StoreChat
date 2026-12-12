package main

import "testing"

// T-175: ガイドの回数の上限は、GUIDE_DAILY_ANSWERS で変えられる。省くと 100。
// 0 未満の値と整数でない値は、起動時に断る（docs/adr/0028-guide-daily-limit.md）
func TestReadGuideLimit(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		want    int
		wantErr bool
	}{
		{"省いたとき", "", 100, false},
		{"整数", "1000", 1000, false},
		{"0", "0", 0, false},
		{"負の数", "-1", 0, true},
		{"整数でない", "many", 0, true},
		{"小数", "1.5", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("GUIDE_DAILY_ANSWERS", c.value)
			got, err := readGuideLimit()
			if (err != nil) != c.wantErr || got != c.want {
				t.Errorf("got %d, err=%v。期待は %d、エラー=%v", got, err, c.want, c.wantErr)
			}
		})
	}
}
