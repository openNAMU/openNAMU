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
const ollama_timeout = 10 * time.Minute
const ollama_idle_timeout = 90 * time.Second
const ai_timeout = 10 * time.Minute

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

// Ai_enabled reports whether the administrator has enabled the AI feature.
// Provider and model settings alone do not enable AI; this keeps AI buttons and
// background jobs hidden on installations that have never opted in.
func Ai_enabled(db *sql.DB) bool {
	if db == nil {
		return false
	}
	return tool.Get_setting_value_exact(db, "ai_enable", "", "") != ""
}

func Ai_provider(db *sql.DB) string {
	provider := tool.Get_setting_value(db, "ai_provider", "", "ollama")
	if provider != "openai" && provider != "google" {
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
	default:
		return Api_ollama_stream(model, prompt)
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

// Ollama_category_json_request asks a local Ollama model for a JSON-only
// category answer. The URL is explicit so tests can use a local test server.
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

func Api_ollama(model string, prompt string) (string, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gemma4:e4b"
	}

	request_data, err := stdjson.Marshal(ollama_request_data{
		Model:  model,
		Prompt: prompt,
		Stream: false,
	})
	if err != nil {
		return "", err
	}

	request, err := http.NewRequest(
		http.MethodPost,
		ollama_default_url+"/api/generate",
		bytes.NewReader(request_data),
	)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")

	client := http.Client{Timeout: ollama_timeout}
	response, err := client.Do(request)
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

	return response_data.Response, nil
}

type ollama_stream_data struct {
	response ollama_response_data
	err      error
}

func Api_ollama_stream(model string, prompt string) (string, error) {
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
		ollama_default_url+"/api/generate",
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
	go func() {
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
	}()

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

// Api_ollama_stream_result는 AI 스트림 응답이다.
type Api_ollama_stream_result struct {
	Response tool.Api_status `json:"response"`
	Data     string          `json:"data,omitempty"`
	Source   []string        `json:"source,omitempty"`
}

func Api_ollama_stream_post(config tool.Config, question string, model string) Api_ollama_stream_result {
	db := tool.DB_connect()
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

	context_data, source_list := Ollama_document_context(db, config, question)
	prompt := "너는 위키 문서 검색을 돕는 AI다. 아래 참고 문서에 있는 내용만 근거로 답변하고, 근거가 없으면 모른다고 답변해라. 참고 문서: " + context_data + " 질문: " + question
	answer, err := Api_ai_stream(db, model, prompt)
	if err != nil {
		return Api_ollama_stream_result{Response: tool.Api_status_error, Data: "ai", Source: source_list}
	}

	return Api_ollama_stream_result{Response: tool.Api_status_ok, Data: answer, Source: source_list}
}
