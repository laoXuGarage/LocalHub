package approle

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.8.4", "v0.8.3", 1},
		{"0.8.3", "v0.8.3", 0},
		{"v0.9.0", "v0.8.4", 1},
		{"v0.8.10", "v0.8.9", 1},
		{"v1.0", "v0.9.9", 1},
		{"v0.8.3-beta", "v0.8.2", 1},
	}
	for _, tc := range cases {
		if got := compareVersions(tc.a, tc.b); got != tc.want {
			t.Fatalf("compareVersions(%q,%q)=%d want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestVersionPartsInvalid(t *testing.T) {
	if got := versionParts("abc"); got != [3]int{} {
		t.Fatalf("非法版本应解析为全 0，得到 %v", got)
	}
}
