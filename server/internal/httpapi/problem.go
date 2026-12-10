package httpapi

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

func codeForStatus(status int) string {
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

func newProblem(status int, detail string, errs ...error) *Problem {
	if detail == "" {
		detail = http.StatusText(status)
	}
	problem := &Problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
		Code:   codeForStatus(status),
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
		message := field.Message
		if existing, present := problem.Fields[location]; present {
			problem.Fields[location] = existing + "; " + message
		} else {
			if problem.Fields == nil {
				problem.Fields = map[string]string{}
			}
			problem.Fields[location] = message
		}
	}
	return problem
}

func newProblemWithCode(status int, code string, detail string) *Problem {
	problem := newProblem(status, detail)
	if code != "" {
		problem.Code = code
	}
	return problem
}

func newValidationProblem(fields map[string]string) *Problem {
	problem := newProblem(http.StatusUnprocessableEntity, "validation failed")
	problem.Code = "validation_failed"
	problem.Fields = fields
	return problem
}

func addFieldError(fields map[string]string, field string, message string) {
	if existing, present := fields[field]; present && existing != "" {
		fields[field] = existing + "; " + message
		return
	}
	fields[field] = message
}

func installProblemError() {
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		return newProblem(status, msg, errs...)
	}
}

func writeProblem(w http.ResponseWriter, status int, detail string) {
	problem := newProblem(status, detail)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem)
}

func problemNotFound(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, http.StatusNotFound, "route not found")
}

func problemMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, http.StatusMethodNotAllowed, "method not allowed")
}
