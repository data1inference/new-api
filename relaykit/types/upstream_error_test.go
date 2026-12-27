package types

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestForClientHidesUpstreamAccountAndServiceErrors(t *testing.T) {
	const address = "https://api.vendorname.example"
	for _, tc := range []struct {
		name    string
		status  int
		err     OpenAIError
		client  int
		visible bool
	}{
		{"request error keeps its text", 400, OpenAIError{Message: "max_tokens is too large", Type: "invalid_request_error"}, 400, true},
		{"context length keeps its text", 400, OpenAIError{Message: "maximum context length is 128000 tokens", Code: "context_length_exceeded"}, 400, true},
		{"request error naming the upstream", 400, OpenAIError{Message: "see VendorName docs", Type: "invalid_request_error"}, 400, false},
		{"upstream named by the type", 400, OpenAIError{Message: "bad value", Type: "vendorname_error"}, 400, false},
		{"balance reported as 400", 400, OpenAIError{Message: "Account balance is not enough"}, 502, false},
		{"rejected credentials", 401, OpenAIError{Message: "Incorrect API key provided: sk-1"}, 502, false},
		{"payment required", 402, OpenAIError{Message: "pay"}, 502, false},
		{"unknown model", 404, OpenAIError{Message: "no such model"}, 502, false},
		{"rate limit", 429, OpenAIError{Message: "organization org-1 limit"}, 429, false},
		{"outage", 503, OpenAIError{Message: "no channel"}, 503, false},
		{"request error in a 200 reply", 200, OpenAIError{Message: "bad image", Type: "invalid_request_error"}, 400, false},
		{"failure in a 200 reply", 200, OpenAIError{Message: "oops", Type: "server_error"}, 502, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := WithOpenAIError(tc.err, tc.status, ErrOptionFromUpstream(), ErrOptionWithSkipRetry())
			got := original.ForClient(address)
			if tc.name == "request error in a 200 reply" {
				assert.Contains(t, got.Error(), "bad image")
				assert.Equal(t, tc.client, got.StatusCode)
				return
			}
			assert.Equal(t, tc.client, got.StatusCode)
			assert.Equal(t, tc.visible, got == original)
			if !tc.visible {
				assert.Equal(t, ErrorCodeUpstream, got.GetErrorCode())
				assert.NotContains(t, got.ToOpenAIError().Message+got.ToClaudeError().Message, tc.err.Message)
				assert.True(t, IsSkipRetryError(got))
			}
		})
	}
	own := NewErrorWithStatusCode(errors.New("insufficient balance, top up"), ErrorCodeInsufficientUserQuota, http.StatusForbidden)
	assert.Same(t, own, own.ForClient(address), "the gateway's own errors are never replaced")
	assert.Nil(t, (*NewAPIError)(nil).ForClient())
}
