package route

import (
	"database/sql"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"opennamu/route/tool"
)

func View_w_redirect_target(db *sql.DB, doc_name string) (string, string) {
	target, anchor, redirect_exists := tool.Get_back_redirect_data(db, doc_name)
	if redirect_exists && target != "" {
		_, target_exists := tool.Get_data_title(db, target)
		if !target_exists {
			return "", ""
		}
	}
	return target, anchor
}

func View_w_child_exists(db *sql.DB, doc_name string) bool {
	return tool.Get_data_title_like(db, Move_all_like_escape(doc_name)+"/%")
}

func View_w_user_data(db *sql.DB, config tool.Config, doc_name string) string {
	user_name := strings.TrimPrefix(doc_name, "user:")
	if slash_index := strings.Index(user_name, "/"); slash_index >= 0 {
		user_name = user_name[:slash_index]
	}

	phrase := ""
	can_view_phrase := config.IP == user_name || tool.Check_permission(db, "treat_as_admin", config.IP)
	if tool.Get_user_set_exists(db, user_name, "pw") && tool.Get_user_document(db, user_name) && can_view_phrase && !tool.Check_permission(db, "treat_as_admin", user_name) {
		phrase_name := "phrase_user_page_owner"
		if tool.Check_permission(db, "owner", user_name) {
			phrase_name = "phrase_user_page_admin"
		}
		phrase = tool.Get_other_data(db, phrase_name)
	}
	if phrase != "" {
		phrase += `<hr class="main_hr">`
	}
	return phrase + `<div id="opennamu_get_user_info">` + tool.HTML_escape(user_name) + `</div><hr class="main_hr">`
}

func View_w_category_data(db *sql.DB, config tool.Config, doc_name string) string {
	type category_entry struct {
		name string
		view string
	}

	category_list := []category_entry{}
	category_seen := map[string]bool{}
	category_blur := map[string]bool{}
	manual_documents := map[string]bool{}
	manual_rows := tool.Get_category_manual_document_rows(db, doc_name)
	for manual_rows.Next() {
		name := ""
		if manual_rows.Scan(&name) == nil {
			manual_documents[name] = true
		}
	}
	manual_rows.Close()
	add_category := func(name string, view string) {
		if name == "" || category_seen[name] {
			return
		}
		if view == "" {
			view = name
		}
		category_seen[name] = true
		category_list = append(category_list, category_entry{name, view})
	}
	show_category_view := tool.Get_main_skin_set(db, config, "main_css_category_change_title") != "off"
	get_category_meta := func(name string) (string, bool) {
		view := ""
		if show_category_view {
			view, _ = tool.Get_category_meta(db, doc_name, name, "cat_view")
		}
		_, blur := tool.Get_category_meta(db, doc_name, name, "cat_blur")
		return view, blur
	}

	rows := tool.Get_category_rows(db, doc_name)
	for rows.Next() {
		name, view := "", ""
		if rows.Scan(&name, &view) == nil {
			category_view, blur := get_category_meta(name)
			if category_view != "" {
				view = category_view
			}
			if blur {
				category_blur[name] = true
			}
			add_category(name, view)
		}
	}
	rows.Close()

	if len(category_list) == 0 {
		rows = tool.Get_category_back_rows(db, doc_name)
		for rows.Next() {
			name, view := "", ""
			if rows.Scan(&name, &view) == nil {
				add_category(name, view)
			}
		}
		rows.Close()
	}

	if len(category_list) == 0 {
		if tool.Check_permission(db, "category_manual", config.IP) {
			return Category_manual_add_link(doc_name, "category") + `<hr class="main_hr">`
		}
		return ""
	}

	category_sub := ""
	category_doc := ""
	category_sub_count := 0
	category_doc_count := 0
	for _, entry := range category_list {
		class_name := ""
		if category_blur[entry.name] {
			class_name = ` class="opennamu_category_blur"`
		}
		item := `<li><a` + class_name + ` href="/w/` + tool.Url_parser(entry.name) + `">` + tool.HTML_escape(entry.view) + `</a>`
		manual_form := ""
		if manual_documents[entry.name] && tool.Check_permission(db, "category_manual", config.IP) && tool.Check_acl(db, entry.name, "", "document_edit", config.IP) {
			manual_form = ` ` + Category_manual_delete_link(doc_name, entry.name, doc_name)
		}
		if strings.HasPrefix(entry.name, "category:") {
			category_sub += item + manual_form + `</li>`
			category_sub_count++
		} else {
			category_doc += item + ` <a class="opennamu_link_inter" href="/xref/` + tool.Url_parser(entry.name) + `">(` + tool.Get_language(db, "backlink", true) + `)</a>` + manual_form + `</li>`
			category_doc_count++
		}
	}

	data := ""
	if category_sub != "" {
		data += `<h2>` + tool.Get_language(db, "under_category", true) + `</h2><ul><li>` + tool.Get_language(db, "all", true) + " : " + strconv.Itoa(category_sub_count) + `</li>` + category_sub + `</ul>`
	}
	if category_doc != "" {
		data += `<h2>` + tool.Get_language(db, "category_title", true) + `</h2><ul><li>` + tool.Get_language(db, "all", true) + " : " + strconv.Itoa(category_doc_count) + `</li>` + category_doc + `</ul>`
	}
	random_link := ""
	if category_doc_count > 0 {
		random_link = `<a href="/random/category/` + tool.Url_parser(doc_name) + `">(` + tool.Get_language(db, "random_category", false) + `)</a>`
	}
	if tool.Check_permission(db, "category_manual", config.IP) {
		data += ` ` + Category_manual_add_link(doc_name, "category")
	}
	if random_link != "" {
		random_link = ` ` + random_link
	}
	return data + random_link + `<hr class="main_hr">`
}

