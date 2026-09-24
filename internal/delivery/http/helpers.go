package httpapi

import (
	"encoding/json"
	"net/http"
)

// writeJSON serializes v and writes it with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

// decodeJSON parses the request body into dst. On failure it writes a 400
// error envelope and returns the error so the caller can abort.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, errorEnvelope("bad_request", "malformed JSON body: "+err.Error()))
		return err
	}
	return nil
}

// errorEnvelope builds an error envelope without consulting the domain error
// mapping (used for transport-level failures).
func errorEnvelope(code, message string) errorBody {
	b := errorBody{}
	b.Error.Code = code
	b.Error.Message = message
	return b
}
