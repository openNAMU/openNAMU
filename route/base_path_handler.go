package route

import (
	"net/http"
	"net/url"
	"strings"

	"opennamu/route/tool"
)

type base_path_handler struct {
	next      http.Handler
	base_path string
}

func Base_path_handler(next http.Handler, base_path string) (http.Handler, error) {
	normalized, err := tool.Normalize_base_path(base_path)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return next, nil
	}
	return &base_path_handler{next: next, base_path: normalized}, nil
}

func (handler *base_path_handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.URL == nil {
		handler.next.ServeHTTP(writer, request)
		return
	}

	request_path := request.URL.Path
	if request_path == handler.base_path {
		target := &url.URL{
			Path:     handler.base_path + "/",
			RawQuery: request.URL.RawQuery,
		}
		http.Redirect(writer, request, target.String(), http.StatusPermanentRedirect)
		return
	}
	if !strings.HasPrefix(request_path, handler.base_path+"/") {
		http.NotFound(writer, request)
		return
	}

	stripped_path := strings.TrimPrefix(request_path, handler.base_path)
	if stripped_path == "" {
		stripped_path = "/"
	}
	if strings.Contains(stripped_path, "\\") || strings.Contains(stripped_path, "//") {
		http.NotFound(writer, request)
		return
	}
	for _, segment := range strings.Split(stripped_path, "/") {
		if segment == ".." {
			http.NotFound(writer, request)
			return
		}
	}

	next_request := new(http.Request)
	*next_request = *request
	next_url := *request.URL
	next_url.Path = stripped_path
	next_url.RawPath = ""
	next_request.URL = &next_url
	next_request.RequestURI = next_url.RequestURI()
	handler.next.ServeHTTP(writer, next_request)
}
