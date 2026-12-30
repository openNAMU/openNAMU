package tool

import "strings"

var view_not_exist_suspicious_patterns = []string{
	"../",
	"..\\",
	"%2e%2e",
	"%2f..",
	"..%2f",
	"..%5c",
	"%5c..",
	"%00",
	"%0a",
	"%0d",
	"/etc/passwd",
	"etc/passwd",
	"proc/self",
	"win.ini",
	"boot.ini",
	".htaccess",
	".env",
	".git",
	".svn",
	".hg",
	".aws",
	".ssh",
	"wp-admin",
	"wp-login",
	"wp-content",
	"wp-config",
	"xmlrpc.php",
	"phpmyadmin",
	"pma/",
	"adminer",
	"cgi-bin",
	"actuator",
	"server-status",
	"hnap1",
	"setup.cgi",
	"boaform",
	"vendor/phpunit",
	"eval-stdin.php",
	"phpinfo",
	"config.php",
	"configuration.php",
	"union select",
	"union/**/select",
	"information_schema",
	"sleep(",
	"benchmark(",
	"load_file(",
	"into outfile",
	"or 1=1",
	"or '1'='1",
	"or \"1\"=\"1\"",
	"<script",
	"javascript:",
	"onerror=",
	"onload=",
	"${jndi:",
}

func Document_view_name_suspicious(doc_name string) bool {
	lower_name := strings.ToLower(doc_name)
	for _, pattern := range view_not_exist_suspicious_patterns {
		if strings.Contains(lower_name, pattern) {
			return true
		}
	}
	return false
}

func Get_view_not_exist_suspicious_condition(column string) (string, []any) {
	clauses := make([]string, 0, len(view_not_exist_suspicious_patterns))
	values := make([]any, 0, len(view_not_exist_suspicious_patterns))
	escaper := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	for _, pattern := range view_not_exist_suspicious_patterns {
		clauses = append(clauses, "lower("+column+") like ? escape '!'")
		values = append(values, "%"+escaper.Replace(pattern)+"%")
	}
	return "(" + strings.Join(clauses, " or ") + ")", values
}
