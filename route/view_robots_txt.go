package route

import (
	"opennamu/route/tool"
	"os"
	"strings"
)

func View_robots_txt(config tool.Config, request_host string) string {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	robot_default := Setting_value(db, "robot_default", "", "")
	robot := Setting_value(db, "robot", "", "")
	if robot_default == "" && robot != "" {
		return robot
	}

	domain := tool.Get_domain(db, true)
	if tool.Domain_setting_is_empty(domain) {
		domain = "http://" + request_host
	}

	base_path := tool.Get_base_path()
	rule_prefix := base_path + "/"
	disallow_path := "/"
	if base_path != "" {
		disallow_path = base_path + "/"
	}

	data := strings.Builder{}
	data.WriteString("User-agent: *\n")
	data.WriteString("Disallow: " + disallow_path + "\n")
	data.WriteString("Allow: " + rule_prefix + "$\n")
	data.WriteString("Allow: " + rule_prefix + "w/\n")
	data.WriteString("Allow: " + rule_prefix + "bbs/w/\n")
	data.WriteString("Allow: " + rule_prefix + "sitemap.xml$\n")
	data.WriteString("Allow: " + rule_prefix + "sitemap_*.xml$")
	if _, err := os.Stat("sitemap.xml"); err == nil {
		data.WriteString("\nSitemap: " + domain + tool.Url_with_base_path("/sitemap.xml"))
	}

	return data.String()
}
