package shared

import (
	"strconv"
	"strings"
	"time"
)

// Date helpers used by the age/dday/dmonth/dyear macros.

func Namumark_date_now() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), time.UTC)
}

func Namumark_parse_date(data string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", strings.TrimSpace(data), time.UTC)
}

func Namumark_date_days(now time.Time, parsed time.Time) int {
	duration := now.Sub(parsed)
	days := int(duration / (24 * time.Hour))
	if duration < 0 && duration%(24*time.Hour) != 0 {
		days--
	}
	return days
}

func Namumark_date_component(days int, month bool) int {
	sign := 1
	if days <= 0 {
		sign = -1
		days = -days
	}
	date_value := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
	if month {
		return sign * ((date_value.Year()-1)*12 + int(date_value.Month()) - 1)
	}
	return sign * (date_value.Year() - 1)
}

func Namumark_macro_date(data string, macro_name string) string {
	parsed, err := Namumark_parse_date(data)
	if err != nil {
		return "invalid date"
	}
	now := Namumark_date_now()
	days := Namumark_date_days(now, parsed)
	switch macro_name {
	case "age":
		if parsed.After(now) {
			return "invalid date"
		}
		return strconv.Itoa(days / 365)
	case "dday":
		date_value := days
		if date_value > 0 {
			return "+" + strconv.Itoa(date_value)
		}
		if date_value == 0 {
			return "-0"
		}
		return strconv.Itoa(date_value)
	case "dmonth":
		date_value := Namumark_date_component(days, true)
		if date_value > 0 {
			return "+" + strconv.Itoa(date_value)
		}
		if date_value == 0 {
			return "-0"
		}
		return strconv.Itoa(date_value)
	case "dyear":
		date_value := Namumark_date_component(days, false)
		if date_value > 0 {
			return "+" + strconv.Itoa(date_value)
		}
		if date_value == 0 {
			return "-0"
		}
		return strconv.Itoa(date_value)
	}
	return "invalid date"
}

// Render_namumark_backlink persists NamuMark backlinks through the
// generic backlink path. Collection rules live in the backlink package so the
// renderer and the collector stay independent.