func Category_manual_delete_link(category_name string, doc_name string, return_name string) string {
	return `<a href="/category/delete/` + tool.Base64_encode(category_name) + `/` + tool.Base64_encode(doc_name) + `/` + tool.Base64_encode(return_name) + `">(-)</a>`
}

func Category_manual_add_form(db *sql.DB, config tool.Config, category_name string, doc_name string, return_name string) string {
	data := `<form method="post" action="/category/add">`
	if category_name == "" {
		data += `<div><input type="text" name="category" placeholder="` + tool.HTML_escape(tool.Get_language(db, "category", true)) + `"></div><hr class="main_hr">`
	} else {
		data += `<input type="hidden" name="category" value="` + tool.HTML_escape(category_name) + `">`
	}
	if doc_name == "" {
		data += `<div><input type="text" name="document" placeholder="` + tool.HTML_escape(tool.Get_language(db, "document", true)) + `"></div><hr class="main_hr">`
	} else {
		data += `<input type="hidden" name="document" value="` + tool.HTML_escape(doc_name) + `">`
	}
	data += `<input type="hidden" name="return" value="` + tool.HTML_escape(return_name) + `">`
	if category_name != "" && doc_name != "" {
		data += `<div>` + tool.Get_language(db, "category", true) + `: ` + tool.HTML_escape(strings.TrimPrefix(category_name, "category:")) + `</div>` +
			`<div>` + tool.Get_language(db, "document", true) + `: ` + tool.HTML_escape(doc_name) + `</div>`
	}
	captcha := tool.Get_captcha_ui(db, config)
	if captcha == "" {
		data += `<hr class="main_hr">`
	}
	data += captcha + `<div><button type="submit">` + tool.Get_language(db, "add", true) + `</button></div></form>`
	return data
}

func Category_manual_add_link(doc_name string, add_type string) string {
	return `<a href="/category/add/` + add_type + `/` + tool.Base64_encode(doc_name) + `">(+)</a>`
}

