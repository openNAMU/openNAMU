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

	restore := Server_update_test_mock(map[string]func(*http.Request) (*http.Response, error){
		raw_prefix + "stable/version.json": func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, `{"r_ver":"v3.6.0-v20","c_ver":"20250501","bin_link":"https://github.com/openNAMU/GopenNAMU/releases/download/v2025-04-28-v1/"}`), nil
		},
		raw_prefix + "beta/version.json": func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, `{"r_ver":"v4.24.1.0","c_ver":"20261221"}`), nil
		},
	})
	defer restore()

	if got := route.Get_remote_version("stable"); got != "v4.24.1.0" {
		t.Fatalf("legacy stable fallback version = %q, want beta version", got)
	}
	stable_url, err := route.Get_server_update_url("stable")
	if err != nil {
		t.Fatalf("legacy stable fallback url: %v", err)
	}
	want_url := download_prefix + "v4.24.1.0/" + binary_name
	if stable_url != want_url {
		t.Fatalf("legacy stable fallback url = %q, want %q", stable_url, want_url)
	}

	restore_modern := Server_update_test_mock(map[string]func(*http.Request) (*http.Response, error){
		raw_prefix + "stable/version.json": func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, `{"r_ver":"v4.25.0.0","c_ver":"20261221"}`), nil
		},
		raw_prefix + "beta/version.json": func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, `{"r_ver":"v4.24.1.0","c_ver":"20261221"}`), nil
		},
	})
	if got := route.Get_remote_version("stable"); got != "v4.25.0.0" {
		t.Fatalf("modern stable version = %q, want stable version", got)
	}
	stable_url, err = route.Get_server_update_url("stable")
	if err != nil {
		t.Fatalf("modern stable url: %v", err)
	}
	if stable_url != download_prefix+"v4.25.0.0/"+binary_name {
		t.Fatalf("modern stable url = %q", stable_url)
	}
	restore_modern()

	restore_beta := Server_update_test_mock(map[string]func(*http.Request) (*http.Response, error){
		raw_prefix + "beta/version.json": func(request *http.Request) (*http.Response, error) {
			return Server_update_test_response(request, http.StatusOK, `{"r_ver":"v4.26.0.0","beta":{"r_ver":"v4.27.0.0"}}`), nil
		},
	})
	defer restore_beta()
	if got := route.Get_remote_version("beta"); got != "v4.27.0.0" {
		t.Fatalf("beta nested version = %q, want nested beta version", got)
	}
	beta_url, err := route.Get_server_update_url("beta")
	if err != nil {
		t.Fatalf("beta url: %v", err)
	}
	if beta_url != download_prefix+"v4.27.0.0/"+binary_name {
		t.Fatalf("beta url = %q, want nested beta release URL", beta_url)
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
