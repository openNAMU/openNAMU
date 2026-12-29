package route

import (
	"database/sql"
	stdjson "encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"opennamu/route/tool"
)

const server_update_branch = "beta"

func Server_update_branch_normalize(branch string) (string, bool) {
	branch = strings.TrimSpace(branch)
	if branch == server_update_branch || branch == "stable" {
		return server_update_branch, true
	}
	return "", false
}

func Get_version_branch(db *sql.DB) string {
	branch := ""
	tool.Query_row_DB(db, `select data from other where name = "update"`, []any{&branch})
	normalized_branch, ok := Server_update_branch_normalize(branch)
	if !ok {
		return server_update_branch
	}
	return normalized_branch
}

type server_update_version_data struct {
	R_ver string `json:"r_ver"`
}

func Server_update_version_fetch(branch string) (server_update_version_data, error) {
	normalized_branch, ok := Server_update_branch_normalize(branch)
	if !ok {
		return server_update_version_data{}, fmt.Errorf("unsupported update branch: %s", branch)
	}
	version_url := "https://raw.githubusercontent.com/openNAMU/openNAMU/refs/heads/" + normalized_branch + "/version.json"
	request, err := http.NewRequest(http.MethodGet, version_url, nil)
	if err != nil {
		return server_update_version_data{}, err
	}
	request.Header.Set("User-Agent", "openNAMU")

	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return server_update_version_data{}, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return server_update_version_data{}, fmt.Errorf("version.json request failed: %s", response.Status)
	}

	version_data := server_update_version_data{}
	decoder := stdjson.NewDecoder(io.LimitReader(response.Body, 1<<20))
	if err := decoder.Decode(&version_data); err != nil {
		return server_update_version_data{}, err
	}
	return version_data, nil
}

func Get_update_release_tag(branch string) (string, error) {
	normalized_branch, ok := Server_update_branch_normalize(branch)
	if !ok {
		return "", fmt.Errorf("unsupported update branch: %s", branch)
	}

	version_data, err := Server_update_version_fetch(normalized_branch)
	if err != nil {
		return "", err
	}

	release_tag := strings.TrimSpace(version_data.R_ver)
	if release_tag == "" {
		return "", fmt.Errorf("r_ver is missing")
	}
	return release_tag, nil
}

func Get_remote_version(branch string) string {
	release_tag, err := Get_update_release_tag(branch)
	if err != nil {
		return ""
	}
	return release_tag
}

type Api_version_result struct {
	Version      string `json:"version"`
	Db_version   string `json:"db_version"`
	Skin_version string `json:"skin_version"`
	Build        string `json:"build"`
}

func Api_version(config tool.Config) Api_version_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	version_list := tool.Get_last_version()
	up_data := Get_version_branch(db)

	return Api_version_result{
		Version:      version_list["r_ver"],
		Db_version:   version_list["c_ver"],
		Skin_version: version_list["s_ver"],
		Build:        up_data,
	}
}