func View_w_manual_category_data(db *sql.DB, config tool.Config, doc_name string) string {
	can_edit := tool.Check_permission(db, "category_manual", config.IP) && tool.Check_acl(db, doc_name, "", "document_edit", config.IP)
	rows := tool.Get_category_manual_rows(db, doc_name)
	defer rows.Close()

	data := ""
	count := 0
	for rows.Next() {
		category_name, view := "", ""
		if rows.Scan(&category_name, &view) != nil {
			continue
		}
		if count > 0 {
			data += " | "
		}
		label := strings.TrimPrefix(category_name, "category:")
		if view == "" {
			view = label
		}
		data += `<a href="/w/` + tool.Url_parser(category_name) + `">` + tool.HTML_escape(view) + `</a>`
		if can_edit {
			data += ` ` + Category_manual_delete_link(category_name, doc_name, doc_name)
		}
		count++
	}
	if can_edit {
		if count > 0 {
			data += " "
		}
		data += Category_manual_add_link(doc_name, "document")
	}
	if !can_edit && count == 0 {
		return ""
	}
	return data
}

// View_w_category_suggestion_data renders suggestions outside the real
// category line, so suggested links are not mistaken for existing categories.
func View_w_category_suggestion_data(db *sql.DB, config tool.Config, doc_name string) string {
	if Related_is_namespace(doc_name) {
		return ""
	}
	can_edit := tool.Check_permission(db, "category_manual", config.IP) && tool.Check_acl(db, doc_name, "", "document_edit", config.IP)
	if !can_edit {
		return ""
	}

	data := ""
	if Related_document_enabled(db) && tool.Search_index_ready() {
		suggestion_api := Api_category_suggest(config, doc_name)
		if response, _ := suggestion_api["response"].(string); response == "ok" {
			if suggestions, ok := suggestion_api["data"].([]Category_suggestion); ok {
				if suggestion_html := Category_suggestion_html(db, doc_name, suggestions, "category_related_suggestion"); suggestion_html != "" {
					data += suggestion_html
				}
			}
		}
	}
	if Ai_enabled(db) && Ai_provider(db) == "ollama" && tool.Check_permission(db, "ai_use", config.IP) {
		if data != "" {
			data += " "
		}
		data += Category_ai_suggest_form(db, doc_name)
	}
	if data == "" {
		return ""
	}
	return `<div class="opennamu_category_suggestion_area">` + data + `</div>`
}

func View_w_merge_category_data(db *sql.DB, config tool.Config, doc_name string, render_data string) string {
	manual_data := View_w_manual_category_data(db, config, doc_name)
	suggestion_data := View_w_category_suggestion_data(db, config, doc_name)
	if manual_data == "" && suggestion_data == "" {
		return render_data
	}

	merged_data := render_data
	if manual_data != "" {
		category_start := strings.LastIndex(merged_data, `<div class="opennamu_category" id="cate">`)
		category_inserted := false
		if category_start >= 0 {
			category_end := strings.Index(merged_data[category_start:], `</div>`)
			if category_end >= 0 {
				category_end += category_start
				merged_data = merged_data[:category_end] + " | " + manual_data + merged_data[category_end:]
				category_inserted = true
			}
		}

		if !category_inserted {
			category_set := tool.Get_main_skin_set(db, config, "main_css_category_set")
			category_separator := `<hr class="main_hr">`
			merged_data += category_separator + `<div class="opennamu_category" id="cate">` + tool.Get_language(db, "category", true) + " : " + manual_data + `</div>`
			if category_set != "bottom" {
				merged_data = Move_render_category_top(merged_data)
			}
		}
	}

	if suggestion_data != "" {
		merged_data = Insert_category_suggestion_data(merged_data, suggestion_data)
	}
	return merged_data
}

func Insert_category_suggestion_data(render_data string, suggestion_data string) string {
	category_start := strings.LastIndex(render_data, `<div class="opennamu_category" id="cate">`)
	if category_start >= 0 {
		category_end := strings.Index(render_data[category_start:], `</div>`)
		if category_end >= 0 {
			category_end += category_start + len(`</div>`)
			return render_data[:category_end] + `<hr class="main_hr">` + suggestion_data + render_data[category_end:]
		}
	}
	if render_data != "" {
		render_data += `<hr class="main_hr">`
	}
	return render_data + suggestion_data
}

