package route

import (
	"bytes"
	"context"
	"database/sql"
	stdjson "encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"opennamu/route/tool"
)

const ollama_default_url = "http://127.0.0.1:11434"
const openrouter_default_url = "https://openrouter.ai/api/v1"
const ollama_timeout = 10 * time.Minute
const ollama_idle_timeout = 90 * time.Second
const ai_timeout = 10 * time.Minute

func Normalize_http_base_url(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", true
	}
	if strings.ContainsAny(value, " \t\r\n") {
		return "", false
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return "", false
	}

	normalized := strings.TrimRight(value, "/")
	if normalized == "" {
		return "", false
	}
	if _, err := url.Parse(normalized); err != nil {
		return "", false
	}
	return normalized, true
}

func Normalize_ollama_url(value string) (string, bool) {
	return Normalize_http_base_url(value)
}

func Get_ollama_url(db *sql.DB) string {
	if db == nil {
		return ollama_default_url
	}

	normalized, ok := Normalize_ollama_url(tool.Get_setting_value(db, "ollama_url", "", ""))
	if !ok || normalized == "" {
		return ollama_default_url
	}
	return normalized
}

func Get_openrouter_url(db *sql.DB) string {
	if db == nil {
		return openrouter_default_url
	}

	normalized, ok := Normalize_http_base_url(tool.Get_setting_value(db, "openrouter_url", "", ""))
	if !ok || normalized == "" {
		return openrouter_default_url
	}
	return normalized
}

func Openrouter_chat_url(base_url string) string {
	base_url = strings.TrimRight(strings.TrimSpace(base_url), "/")
	if strings.HasSuffix(base_url, "/chat/completions") {
		return base_url
	}
	return base_url + "/chat/completions"
}

type openai_request_data struct {
	Model string `json:"model"`
	Input string `json:"input"`
	Store bool   `json:"store"`
}

type openai_output_content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type openai_output_item struct {
	Content []openai_output_content `json:"content"`
}

type openai_response_data struct {
	Output []openai_output_item `json:"output"`
}

type google_request_data struct {
	Contents []google_content `json:"contents"`
}

type google_content struct {
	Parts []google_part `json:"parts"`
}

type google_part struct {
	Text string `json:"text"`
}

type google_response_data struct {
	Candidates []struct {
		Content google_content `json:"content"`
	} `json:"candidates"`
}

func Ai_enabled(db *sql.DB) bool {
	if db == nil {
		return false
	}
	return tool.Get_setting_value_exact(db, "ai_enable", "", "") != ""
}

func Ai_provider(db *sql.DB) string {
	provider := tool.Get_setting_value(db, "ai_provider", "", "ollama")
	if provider != "openai" && provider != "google" && provider != "openrouter" {
		return "ollama"
	}
	return provider
}

func Ai_default_model(provider string) string {
	switch provider {
	case "openai":
		return "gpt-5"
	case "google":
		return "gemini-3.8-flash"
	case "openrouter":
		return "openrouter/auto"
	default:
		return "gemma4:e4b"
	}
}

func Ai_model_value(db *sql.DB, model string) string {
	model = strings.TrimSpace(model)
	if model != "" {
		return model
	}

	provider := Ai_provider(db)
	model = strings.TrimSpace(tool.Get_setting_value(db, "ai_model", "", ""))
	if model == "" {
		model = Ai_default_model(provider)
	}
	return model
}

func Api_ai_stream(db *sql.DB, model string, prompt string) (string, error) {
	if !Ai_enabled(db) {
		return "", fmt.Errorf("ai is disabled")
	}
	provider := Ai_provider(db)
	model = Ai_model_value(db, model)

	switch provider {
	case "openai":
		api_key := tool.Get_setting_value(db, "openai_api_key", "", "")
		return Api_openai(model, prompt, api_key)
	case "google":
		api_key := tool.Get_setting_value(db, "google_api_key", "", "")
		return Api_google(model, prompt, api_key)
	case "openrouter":
		api_key := tool.Get_setting_value(db, "openrouter_api_key", "", "")
		return Api_openrouter_at(Get_openrouter_url(db), model, prompt, api_key)
	default:
		return Api_ollama_stream_at(Get_ollama_url(db), model, prompt)
	}
}

