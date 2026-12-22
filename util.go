package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"mime"
	"net/http"
)

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, key string, detail ...string) {
	m := map[string]any{"error": key}
	if len(detail) > 0 {
		m["detail"] = detail[0]
	}
	writeJSON(w, code, m)
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, 400, "bad_request")
		return false
	}
	return true
}

func fsErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		writeErr(w, 404, "not_found")
	case errors.Is(err, fs.ErrPermission):
		writeErr(w, 403, "denied")
	case errors.Is(err, fs.ErrExist):
		writeErr(w, 409, "exists")
	default:
		writeErr(w, 500, "error", err.Error())
	}
}

func setDisposition(w http.ResponseWriter, name string, inline bool) {
	t := "attachment"
	if inline {
		t = "inline"
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType(t, map[string]string{"filename": name}))
}
