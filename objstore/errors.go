package objstore

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

// HTTPError describes a non-success HTTP response from the SDK or object storage.
type HTTPError struct {
	Op     string
	URL    string
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	msg := fmt.Sprintf("objstore %s: %s returned status %d", e.Op, e.URL, e.Status)
	if e.Body != "" {
		msg += ": " + e.Body
	}
	return msg
}

func readBodySnippet(r io.Reader, max int) string {
	b, err := io.ReadAll(io.LimitReader(r, int64(max+1)))
	if err != nil || len(b) == 0 {
		return ""
	}
	s := string(b)
	if len(s) > max {
		s = s[:max] + "…"
	}
	return strings.TrimSpace(s)
}

func httpErrorFromResponse(op, url string, resp *http.Response) *HTTPError {
	e := &HTTPError{Op: op, URL: url, Status: resp.StatusCode}
	if resp.Body != nil {
		e.Body = readBodySnippet(resp.Body, 512)
		_ = resp.Body.Close()
	}
	return e
}
