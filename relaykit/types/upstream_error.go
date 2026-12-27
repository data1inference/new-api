package types

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/MoeForge/moego/regexp"
)

const (
	ErrorCodeUpstream ErrorCode = "upstream_error"

	upstreamUnavailableMessage = "The model is temporarily unavailable, try again later"
	upstreamBusyMessage        = "The model is overloaded, try again later"
	upstreamRejectedMessage    = "The request was rejected by the model"
)

// upstreamAccountPattern matches errors about the gateway's own account.
var upstreamAccountPattern = regexp.MustCompile(`(?i)\b(balance|billing|recharge|top[- ]?up|credits?|payment|arrears|api[ _-]?key)\b|insufficient[_ ](balance|quota|funds?|user_quota)`)

// requestErrorPattern matches the types and codes of errors about the request.
var requestErrorPattern = regexp.MustCompile(`invalid_request|invalid_prompt|context_length|content_policy|content_filter`)

// ErrOptionFromUpstream marks an error whose text the upstream wrote.
func ErrOptionFromUpstream() NewAPIErrorOptions {
	return func(e *NewAPIError) { e.fromUpstream = true }
}

// ForClient returns the error to show to the client. The upstream's own text is
// kept only when it explains what is wrong with the client's request. Any other
// upstream error concerns the gateway's account or the upstream service, and
// can name the upstream or its balance, so a neutral error replaces it. Errors
// the gateway wrote itself are returned unchanged.
func (e *NewAPIError) ForClient(upstreamURLs ...string) *NewAPIError {
	if e == nil || !e.fromUpstream {
		return e
	}
	kind := string(e.errorCode)
	switch relayError := e.RelayError.(type) {
	case OpenAIError:
		kind = fmt.Sprintf("%s %v %s", relayError.Type, relayError.Code, relayError.Param)
	case ClaudeError:
		kind = relayError.Type
	}
	status, message := UpstreamErrorForClient(e.StatusCode, kind, e.Error(), upstreamURLs...)
	if message == "" {
		if status == e.StatusCode {
			return e
		}
		kept := *e
		kept.StatusCode = status
		return &kept
	}
	return NewErrorWithStatusCode(errors.New(message), ErrorCodeUpstream, status, func(replaced *NewAPIError) {
		replaced.skipRetry, replaced.recordErrorLog = e.skipRetry, e.recordErrorLog
	})
}

// UpstreamErrorForClient returns the status and the message that replace an
// upstream error for the client, or an empty message when its own text is safe
// and useful. kind is the error's type and code; status is below 400 when the
// error arrived in a successful response.
func UpstreamErrorForClient(status int, kind, message string, upstreamURLs ...string) (int, string) {
	if status < http.StatusBadRequest {
		status = http.StatusBadGateway
		if requestErrorPattern.MatchString(kind) {
			status = http.StatusBadRequest
		}
	}
	text := kind + " " + message
	switch status {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
		switch {
		case upstreamAccountPattern.MatchString(text):
			return http.StatusBadGateway, upstreamUnavailableMessage
		case namesUpstream(text, upstreamURLs), strings.TrimSpace(message) == "":
			return status, upstreamRejectedMessage
		}
		return status, ""
	case http.StatusTooManyRequests:
		return status, upstreamBusyMessage
	}
	if status < http.StatusInternalServerError {
		// The gateway's credentials or model mapping were refused, not the
		// client's.
		status = http.StatusBadGateway
	}
	return status, upstreamUnavailableMessage
}

// namesUpstream reports whether text contains the name in the domain of an
// upstream address: "vendor" for https://api.vendor.example.
func namesUpstream(text string, upstreamURLs []string) bool {
	text = strings.ToLower(text)
	for _, address := range upstreamURLs {
		if !strings.Contains(address, "://") {
			address = "//" + address
		}
		parsed, err := url.Parse(strings.TrimSpace(address))
		if err != nil || net.ParseIP(parsed.Hostname()) != nil {
			continue
		}
		labels := strings.Split(strings.TrimSuffix(strings.ToLower(parsed.Hostname()), "."), ".")
		if len(labels) < 2 {
			continue
		}
		if name := labels[len(labels)-2]; len(name) > 3 && strings.Contains(text, name) {
			return true
		}
	}
	return false
}
