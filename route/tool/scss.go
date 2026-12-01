package tool

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	scss "github.com/go-scss/scss"
)

const (
	scss_max_source_bytes = 2 << 20
	scss_max_import_bytes = 8 << 20
	scss_max_imports      = 200
	scss_error_retry      = 30 * time.Second
)

type scss_source_stamp struct {
	path  string
	mtime time.Time
	size  int64
}

type scss_cache_entry struct {
	source  string
	css     []byte
	stamps  []scss_source_stamp
	err     error
	checked time.Time
}

var (
	scss_cache_mu   sync.RWMutex
	scss_cache      = map[string]scss_cache_entry{}
	scss_compile_mu sync.Mutex
)

// Scss_compile_view compiles one external view stylesheet (SCSS or indented
// Sass) under views/ and returns the CSS. Imports are restricted to the skin
// directory that owns the stylesheet.
func Scss_compile_view(view_path string) ([]byte, error) {
	css, _, _, err := scss_compile_view(view_path)
	return css, err
}

// Scss_cached_css returns the compiled CSS for a view stylesheet, recompiling
// only when the source or one of its imports changed.
func Scss_cached_css(view_path string) ([]byte, bool) {
	css, ok, _ := scss_cached_css(view_path)
	return css, ok
}

// Scss_css_fallback maps a missing CSS view path to a sibling SCSS/Sass source.
// Existing .css files always win; this is only consulted when the CSS is absent.
func Scss_css_fallback(css_view_path string) (string, bool) {
	css_view_path = Clean_view_path(css_view_path)
	if !strings.HasSuffix(strings.ToLower(css_view_path), ".css") {
		return "", false
	}

	views_abs, err := filepath.Abs("views")
	if err != nil {
		return "", false
	}

	base := css_view_path[:len(css_view_path)-len(".css")]
	for _, extension := range []string{".scss", ".sass"} {
		candidate := base + extension
		info, stat_err := os.Stat(filepath.Join(views_abs, filepath.FromSlash(candidate)))
		if stat_err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	return "", false
}

// Scss_precompile_views compiles every non-partial SCSS/Sass file under the
// external views directory that does not already have a sibling CSS file.
func Scss_precompile_views() (int, []error) {
	views_abs, err := filepath.Abs("views")
	if err != nil {
		return 0, []error{err}
	}
	info, err := os.Stat(views_abs)
	if err != nil || !info.IsDir() {
		return 0, nil
	}

	compiled := 0
	compile_errors := []error{}

	walk_err := filepath.WalkDir(views_abs, func(file_path string, entry fs.DirEntry, walk_err error) error {
		if walk_err != nil {
			return nil
		}
		if entry.IsDir() {
			return nil
		}

		lower_name := strings.ToLower(entry.Name())
		if !strings.HasSuffix(lower_name, ".scss") && !strings.HasSuffix(lower_name, ".sass") {
			return nil
		}
		if strings.HasPrefix(entry.Name(), "_") {
			return nil
		}

		css_path := strings.TrimSuffix(file_path, filepath.Ext(file_path)) + ".css"
		if _, stat_err := os.Stat(css_path); stat_err == nil {
			return nil
		}

		rel, rel_err := filepath.Rel(views_abs, file_path)
		if rel_err != nil {
			return nil
		}
		view_path := filepath.ToSlash(rel)
		if _, ok, compile_err := scss_cached_css(view_path); ok {
			compiled++
		} else if compile_err != nil {
			compile_errors = append(compile_errors, fmt.Errorf("%s: %w", view_path, compile_err))
		}
		return nil
	})
	if walk_err != nil {
		compile_errors = append(compile_errors, walk_err)
	}

	if compiled > 0 {
		log.Printf("[SCSS] precompiled %d stylesheet(s)", compiled)
	}
	return compiled, compile_errors
}

func scss_compile_view(view_path string) ([]byte, []scss_source_stamp, string, error) {
	view_path = Clean_view_path(view_path)
	lower_path := strings.ToLower(view_path)
	if view_path == "" || (!strings.HasSuffix(lower_path, ".scss") && !strings.HasSuffix(lower_path, ".sass")) {
		return nil, nil, "", fmt.Errorf("unsupported stylesheet path")
	}

	source_path, skin_root, err := scss_resolve_path(view_path)
	if err != nil {
		return nil, nil, "", err
	}

	info, err := os.Stat(source_path)
	if err != nil {
		return nil, nil, "", err
	}
	if info.IsDir() {
		return nil, nil, "", fmt.Errorf("stylesheet is a directory")
	}
	if info.Size() > scss_max_source_bytes {
		return nil, nil, "", fmt.Errorf("stylesheet is too large")
	}

	source_stamps := []scss_source_stamp{{
		path:  source_path,
		mtime: info.ModTime(),
		size:  info.Size(),
	}}
	raw, err := os.ReadFile(source_path)
	if err != nil {
		return nil, nil, "", err
	}

	syntax := scss.SyntaxSCSS
	if strings.HasSuffix(lower_path, ".sass") {
		syntax = scss.SyntaxIndented
	}

	base_dir := filepath.Dir(source_path)
	options := &scss.Options{
		Syntax:               syntax,
		Style:                scss.Expanded,
		BaseDir:              base_dir,
		ImporterWithReferrer: scss_sandbox_importer(skin_root, base_dir, &source_stamps),
	}

	var css []byte
	compile_err := func() (compile_err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				compile_err = fmt.Errorf("scss panic: %v", recovered)
			}
		}()
		result, err := scss.CompileString(string(raw), options)
		if err != nil {
			return err
		}
		css = []byte(result.CSS)
		return nil
	}()
	if compile_err != nil {
		return nil, scss_unique_stamps(source_stamps), source_path, compile_err
	}
	return css, scss_unique_stamps(source_stamps), source_path, nil
}

