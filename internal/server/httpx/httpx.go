// Package httpx contains the transport-level helpers shared by the HTTP
// server and its feature subpackages. It only depends on the standard library
// and internal/store so feature packages can use it without importing server.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/usxs/mote/internal/store"
)

// APIError is the machine-readable error payload returned by JSON endpoints.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Envelope is the uniform response shape for the JSON API.
type Envelope struct {
	OK    bool      `json:"ok"`
	Data  any       `json:"data,omitempty"`
	Meta  any       `json:"meta,omitempty"`
	Error *APIError `json:"error,omitempty"`
}

// WriteJSON writes payload as UTF-8 JSON with the given status code.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

// WriteOK writes a successful envelope with optional metadata.
func WriteOK(w http.ResponseWriter, data any, meta any) {
	WriteJSON(w, http.StatusOK, Envelope{OK: true, Data: data, Meta: meta})
}

// WriteCreated writes a 201 successful envelope.
func WriteCreated(w http.ResponseWriter, data any) {
	WriteJSON(w, http.StatusCreated, Envelope{OK: true, Data: data})
}

// WriteFail writes a failed envelope with the given status and error payload.
func WriteFail(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, Envelope{OK: false, Error: &APIError{Code: code, Message: message}})
}

// WriteStoreError maps well-known persistence errors onto API responses.
func WriteStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		WriteFail(w, http.StatusNotFound, "not_found", "记录不存在")
		return
	}
	if errors.Is(err, store.ErrPasswordRequired) {
		WriteFail(w, http.StatusBadRequest, "password_required", "请填写访问口令")
		return
	}
	if errors.Is(err, store.ErrWrongPassword) {
		WriteFail(w, http.StatusForbidden, "wrong_password", "口令错误")
		return
	}
	WriteFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
}

// BadRequest writes the standard invalid_request error.
func BadRequest(w http.ResponseWriter, message string) {
	WriteFail(w, http.StatusBadRequest, "invalid_request", message)
}

// RequireStore returns st or writes the setup_required 503 response.
func RequireStore(w http.ResponseWriter, st *store.Store) *store.Store {
	if st == nil {
		WriteFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
	}
	return st
}

// DecodeJSON reads a bounded, single JSON object into dst.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			WriteFail(w, http.StatusRequestEntityTooLarge, "body_too_large", "请求体过大")
			return false
		}
		if errors.Is(err, io.EOF) {
			WriteFail(w, http.StatusBadRequest, "invalid_json", "请求体为空")
			return false
		}
		WriteFail(w, http.StatusBadRequest, "invalid_json", "JSON 格式无效: "+err.Error())
		return false
	}
	if dec.More() {
		WriteFail(w, http.StatusBadRequest, "invalid_json", "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

// DecodeOptionalJSON behaves like DecodeJSON but treats an empty body as an
// empty object, which suits optional request payloads.
func DecodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			WriteFail(w, http.StatusRequestEntityTooLarge, "body_too_large", "请求体过大")
			return false
		}
		WriteFail(w, http.StatusBadRequest, "invalid_json", "JSON 格式无效: "+err.Error())
		return false
	}
	if dec.More() {
		WriteFail(w, http.StatusBadRequest, "invalid_json", "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

// PathID parses a positive int64 path wildcard.
func PathID(r *http.Request, name string) (int64, bool) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// QueryInt reads a clamped integer query parameter.
func QueryInt(r *http.Request, key string, def, min, max int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if n < min {
		n = min
	}
	if max > 0 && n > max {
		n = max
	}
	return n
}

// QueryBool reports whether a query parameter is truthy.
func QueryBool(r *http.Request, key string) bool {
	v := r.URL.Query().Get(key)
	return v == "1" || v == "true" || v == "yes"
}