func Api_openai(model string, prompt string, api_key string) (string, error) {
	if strings.TrimSpace(api_key) == "" {
		return "", fmt.Errorf("openai api key is not configured")
	}

	request_data, err := stdjson.Marshal(openai_request_data{
		Model: model,
		Input: prompt,
		Store: false,
	})
	if err != nil {
		return "", err
	}

	request, err := http.NewRequest(
		http.MethodPost,
		"https://api.openai.com/v1/responses",
		bytes.NewReader(request_data),
	)
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+api_key)
	request.Header.Set("Content-Type", "application/json")

	response, err := (&http.Client{Timeout: ai_timeout}).Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("openai status: %s", response.Status)
	}

	response_data := openai_response_data{}
	if err := stdjson.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&response_data); err != nil {
		return "", err
	}

	answer := strings.Builder{}
	for _, output := range response_data.Output {
		for _, content := range output.Content {
			if content.Type == "output_text" {
				answer.WriteString(content.Text)
			}
		}
	}
	if answer.Len() == 0 {
		return "", fmt.Errorf("openai response has no text")
	}
	return answer.String(), nil
}

func Ollama_search_prompt(db *sql.DB, config tool.Config, question string) (string, []string) {
	context_data, source_list := Ollama_document_context(db, config, question)
	prompt := tool.Get_language(db, "ai_search_prompt", false) + "\n\n" + context_data + "\n" + tool.Get_language(db, "ai_search_question", false) + " " + question
	return prompt, source_list
}

func Api_google(model string, prompt string, api_key string) (string, error) {
	if strings.TrimSpace(api_key) == "" {
		return "", fmt.Errorf("google api key is not configured")
	}

	model = strings.TrimPrefix(model, "models/")
	request_data, err := stdjson.Marshal(google_request_data{
		Contents: []google_content{{
			Parts: []google_part{{Text: prompt}},
		}},
	})
	if err != nil {
		return "", err
	}

	request, err := http.NewRequest(
		http.MethodPost,
		"https://generativelanguage.googleapis.com/v1beta/models/"+url.PathEscape(model)+":generateContent",
		bytes.NewReader(request_data),
	)
	if err != nil {
		return "", err
	}
	request.Header.Set("x-goog-api-key", api_key)
	request.Header.Set("Content-Type", "application/json")

	response, err := (&http.Client{Timeout: ai_timeout}).Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("google status: %s", response.Status)
	}

	response_data := google_response_data{}
	if err := stdjson.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&response_data); err != nil {
		return "", err
	}

	answer := strings.Builder{}
	for _, candidate := range response_data.Candidates {
		for _, part := range candidate.Content.Parts {
			answer.WriteString(part.Text)
		}
	}
	if answer.Len() == 0 {
		return "", fmt.Errorf("google response has no text")
	}
	return answer.String(), nil
}

type openrouter_message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openrouter_request_data struct {
	Model    string               `json:"model"`
	Messages []openrouter_message `json:"messages"`
}

type openrouter_response_data struct {
	Choices []struct {
		Message openrouter_message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func Api_openrouter(model string, prompt string, api_key string) (string, error) {
	return Api_openrouter_at(openrouter_default_url, model, prompt, api_key)
}

func Api_openrouter_at(endpoint string, model string, prompt string, api_key string) (string, error) {
	api_key = strings.TrimSpace(api_key)
	if api_key == "" {
		return "", fmt.Errorf("openrouter api key is not configured")
	}
	normalized_endpoint, ok := Normalize_http_base_url(endpoint)
	if !ok {
		return "", fmt.Errorf("invalid openrouter url")
	}
	if normalized_endpoint == "" {
		normalized_endpoint = openrouter_default_url
	}
	endpoint = Openrouter_chat_url(normalized_endpoint)

	request_data, err := stdjson.Marshal(openrouter_request_data{
		Model: model,
		Messages: []openrouter_message{{
			Role:    "user",
			Content: prompt,
		}},
	})
	if err != nil {
		return "", err
	}

	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(request_data))
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+api_key)
	request.Header.Set("Content-Type", "application/json")

	response, err := (&http.Client{Timeout: ai_timeout}).Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("openrouter status: %s", response.Status)
	}

	response_data := openrouter_response_data{}
	if err := stdjson.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&response_data); err != nil {
		return "", err
	}
	if response_data.Error != nil && response_data.Error.Message != "" {
		return "", fmt.Errorf("openrouter: %s", response_data.Error.Message)
	}

	answer := strings.Builder{}
	for _, choice := range response_data.Choices {
		answer.WriteString(choice.Message.Content)
	}
	if answer.Len() == 0 {
		return "", fmt.Errorf("openrouter response has no text")
	}
	return answer.String(), nil
}

type ollama_request_data struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
}

type ollama_response_data struct {
	Response string `json:"response"`
	Error    string `json:"error"`
	Done     bool   `json:"done"`
}

type ollama_category_options struct {
	Temperature float64 `json:"temperature"`
	NumPredict  int     `json:"num_predict"`
}

type ollama_category_json_request_data struct {
	Model   string                  `json:"model"`
	Prompt  string                  `json:"prompt"`
	Stream  bool                    `json:"stream"`
	Format  string                  `json:"format"`
	Options ollama_category_options `json:"options"`
}

