package test

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opennamu/route"
	"opennamu/route/tool"
)

type server_update_round_trip_func func(*http.Request) (*http.Response, error)

func (f server_update_round_trip_func) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func Server_update_test_response(request *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func Server_update_test_mock(responses map[string]func(*http.Request) (*http.Response, error)) func() {
	original := http.DefaultTransport
	http.DefaultTransport = server_update_round_trip_func(func(request *http.Request) (*http.Response, error) {
		key := request.URL.String()
		if handler, ok := responses[key]; ok {
			return handler(request)
		}
		if handler, ok := responses[request.URL.Host+request.URL.Path]; ok {
			return handler(request)
		}
		return Server_update_test_response(request, http.StatusNotFound, "not found"), nil
	})
	return func() {
		http.DefaultTransport = original
	}
}

func Test_server_update_branch_resolution(t *testing.T) {
	binary_name, err := route.Get_server_update_binary_name()
	if err != nil {
		t.Fatalf("binary name: %v", err)
	}

	const raw_prefix = "https://raw.githubusercontent.com/openNAMU/openNAMU/refs/heads/"
	const download_prefix = "https://github.com/openNAMU/openNAMU/releases/download/"

	stable_requested := false
	restore := Server_update_test_mock(map[string]func(*http.Request) (*http.Response, error){
		raw_prefix + "stable/version.json": func(request *http.Request) (*http.Response, error) {
			stable_requested = true
			return Server_update_test_response(request, http.StatusOK, `{"r_ver":"v3.6.0-v20","bin_link":"https://legacy.invalid/"}`), nil
		},
		raw_prefix + "beta/version.json": func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, `{"r_ver":"v4.25.0.0","c_ver":"20261221","bin_link":"https://legacy.invalid/","beta":{"r_ver":"v4.27.0.0"}}`), nil
		},
	})
	defer restore()

	for _, branch := range []string{"beta", "stable"} {
		if got := route.Get_remote_version(branch); got != "v4.25.0.0" {
			t.Fatalf("%s remote version = %q, want v4.25.0.0", branch, got)
		}
		update_url, err := route.Get_server_update_url(branch)
		if err != nil {
			t.Fatalf("%s update url: %v", branch, err)
		}
		want_url := download_prefix + "v4.25.0.0/" + binary_name
		if update_url != want_url {
			t.Fatalf("%s update url = %q, want %q", branch, update_url, want_url)
		}
	}
	if stable_requested {
		t.Fatal("stable branch version.json must not be requested")
	}
	if got := route.Get_remote_version("dev"); got != "" {
		t.Fatalf("unsupported branch remote version = %q, want empty", got)
	}
	if _, err := route.Get_update_release_tag("dev"); err == nil {
		t.Fatal("unsupported branch must fail")
	}
}

func Test_server_update_version_branch_is_beta(t *testing.T) {
	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	for _, value := range []string{"", "stable", "beta", "unexpected"} {
		if _, err := db.Exec("delete from other where name = 'update'"); err != nil {
			t.Fatalf("clear update setting: %v", err)
		}
		if value != "" {
			if _, err := db.Exec("insert into other (name, data, coverage) values ('update', ?, '')", value); err != nil {
				t.Fatalf("seed update setting %q: %v", value, err)
			}
		}
		if got := route.Get_version_branch(db); got != "beta" {
			t.Fatalf("update setting %q resolved branch = %q, want beta", value, got)
		}
	}

	if _, err := db.Exec("delete from other where name = 'update'"); err != nil {
		t.Fatalf("clear update setting before migration: %v", err)
	}
	tool.Init_update_branch(db)
	migrated := ""
	if err := db.QueryRow("select data from other where name = 'update'").Scan(&migrated); err != nil || migrated != "beta" {
		t.Fatalf("inserted update branch = %q err %v, want beta", migrated, err)
	}
}

func Test_server_update_checksum_download(t *testing.T) {
	content := []byte("binary-content")
	checksum := fmt.Sprintf("%x", sha256.Sum256(content))
	binary_url := "https://release.test/openNAMU/openNAMU/releases/download/v4.24.1.0/main.amd64.bin"
	checksum_url := "https://release.test/openNAMU/openNAMU/releases/download/v4.24.1.0/SHA256SUMS"

	restore := Server_update_test_mock(map[string]func(*http.Request) (*http.Response, error){
		checksum_url: func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, checksum+"  main.amd64.bin\n"), nil
		},
		binary_url: func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, string(content)), nil
		},
	})
	defer restore()

	temporary_path := filepath.Join(t.TempDir(), "main.amd64.bin")
	if err := route.Download_server_update(binary_url, temporary_path); err != nil {
		t.Fatalf("checksummed download: %v", err)
	}
	downloaded, err := os.ReadFile(temporary_path)
	if err != nil {
		t.Fatalf("read download: %v", err)
	}
	if string(downloaded) != string(content) {
		t.Fatalf("downloaded content = %q", downloaded)
	}

	restore_mismatch := Server_update_test_mock(map[string]func(*http.Request) (*http.Response, error){
		checksum_url: func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, strings.Repeat("0", 64)+"  main.amd64.bin\n"), nil
		},
		binary_url: func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, string(content)), nil
		},
	})
	temporary_path = filepath.Join(t.TempDir(), "mismatch.bin")
	if err := route.Download_server_update(binary_url, temporary_path); err == nil {
		t.Fatalf("checksum mismatch must fail")
	}
	restore_mismatch()

	restore_missing := Server_update_test_mock(map[string]func(*http.Request) (*http.Response, error){
		checksum_url: func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, checksum+"  main.arm64.bin\n"), nil
		},
		binary_url: func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, string(content)), nil
		},
	})
	defer restore_missing()
	temporary_path = filepath.Join(t.TempDir(), "missing.bin")
	if err := route.Download_server_update(binary_url, temporary_path); err == nil {
		t.Fatalf("missing checksum entry must fail")
	}
}

func Test_server_update_auto_retry(t *testing.T) {
	tool.Set_builtin_version_data([]byte(`{"r_ver":"v4.24.1.0","c_ver":"20261221","s_ver":"20251201"}`))

	db := Setup_raw_test_db(t)
	defer tool.DB_close(db)

	if retry := route.Check_auto_server_update_with_retry(); retry {
		t.Fatalf("auto_update disabled must not request retry")
	}

	if _, err := db.Exec("insert into other (name, data, coverage) values ('auto_update', 'on', '')"); err != nil {
		t.Fatalf("seed auto_update: %v", err)
	}

	original := http.DefaultTransport
	http.DefaultTransport = server_update_round_trip_func(func(request *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("network unavailable")
	})
	defer func() {
		http.DefaultTransport = original
	}()

	if retry := route.Check_auto_server_update_with_retry(); !retry {
		t.Fatalf("failed update check must request retry")
	}
}
