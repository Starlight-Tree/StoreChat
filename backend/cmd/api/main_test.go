package main

import (
	"context"
	"testing"
)

// T-170: 全体のログインの上限は、LOGIN_OVERALL_PER_MINUTE で替えられる。省くと 0（API は、既定の 60 を使う）。
// 1 未満の値と整数でない値は、起動時に断る（docs/adr/0025-login-global-limit.md）
func TestReadLoginOverallLimit(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		want    int
		wantErr bool
	}{
		{"省いたとき", "", 0, false},
		{"整数", "1000", 1000, false},
		{"1", "1", 1, false},
		{"0", "0", 0, true},
		{"負の数", "-5", 0, true},
		{"整数でない", "many", 0, true},
		{"小数", "1.5", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("LOGIN_OVERALL_PER_MINUTE", c.value)
			got, err := readLoginOverallLimit()
			if (err != nil) != c.wantErr || got != c.want {
				t.Errorf("got %d, err=%v。期待は %d、エラー=%v", got, err, c.want, c.wantErr)
			}
		})
	}
}

// T-186: Cloud Run で、Auth エミュレーターの設定（FIREBASE_AUTH_EMULATOR_HOST）があると、起動しない
func TestNewPlatformRefusesEmulatorOnCloudRun(t *testing.T) {
	t.Setenv("K_SERVICE", "storechat-api")
	t.Setenv("FIREBASE_AUTH_EMULATOR_HOST", "127.0.0.1:9099")
	t.Setenv("IDENTITY_PLATFORM_PROJECT_ID", "storechat-test")

	if _, err := newPlatform(context.Background()); err == nil {
		t.Fatal("断りませんでした")
	}
}

func TestNewPlatformRequiresProjectID(t *testing.T) {
	t.Setenv("K_SERVICE", "")
	t.Setenv("FIREBASE_AUTH_EMULATOR_HOST", "")
	t.Setenv("IDENTITY_PLATFORM_PROJECT_ID", "")

	if _, err := newPlatform(context.Background()); err == nil {
		t.Fatal("断りませんでした")
	}
}