func View_w_file_data(db *sql.DB, doc_name string) string {
	file_name := strings.TrimPrefix(doc_name, "file:")
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(file_name)), ".")
	if extension == "" {
		return ""
	}

	base_name := strings.TrimSuffix(file_name, filepath.Ext(file_name))
	storage_name := tool.File_name_to_dir(base_name, extension)
	var source_file io.ReadSeeker
	var source_close func()
	file_size := int64(0)

	if tool.File_blob_available(db) {
		blob_reader, open_err := tool.File_blob_open(db, doc_name)
		if open_err == nil {
			source_file = blob_reader
			source_close = func() { _ = blob_reader.Close() }
			file_size = blob_reader.Size()
		} else {
			// DB 저장 모드로 바꾸기 전에 저장된 로컬 파일은 그대로 표시한다.
			local_path, found := File_local_path(db, doc_name)
			if !found {
				return ""
			}

			file_info, stat_err := os.Stat(local_path)
			if stat_err != nil || file_info.IsDir() {
				return ""
			}
			file_size = file_info.Size()

			file, file_err := os.Open(local_path)
			if file_err == nil {
				source_file = file
				source_close = func() { _ = file.Close() }
			}
		}
	} else {
		file_path := filepath.Join(tool.Get_file_main_dir(db), storage_name)
		file_info, stat_err := os.Stat(file_path)
		if stat_err != nil || file_info.IsDir() {
			// 로컬로 되돌린 뒤에도 DB에 남아 있는 파일은 계속 표시한다.
			blob_reader, open_err := tool.File_blob_open(db, doc_name)
			if open_err != nil {
				return ""
			}

			source_file = blob_reader
			source_close = func() { _ = blob_reader.Close() }
			file_size = blob_reader.Size()
		} else {
			file_size = file_info.Size()

			file, open_err := os.Open(file_path)
			if open_err == nil {
				source_file = file
				source_close = func() { _ = file.Close() }
			}
		}
	}
	if source_close != nil {
		defer source_close()
	}

	cache_revision := tool.Get_history_last_revision(db, doc_name)
	if cache_revision == "" {
		cache_revision = "1"
	}
	image_url := "/image/" + tool.Url_parser(storage_name) + ".cache_v" + tool.Url_parser(cache_revision)

	is_image := tool.Is_image_extension(extension)
	is_audio := tool.Is_audio_extension(extension)
	is_video := tool.Is_video_extension(extension)
	resolution := "-"
	if is_image {
		resolution = "Vector"
		if source_file != nil {
			image_config, _, decode_err := image.DecodeConfig(source_file)
			if decode_err == nil {
				resolution = strconv.Itoa(image_config.Width) + "x" + strconv.Itoa(image_config.Height)
			}
		}
	}

	media := ""
	if is_image {
		media = `<img src="` + image_url + `">`
	}
	if is_audio {
		media = `<audio controls src="` + image_url + `"></audio>`
	}
	if is_video {
		media = `<video controls preload="metadata" src="` + image_url + `"></video>`
	}

	return media + `<h2>` + tool.Get_language(db, "data", true) + `</h2>` +
		`<div>` + tool.Get_language(db, "url", true) + `: <a href="/image/` + tool.Url_parser(storage_name) + `">` + tool.Get_language(db, "link", true) + `</a></div>` +
		`<div>` + tool.Get_language(db, "volume", true) + `: ` + strconv.FormatFloat(float64(file_size)/1000, 'f', 1, 64) + `KB</div>` +
		`<div>` + tool.Get_language(db, "resolution", true) + `: ` + resolution + `</div>` +
		`<h2>` + tool.Get_language(db, "content", true) + `</h2>`
}