func Ollama_category_json_request(ollama_url string, model string, prompt string, timeout time.Duration) (string, error) {
	ollama_url = strings.TrimRight(strings.TrimSpace(ollama_url), "/")
	if ollama_url == "" {
		ollama_url = ollama_default_url
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gemma4:e4b"
	}

	request_data, err := stdjson.Marshal(ollama_category_json_request_data{
		Model:  model,
		Prompt: prompt,
		Stream: false,
		Format: "json",
		Options: ollama_category_options{
			Temperature: 0,
			NumPredict:  256,
		},
	})
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		ollama_url+"/api/generate",
		bytes.NewReader(request_data),
	)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := (&http.Client{}).Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama status: %s", response.Status)
	}

	var response_data ollama_response_data
	if err := stdjson.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&response_data); err != nil {
		return "", err
	}
	if response_data.Error != "" {
		return "", fmt.Errorf("ollama: %s", response_data.Error)
	}
	if strings.TrimSpace(response_data.Response) == "" {
		return "", fmt.Errorf("ollama response is empty")
	}

	return response_data.Response, nil
}

type ollama_stream_data struct {
	response ollama_response_data
	err      error
}

func Api_ollama_stream(model string, prompt string) (string, error) {
	return Api_ollama_stream_at(ollama_default_url, model, prompt)
}

func Api_ollama_stream_at(ollama_url string, model string, prompt string) (string, error) {
	normalized_url, ok := Normalize_ollama_url(ollama_url)
	if !ok {
		return "", fmt.Errorf("invalid ollama url")
	}
	if normalized_url == "" {
		normalized_url = ollama_default_url
	}

	model = strings.TrimSpace(model)
	if model == "" {
		model = "gemma4:e4b"
	}

	request_data, err := stdjson.Marshal(ollama_request_data{
		Model:  model,
		Prompt: prompt,
		Stream: true,
	})
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), ollama_timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		normalized_url+"/api/generate",
		bytes.NewReader(request_data),
	)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := (&http.Client{}).Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama status: %s", response.Status)
	}

	chunk_channel := make(chan ollama_stream_data, 1)
	go tool.Run_safe_goroutine("ollama_stream_decoder", func() {
		decoder := stdjson.NewDecoder(io.LimitReader(response.Body, 4<<20))
		for {
			response_data := ollama_response_data{}
			if decode_err := decoder.Decode(&response_data); decode_err != nil {
				chunk_channel <- ollama_stream_data{err: decode_err}
				return
			}
			chunk_channel <- ollama_stream_data{response: response_data}
			if response_data.Done {
				return
			}
		}
	})

	idle_timer := time.NewTimer(ollama_idle_timeout)
	defer idle_timer.Stop()
	reset_idle_timer := func() {
		if !idle_timer.Stop() {
			select {
			case <-idle_timer.C:
			default:
			}
		}
		idle_timer.Reset(ollama_idle_timeout)
	}

	answer := strings.Builder{}
	for {
		select {
		case chunk := <-chunk_channel:
			if chunk.err != nil {
				return "", chunk.err
			}
			reset_idle_timer()
			if chunk.response.Error != "" {
				return "", fmt.Errorf("ollama: %s", chunk.response.Error)
			}
			answer.WriteString(chunk.response.Response)
			if chunk.response.Done {
				return answer.String(), nil
			}
		case <-idle_timer.C:
			cancel()
			return "", fmt.Errorf("ollama idle timeout")
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

type Api_ollama_stream_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
	Source   []string        `json:"source,omitempty"`
}

func Api_ollama_stream_post(config tool.Config, question string, model string) Api_ollama_stream_result {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if !tool.Check_permission(db, "ai_use", config.IP) {
		return Api_ollama_stream_result{Response: tool.Api_status_require_auth}
	}
	if !Ai_enabled(db) {
		return Api_ollama_stream_result{Response: tool.Api_status_error, Data: "ai disabled"}
	}

	question = strings.TrimSpace(question)
	if question == "" {
		return Api_ollama_stream_result{Response: tool.Api_status_error, Data: "question"}
	}
	if tool.Get_len(question) > 1000 {
		question = tool.Get_slice(question, 0, 1000)
	}

	model = Ai_model_value(db, model)

	prompt, source_list := Ollama_search_prompt(db, config, question)
	answer, err := Api_ai_stream(db, model, prompt)
	if err != nil {
		return Api_ollama_stream_result{Response: tool.Api_status_error, Data: "ai", Source: source_list}
	}

	return Api_ollama_stream_result{Response: tool.Api_status_ok, Data: answer, Source: source_list}
}
