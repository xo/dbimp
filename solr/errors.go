package solr

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/xo/dbimp"
)

// Error is an error that Solr reported. A statement that fails answers HTTP
// 200 with the tuple EOF that holds EXCEPTION, before any row or after some
// (measured). A wrong password is HTTP 401, a request that the role does not
// allow is HTTP 403, and a statement that the SQL layer cannot plan can be
// HTTP 500, each with a page of HTML (measured).
type Error struct {
	// HTTPStatus is the status code of the response. It is 200 for an
	// exception that came in the body.
	HTTPStatus int
	// Message is EXCEPTION, or the title of the page of HTML, or the status
	// text of the response when it has neither.
	Message string

	status *dbimp.StatusError
}

// Error satisfies the error interface.
func (err *Error) Error() string {
	s := "solr: "
	if err.HTTPStatus != http.StatusOK {
		s += strconv.Itoa(err.HTTPStatus) + ": "
	}
	return s + err.Message
}

// ErrVerbose returns the error as psql writes it for \errverbose: the code and
// the message on the first line, and then each field that the server sent, one
// on each line with its name in upper case. A caller that does not import this
// module reads it through an interface of its own (D231).
func (err *Error) ErrVerbose(_ string) string {
	return dbimp.Verbose("", err.Message, "",
		"HTTP STATUS", err.HTTPStatus)
}

// Unwrap returns the *dbimp.StatusError of the response, or nil for an
// exception of the body.
func (err *Error) Unwrap() error {
	if err.status == nil {
		return nil
	}
	return err.status
}

// ErrCut is the error of an answer that ends before its tuple EOF. The
// server ends an answer so when the connection breaks, and after some rows it
// comes wrapped with dbimp.ErrIncomplete (D107 and D166).
const ErrCut dbimp.Error = "the answer was cut short"

// Is reports whether err matches target. It matches dbimp.ErrAuthentication
// when the status is HTTP 401, which is a wrong password (recorded: "a wrong password"). Every other refusal does not match, such as HTTP 403 for a missing
// permission (D197).
func (err *Error) Is(target error) bool {
	return target == dbimp.ErrAuthentication && err.authRefused()
}

// AuthenticationRefused reports whether the server refused the credential. It
// returns what Is reports for dbimp.ErrAuthentication, and a caller that does
// not import this module reads it through an interface of its own (D227).
func (err *Error) AuthenticationRefused() bool {
	return err.Is(dbimp.ErrAuthentication)
}

// authRefused reports whether the status is HTTP 401.
func (err *Error) authRefused() bool {
	return err.HTTPStatus == http.StatusUnauthorized
}

// checkStatus returns nil if the status of res is 2xx. Otherwise it closes
// the body, and returns an *Error with what the body says.
func checkStatus(res *http.Response) error {
	err := dbimp.CheckStatus(res)
	serr, ok := errors.AsType[*dbimp.StatusError](err)
	if !ok {
		return err
	}
	return newError(serr)
}

// title matches the title of the page of HTML that the server of Solr
// answers an error with, such as "Error 401 require authentication".
var title = regexp.MustCompile(`(?is)<title>\s*(?:Error\s+\d+\s*)?(.*?)\s*</title>`)

// refusal is the body of JSON that the update handler answers a write with
// when it refuses it, such as HTTP 400 for a value that the field cannot read
// and HTTP 409 for a version that does not match. Jetty answers a request for
// a path that no collection serves, such as 10.0.0 for POST to a collection
// that does not exist, with the member message (measured).
type refusal struct {
	Error struct {
		Msg string `json:"msg"`
	} `json:"error"`
	Message string `json:"message"`
}

// newError returns the *Error of a response whose status is not 2xx. The
// body of the SQL handler is a page of HTML, and the title of the page holds
// the message. The body of the update handler is JSON, and its member msg
// holds the message (measured).
func newError(serr *dbimp.StatusError) *Error {
	e := &Error{HTTPStatus: serr.Code, status: serr, Message: http.StatusText(serr.Code)}
	text := strings.TrimSpace(serr.Body)
	var r refusal
	if strings.HasPrefix(text, "{") && json.Unmarshal([]byte(text), &r, jsontext.AllowDuplicateNames(true)) == nil && (r.Error.Msg != "" || r.Message != "") {
		e.Message = cmp.Or(r.Error.Msg, r.Message)
	} else if m := title.FindStringSubmatch(text); m != nil {
		if msg := strings.TrimSpace(html.UnescapeString(m[1])); msg != "" {
			e.Message = msg
		}
	} else if text != "" && !strings.HasPrefix(text, "<") {
		e.Message = text
	}
	return e
}
