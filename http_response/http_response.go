package httpresponse

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"

	httperror "github.com/cyrus-wg/gx/http_error"
	"github.com/cyrus-wg/gx/logger"
)

const (
	contentTypeKey  = "Content-Type"
	applicationJSON = "application/json; charset=utf-8"
	textPlain       = "text/plain; charset=utf-8"
)

// jsonBufferPool recycles the *bytes.Buffer used to serialise JSON responses.
// Reusing buffers across requests avoids allocating (and garbage-collecting) a
// fresh backing array on every response, which measurably lowers allocations
// and GC pressure under load.
var jsonBufferPool = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

// encodeJSON serialises payload into a buffer obtained from jsonBufferPool and
// returns that buffer. The caller MUST call releaseJSONBuffer once it has
// finished reading the bytes, and MUST NOT retain the buffer (or the slice
// returned by Bytes()) after releasing it.
//
// json.Encoder is used instead of json.Marshal because Marshal copies its
// internal pooled buffer into a brand-new []byte on every call; Encoder writes
// straight into our reusable buffer, eliminating that per-response allocation
// and copy.
func encodeJSON(payload any) (*bytes.Buffer, error) {
	buf := jsonBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	if err := json.NewEncoder(buf).Encode(payload); err != nil {
		releaseJSONBuffer(buf)
		return nil, err
	}
	return buf, nil
}

// releaseJSONBuffer returns a buffer to jsonBufferPool for reuse.
func releaseJSONBuffer(buf *bytes.Buffer) {
	jsonBufferPool.Put(buf)
}

// SendJSONResponse writes payload as JSON with HTTP 200.
// See SendJSONResponseWithStatus for the meaning of logResponse.
func SendJSONResponse(ctx context.Context, w http.ResponseWriter, payload any, logResponse ...bool) {
	SendJSONResponseWithStatus(ctx, w, 200, payload, logResponse...)
}

// SendJSONResponseWithStatus marshals payload to JSON and writes it with the
// given status code. A nil payload is serialised as an empty JSON object {}.
//
// If marshaling fails, a 500 response is sent instead — nothing is partially
// written because the payload is marshaled to a buffer first.
//
// logResponse controls whether the serialised JSON is logged (default
// true). Set it to false for responses containing sensitive data such as
// tokens, credentials, or PII.
func SendJSONResponseWithStatus(ctx context.Context, w http.ResponseWriter, statusCode int, payload any, logResponse ...bool) {
	if payload == nil {
		payload = struct{}{}
	}

	shouldLog := len(logResponse) == 0 || logResponse[0]

	buf, err := encodeJSON(payload)
	if err != nil {
		logger.Errorw(ctx, "Failed to marshal JSON response", "marshal_error", err)

		w.Header().Set(contentTypeKey, applicationJSON)
		w.WriteHeader(http.StatusInternalServerError)
		writeLine(w, []byte(`{"http_status_code":500,"message":"Failed to encode response"}`))
		return
	}
	defer releaseJSONBuffer(buf)

	if shouldLog {
		logger.Infow(ctx, "Sending JSON response", "http_status_code", statusCode, "response_json", buf.String())
	} else {
		logger.Infow(ctx, "Sending JSON response", "http_status_code", statusCode, "response_json", "<omitted>")
	}

	w.Header().Set(contentTypeKey, applicationJSON)
	w.WriteHeader(statusCode)
	w.Write(buf.Bytes())
}

// SendErrorJSONResponse converts err to an *HTTPError (if not already one) and
// writes the JSON error response. Non-HTTPError errors become 500.
//
// ExtraInfo is included or omitted based on httperror.SetWithExtraInfo. A
// shallow copy of the HTTPError is serialised so the caller's object is never
// mutated.
func SendErrorJSONResponse(ctx context.Context, w http.ResponseWriter, err error) {
	extraInfoEnabled := httperror.IsWithExtraInfoEnabled()
	httpErr, converted := httperror.ConvertToHTTPError(err)
	if converted {
		logger.Errorw(ctx, "Error response", "extra_info_enabled", extraInfoEnabled, "http_error", httpErr, "original_error", err)
	} else {
		logger.Infow(ctx, "Error response", "extra_info_enabled", extraInfoEnabled, "http_error", httpErr)
	}

	// Build a shallow copy to avoid mutating the caller's error object.
	errToSend := *httpErr
	if !extraInfoEnabled {
		errToSend.ExtraInfo = nil
	}

	buf, marshalErr := encodeJSON(&errToSend)
	if marshalErr != nil {
		logger.Errorw(ctx, "Failed to marshal error response", "marshal_error", marshalErr, "http_error", httpErr)
		w.Header().Set(contentTypeKey, applicationJSON)
		w.WriteHeader(http.StatusInternalServerError)
		writeLine(w, []byte(`{"http_status_code":500,"message":"Internal Server Error: failed to marshal error response"}`))
		return
	}
	defer releaseJSONBuffer(buf)

	logger.Infow(ctx, "Sending error response", "http_status_code", errToSend.HTTPStatusCode, "response_json", buf.String())

	w.Header().Set(contentTypeKey, applicationJSON)
	w.WriteHeader(errToSend.HTTPStatusCode)
	w.Write(buf.Bytes())
}

// SendPlainTextResponse writes a plain-text response with HTTP 200.
// See SendPlainTextResponseWithStatus for the meaning of logResponse.
func SendPlainTextResponse(ctx context.Context, w http.ResponseWriter, message string, logResponse ...bool) {
	SendPlainTextResponseWithStatus(ctx, w, 200, message, logResponse...)
}

// SendPlainTextResponseWithStatus writes a plain-text response with the given
// status code.
//
// logResponse controls whether the response text is logged (default true). Set
// it to false for responses containing sensitive data such as tokens,
// credentials, or PII.
func SendPlainTextResponseWithStatus(ctx context.Context, w http.ResponseWriter, statusCode int, message string, logResponse ...bool) {
	shouldLog := len(logResponse) == 0 || logResponse[0]

	if shouldLog {
		logger.Infow(ctx, "Sending plain-text response", "http_status_code", statusCode, "response_text", message)
	} else {
		logger.Infow(ctx, "Sending plain-text response", "http_status_code", statusCode, "response_text", "<omitted>")
	}

	w.Header().Set(contentTypeKey, textPlain)
	w.WriteHeader(statusCode)
	writeLine(w, []byte(message))
}

// SendNoContent writes a 204 No Content response with no body.
func SendNoContent(w http.ResponseWriter) {
	w.WriteHeader(204)
}

// writeLine writes data followed by a trailing newline. Write errors are
// ignored because the header/status has already been committed and there is no
// meaningful recovery for a broken connection here.
func writeLine(w http.ResponseWriter, data []byte) {
	w.Write(data)
	w.Write([]byte("\n"))
}
