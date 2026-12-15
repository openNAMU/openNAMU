package test

import (
	"testing"

	"opennamu/route/tool"
)

// Test_update_version_source_supported locks the upgrade path between
// releases: the DB version written by every earlier release must stay
// supported, otherwise existing installations cannot start the new binary.
func Test_update_version_source_supported(t *testing.T) {
	// v4.7.0 ~ v4.18.1.0 이 기록한 DB 버전. v4.19.0.0이 이 값을 거부해
	// 기존 설치가 시작하지 못한 회귀가 있었다.
	for _, version := range []string{
		"20250527",
		"20250529",
		"20251201",
		"20260824",
		"20260901",
		"20260902",
		"20260903",
		// v4.19.0.1 ~ v4.20.0.0이 기록한 버전. 목록에 없으면 다음 릴리스로
		// 업그레이드할 때 기존 설치가 시작하지 못한다.
		"20261208",
		// v4.22.0.3이 기록한 버전. 다음 릴리스로 업그레이드하려면 반드시 포함해야 한다.
		"20261212",
		"20261214",
	} {
		if !tool.Update_version_source_supported(version) {
			t.Fatalf("released DB version %q is not supported", version)
		}
	}

	for _, version := range []string{"", "20200101", "99999999"} {
		if tool.Update_version_source_supported(version) {
			t.Fatalf("unknown DB version %q is supported", version)
		}
	}
}