func scss_resolve_path(view_path string) (string, string, error) {
	views_abs, err := filepath.Abs("views")
	if err != nil {
		return "", "", err
	}

	source_abs, err := filepath.Abs(filepath.Join(views_abs, filepath.FromSlash(view_path)))
	if err != nil {
		return "", "", err
	}
	if !scss_path_within(views_abs, source_abs) {
		return "", "", fmt.Errorf("stylesheet escapes views")
	}

	parts := strings.Split(view_path, "/")
	if len(parts) < 2 || parts[0] == "" {
		return "", "", fmt.Errorf("stylesheet is not inside a skin")
	}
	skin_abs := filepath.Join(views_abs, filepath.FromSlash(parts[0]))

	source_real, err := filepath.EvalSymlinks(source_abs)
	if err != nil {
		return "", "", err
	}
	source_real, err = filepath.Abs(source_real)
	if err != nil {
		return "", "", err
	}
	skin_real, err := filepath.EvalSymlinks(skin_abs)
	if err != nil {
		skin_real = skin_abs
	}
	skin_real, err = filepath.Abs(skin_real)
	if err != nil {
		return "", "", err
	}
	if !scss_path_within(skin_real, source_real) {
		return "", "", fmt.Errorf("stylesheet escapes its skin")
	}

	return source_real, skin_real, nil
}

func scss_cached_css(view_path string) ([]byte, bool, error) {
	view_path = Clean_view_path(view_path)
	if view_path == "" {
		return nil, false, nil
	}

	current_source, _, resolve_err := scss_resolve_path(view_path)
	if resolve_err != nil {
		return nil, false, nil
	}

	scss_cache_mu.RLock()
	entry, exists := scss_cache[view_path]
	scss_cache_mu.RUnlock()

	if exists && entry.err == nil && entry.source == current_source && scss_stamps_match(entry.stamps) {
		return entry.css, true, nil
	}
	if exists && entry.err != nil && entry.source == current_source && scss_stamps_match(entry.stamps) && time.Since(entry.checked) < scss_error_retry {
		return nil, false, entry.err
	}

	scss_compile_mu.Lock()
	defer scss_compile_mu.Unlock()

	scss_cache_mu.RLock()
	entry, exists = scss_cache[view_path]
	scss_cache_mu.RUnlock()
	if exists && entry.err == nil && entry.source == current_source && scss_stamps_match(entry.stamps) {
		return entry.css, true, nil
	}
	if exists && entry.err != nil && entry.source == current_source && scss_stamps_match(entry.stamps) && time.Since(entry.checked) < scss_error_retry {
		return nil, false, entry.err
	}

	css, stamps, source, err := scss_compile_view(view_path)

	entry = scss_cache_entry{
		source:  source,
		css:     css,
		stamps:  stamps,
		err:     err,
		checked: time.Now(),
	}
	scss_cache_mu.Lock()
	scss_cache[view_path] = entry
	scss_cache_mu.Unlock()

	if err != nil {
		log.Printf("[SCSS] %s: %v", view_path, err)
		return nil, false, err
	}
	return css, true, nil
}

