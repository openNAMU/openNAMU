package tool

import (
	"net/url"
	"regexp"
	"strings"
)

var youtube_video_id_pattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

var youtube_video_hosts = map[string]bool{
	"youtube.com":              true,
	"www.youtube.com":          true,
	"m.youtube.com":            true,
	"music.youtube.com":        true,
	"youtube-nocookie.com":     true,
	"www.youtube-nocookie.com": true,
	"youtu.be":                 true,
	"www.youtu.be":             true,
}

// Youtube_video_id extracts the 11-character video ID from a YouTube URL or a
// bare video ID. It accepts watch, youtu.be, shorts, live, embed and v URLs.
func Youtube_video_id(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if youtube_video_id_pattern.MatchString(raw) {
		return raw, true
	}

	candidate := raw
	if !strings.Contains(candidate, "://") {
		candidate = "https://" + candidate
	}
	parsed, err := url.Parse(candidate)
	if err != nil {
		return "", false
	}

	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if !youtube_video_hosts[host] {
		return "", false
	}

	if host == "youtu.be" || host == "www.youtu.be" {
		id := strings.Trim(strings.TrimSuffix(parsed.Path, "/"), "/")
		if youtube_video_id_pattern.MatchString(id) {
			return id, true
		}
		return "", false
	}

	if id := parsed.Query().Get("v"); youtube_video_id_pattern.MatchString(id) {
		return id, true
	}

	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) >= 2 {
		switch parts[0] {
		case "embed", "shorts", "live", "v":
			if youtube_video_id_pattern.MatchString(parts[1]) {
				return parts[1], true
			}
		}
	}

	return "", false
}

// Youtube_video_url returns the canonical watch URL for a video ID.
func Youtube_video_url(video_id string) string {
	return "https://www.youtube.com/watch?v=" + video_id
}
