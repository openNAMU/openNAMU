package test

import (
	"testing"

	"opennamu/route/tool"
)

func Test_update_version_source_supported(t *testing.T) {

	for _, version := range []string{
		"20250501",
		"20250527",
		"20250529",
		"20251201",
		"20260824",
		"20260901",
		"20260902",
		"20260903",

		"20261208",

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