func scss_sandbox_importer(skin_root string, base_dir string, stamps *[]scss_source_stamp) scss.ReferrerImporter {
	root_real, err := filepath.EvalSymlinks(skin_root)
	if err != nil {
		root_real = skin_root
	}
	root_real, err = filepath.Abs(root_real)
	if err != nil {
		root_real = skin_root
	}
	base_abs, err := filepath.Abs(base_dir)
	if err != nil {
		base_abs = base_dir
	}

	import_count := 0
	import_bytes := 0

	return func(import_url string, referrer string, for_import bool) (string, string, bool) {
		import_url = strings.TrimSpace(strings.ReplaceAll(import_url, "\\", "/"))
		if import_url == "" ||
			strings.Contains(import_url, "://") ||
			strings.HasPrefix(import_url, "sass:") ||
			strings.HasPrefix(import_url, "~") ||
			filepath.IsAbs(filepath.FromSlash(import_url)) {
			return "", "", false
		}

		base := base_abs
		if referrer != "" {
			if referrer_abs, err := filepath.Abs(referrer); err == nil {
				base = filepath.Dir(referrer_abs)
			}
		}

		for _, candidate := range scss_import_candidates(import_url, for_import) {
			target := filepath.Clean(filepath.Join(base, filepath.FromSlash(candidate)))
			if !scss_path_within(root_real, target) {
				continue
			}
			info, err := os.Stat(target)
			if err != nil || info.IsDir() {
				continue
			}
			if info.Size() > scss_max_source_bytes {
				return "", "", false
			}
			target_real, err := filepath.EvalSymlinks(target)
			if err != nil {
				continue
			}
			target_real, err = filepath.Abs(target_real)
			if err != nil || !scss_path_within(root_real, target_real) {
				continue
			}
			raw, err := os.ReadFile(target_real)
			if err != nil {
				continue
			}
			*stamps = append(*stamps, scss_source_stamp{
				path:  target_real,
				mtime: info.ModTime(),
				size:  info.Size(),
			})

			import_count++
			import_bytes += len(raw)
			if import_count > scss_max_imports || import_bytes > scss_max_import_bytes {
				return "", "", false
			}
			return string(raw), target_real, true
		}
		return "", "", false
	}
}

func scss_import_candidates(import_url string, for_import bool) []string {
	import_url = strings.TrimSpace(import_url)
	if import_url == "" {
		return nil
	}

	seen := map[string]bool{}
	candidates := []string{}
	add := func(candidate string) {
		if candidate == "" || seen[candidate] {
			return
		}
		seen[candidate] = true
		candidates = append(candidates, candidate)
	}

	extension := strings.ToLower(path.Ext(import_url))
	dir_name, file_name := path.Split(import_url)
	if file_name == "" {
		return nil
	}

	if extension != "" {
		add(import_url)
		add(path.Join(dir_name, "_"+file_name))
		if for_import {
			add(path.Join(dir_name, strings.TrimSuffix(file_name, extension)+".import"+extension))
		}
		return candidates
	}

	for _, suffix := range []string{".scss", ".sass", ".css"} {
		add(import_url + suffix)
		add(path.Join(dir_name, "_"+file_name+suffix))
		add(path.Join(import_url, "index"+suffix))
		add(path.Join(import_url, "_index"+suffix))
		if for_import {
			add(import_url + ".import" + suffix)
			add(path.Join(dir_name, "_"+file_name+".import"+suffix))
		}
	}
	return candidates
}

func scss_path_within(root string, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func scss_unique_stamps(stamps []scss_source_stamp) []scss_source_stamp {
	seen := map[string]bool{}
	result := make([]scss_source_stamp, 0, len(stamps))
	for _, stamp := range stamps {
		if stamp.path == "" || seen[stamp.path] {
			continue
		}
		seen[stamp.path] = true
		result = append(result, stamp)
	}
	return result
}

func scss_stamps_match(stamps []scss_source_stamp) bool {
	if len(stamps) == 0 {
		return false
	}
	for _, stamp := range stamps {
		info, err := os.Stat(stamp.path)
		if err != nil || info.Size() != stamp.size || !info.ModTime().Equal(stamp.mtime) {
			return false
		}
	}
	return true
}
