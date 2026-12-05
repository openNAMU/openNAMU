package route

import (
	"database/sql"
	stdjson "encoding/json"
	"io"
	"net/http"
	"time"

	"opennamu/route/tool"
)

func Get_version_branch(db *sql.DB) string {
	branch := ""
	tool.QueryRow_DB(db, `select data from other where name = "update"`, []any{&branch})
	if branch != "stable" && branch != "beta" {
		branch = "stable"
	}
	return branch
}

func Get_remote_version(branch string) string {
	if branch != "stable" && branch != "beta" {
		return ""
	}

	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("https://raw.githubusercontent.com/openNAMU/openNAMU/refs/heads/" + branch + "/version.json")
	if err != nil {
		return ""
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ""
	}

	version_data := struct {
		R_ver string `json:"r_ver"`
		Beta  struct {
			R_ver string `json:"r_ver"`
		} `json:"beta"`
	}{}
	decoder := stdjson.NewDecoder(io.LimitReader(response.Body, 1<<20))
	if err := decoder.Decode(&version_data); err != nil {
		return ""
	}
	if branch == "beta" && version_data.Beta.R_ver != "" {
		return version_data.Beta.R_ver
	}

	return version_data.R_ver
}

// Api_version_result는 버전 정보 응답이다.
type Api_version_result struct {
	Version      string `json:"version"`
	Db_version   string `json:"db_version"`
	Skin_version string `json:"skin_version"`
	Build        string `json:"build"`
}

func Api_version(config tool.Config) Api_version_result {
	db := tool.DB_connect()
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
