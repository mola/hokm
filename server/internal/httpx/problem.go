// Package httpx holds the HTTP conventions every handler follows: RFC 9457
// problem responses, request IDs, structured access logs and a shared
// rate limiter. Handlers never write bare strings; clients always get JSON with
// a machine-readable code.
package httpx

import (
	"encoding/json"
	"errors"
	"net/http"

	"hokm/engine/proto"
)

// Problem is an RFC 9457 error body with a stable application code.
type Problem struct {
	Type      string            `json:"type,omitempty"`
	Title     string            `json:"title"`
	Status    int               `json:"status"`
	Detail    string            `json:"detail,omitempty"`
	Code      string            `json:"code,omitempty"`
	RequestID string            `json:"requestId,omitempty"`
	Instance  string            `json:"instance,omitempty"`
	Errors    map[string]string `json:"errors,omitempty"`
}

const contentTypeProblem = "application/problem+json"

// WriteProblem emits a problem response, adding the request ID so a client
// error can be matched to a server log line.
func WriteProblem(w http.ResponseWriter, r *http.Request, p Problem) {
	if p.Status == 0 {
		p.Status = http.StatusInternalServerError
	}
	if p.Title == "" {
		p.Title = http.StatusText(p.Status)
	}
	if p.RequestID == "" {
		p.RequestID = RequestIDFrom(r.Context())
	}
	w.Header().Set("Content-Type", contentTypeProblem)
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// Error writes a problem with a code and detail.
func Error(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	WriteProblem(w, r, Problem{Status: status, Code: code, Detail: detail})
}

// FromError maps a domain error onto a problem response. Engine rule errors keep
// their code; everything else becomes an opaque 500 so internals never leak.
func FromError(w http.ResponseWriter, r *http.Request, err error) {
	var rule *proto.RuleError
	if errors.As(err, &rule) {
		Error(w, r, StatusForCode(rule.Code), rule.Code, rule.Message)
		return
	}
	Error(w, r, http.StatusInternalServerError, "internal", "unexpected error")
}

// StatusForCode maps a rule code to the HTTP status that best describes it.
func StatusForCode(code string) int {
	switch code {
	case proto.CodeNotYourTurn, proto.CodeWrongPhase, proto.CodeIllegalMove,
		proto.CodeNotInHand, proto.CodeMatchOver, proto.CodeBadMove, proto.CodeBadCard:
		return http.StatusUnprocessableEntity
	case proto.CodeBadState:
		return http.StatusBadRequest
	}
	return http.StatusBadRequest
}

// JSON writes a JSON body.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// DecodeJSON reads a JSON body with a size limit.
func DecodeJSON(r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	body := http.MaxBytesReader(nil, r.Body, maxBytes)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return proto.Errf(proto.CodeBadMove, "invalid JSON body: %v", err)
	}
	return nil
}
