// Package httpx has the small JSON helpers every handler needs, so all services
// answer errors in the same shape: {"error":{"code":"...","message":"..."}}.
package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
)

const maxBody = 1 << 20 // 1 MiB; photo upload reads the body itself

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// WriteJSON writes v with the status code.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// Error writes {"error":{"code","message"}}. code is a short machine-readable
// reason (for example "out_of_stock"), message is text for the user.
func Error(w http.ResponseWriter, status int, code, message string) {
	var b errorBody
	b.Error.Code = code
	b.Error.Message = message
	WriteJSON(w, status, b)
}

// Decode reads a JSON body of up to 1 MiB into v.
func Decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return errors.New("invalid JSON body: " + err.Error())
	}
	return nil
}
