package problem

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

type Problem struct {
	Type   string            `json:"type"`
	Title  string            `json:"title"`
	Status int               `json:"status"`
	Detail string            `json:"detail"`
	Code   string            `json:"code"`
	Fields map[string]string `json:"fields,omitempty"`
}

func (p *Problem) Error() string {
	return p.Detail
}

func (p *Problem) GetStatus() int {
	return p.Status
}

func (p *Problem) ContentType(ct string) string {
	if ct == "application/json" {
		return "application/problem+json"
	}
	return ct
}

func CodeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "bad_request"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusMethodNotAllowed:
		return "method_not_allowed"
	case http.StatusConflict:
		return "conflict"
	case http.StatusUnprocessableEntity:
		return "validation_failed"
	case http.StatusTooManyRequests:
		return "too_many_requests"
	case http.StatusInternalServerError:
		return "internal_error"
	case http.StatusNotImplemented:
		return "not_implemented"
	case http.StatusServiceUnavailable:
		return "not_ready"
	default:
		return "error"
	}
}

func New(status int, detail string, errs ...error) *Problem {
	if detail == "" {
		detail = http.StatusText(status)
	}
	p := &Problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
		Code:   CodeForStatus(status),
	}
	for _, err := range errs {
		if err == nil {
			continue
		}
		converted, ok := err.(huma.ErrorDetailer)
		if !ok {
			continue
		}
		field := converted.ErrorDetail()
		location := field.Location
		location = strings.TrimPrefix(location, "body.")
		if index := strings.Index(location, "["); index >= 0 {
			location = location[:index]
		}
		if location == "" {
			location = "detail"
		}
		if p.Fields == nil {
			p.Fields = map[string]string{}
		}
		AddFieldError(p.Fields, location, field.Message)
	}
	return p
}

func NewWithCode(status int, code string, detail string) *Problem {
	p := New(status, detail)
	if code != "" {
		p.Code = code
	}
	return p
}

func NewValidation(fields map[string]string) *Problem {
	p := New(http.StatusUnprocessableEntity, "validation failed")
	p.Code = "validation_failed"
	p.Fields = fields
	return p
}

func AddFieldError(fields map[string]string, field string, message string) {
	if existing, present := fields[field]; present && existing != "" {
		fields[field] = existing + "; " + message
		return
	}
	fields[field] = message
}

func Respond(w http.ResponseWriter, p *Problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

func Write(w http.ResponseWriter, status int, detail string) {
	Respond(w, New(status, detail))
}

func WriteCoded(w http.ResponseWriter, status int, code string, detail string) {
	Respond(w, NewWithCode(status, code, detail))
}

func Install() {
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		return New(status, msg, errs...)
	}
}
