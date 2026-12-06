package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// apiError is the JSON error envelope.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg}})
}

// fail maps domain errors to HTTP responses without leaking internals.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var ve *model.ValidationError
	switch {
	case errors.As(err, &ve):
		writeJSON(w, http.StatusBadRequest, map[string]apiError{"error": {Code: "invalid", Message: ve.Message, Field: ve.Field}})
	case errors.Is(err, store.ErrNotFound), errors.Is(err, live.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, store.ErrStale):
		writeErr(w, http.StatusConflict, "stale", err.Error())
	case errors.Is(err, store.ErrConflict):
		writeErr(w, http.StatusConflict, "conflict", "already exists")
	case errors.As(err, new(*live.OwnedElsewhere)):
		// The session runs on another node and this request may not be
		// forwarded (again): the client retries and gets routed.
		w.Header().Set("Retry-After", "1")
		writeErr(w, http.StatusServiceUnavailable, "moved", "the session is moving, please retry")
	case errors.Is(err, live.ErrBusy):
		w.Header().Set("Retry-After", "1")
		writeErr(w, http.StatusServiceUnavailable, "busy", err.Error())
	case errors.Is(err, live.ErrFull):
		writeErr(w, http.StatusServiceUnavailable, "full", err.Error())
	case errors.Is(err, live.ErrNotParticipant):
		writeErr(w, http.StatusUnauthorized, "rejoin", err.Error())
	case errors.Is(err, live.ErrClosed), errors.Is(err, live.ErrNotCurrent), errors.Is(err, live.ErrLocked),
		errors.Is(err, live.ErrTimeUp), errors.Is(err, live.ErrAlreadyAnswered), errors.Is(err, live.ErrLimit),
		errors.Is(err, live.ErrQADisabled), errors.Is(err, live.ErrQANotOpen), errors.Is(err, live.ErrQAClosed):
		writeErr(w, http.StatusConflict, errCode(err), err.Error())
	case errors.Is(err, live.ErrSuperseded):
		writeErr(w, http.StatusConflict, "superseded", err.Error())
	case errors.Is(err, live.ErrRejected):
		writeErr(w, http.StatusUnprocessableEntity, "rejected", err.Error())
	case errors.Is(err, live.ErrTooSoon):
		w.Header().Set("Retry-After", "2")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", err.Error())
	case errors.Is(err, live.ErrBadAction):
		writeErr(w, http.StatusBadRequest, "bad_action", err.Error())
	case errors.Is(err, auth.ErrPasswordPolicy):
		writeErr(w, http.StatusBadRequest, "password_policy", err.Error())
	case errors.Is(err, errBodyTooLarge):
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "request body too large")
	case errors.Is(err, errBadJSON):
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
	case featureErr(w, err):
	default:
		s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		writeErr(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func errCode(err error) string {
	switch {
	case errors.Is(err, live.ErrClosed):
		return "closed"
	case errors.Is(err, live.ErrNotCurrent):
		return "not_current"
	case errors.Is(err, live.ErrLocked):
		return "locked"
	case errors.Is(err, live.ErrTimeUp):
		return "time_up"
	case errors.Is(err, live.ErrAlreadyAnswered):
		return "already_answered"
	case errors.Is(err, live.ErrLimit):
		return "limit"
	case errors.Is(err, live.ErrQANotOpen):
		return "qa_not_open"
	case errors.Is(err, live.ErrQAClosed):
		return "qa_closed"
	}
	return "qa_disabled"
}

var (
	errBodyTooLarge = errors.New("body too large")
	errBadJSON      = errors.New("malformed JSON")
)

// decode reads a single JSON object with unknown fields rejected.
func decode(w http.ResponseWriter, r *http.Request, limit int64, v any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || mt != "application/json" {
			return fmt.Errorf("%w: content type must be application/json", errBadJSON)
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return errBodyTooLarge
		}
		return fmt.Errorf("%w: %s", errBadJSON, sanitizeJSONErr(err))
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: unexpected data after JSON object", errBadJSON)
	}
	return nil
}

// sanitizeJSONErr shortens decoder errors and strips echoed input.
func sanitizeJSONErr(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, "json: "); i >= 0 {
		msg = msg[i+6:]
	}
	if len(msg) > 120 {
		msg = msg[:120]
	}
	return msg
}
