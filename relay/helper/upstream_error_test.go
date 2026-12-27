package helper

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestClientStreamEventReplacesUpstreamErrorText(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	for name, data := range map[string]string{
		"chat":              `{"error":{"message":"VendorName balance","type":"vendorname_error","code":"no_money","vendorname":1}}`,
		"text":              `{"error":"VendorName balance"}`,
		"responses failed":  `{"type":"response.failed","response":{"id":"r1","error":{"code":"server_error","message":"VendorName down"}}}`,
		"responses error":   `{"type":"error","code":"server_error","message":"VendorName down","sequence_number":3}`,
		"typed error event": `{"type":"error","error":{"type":"overloaded_error","message":"VendorName down"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			got := ClientStreamEvent(c, data)
			assert.NotContains(t, got, "VendorName")
			assert.NotContains(t, got, "vendorname")
			assert.Contains(t, got, "temporarily unavailable")
		})
	}
	for _, data := range []string{
		`{"choices":[{"delta":{"content":"{\"error\":{\"message\":\"VendorName\"}}"}}]}`,
		`{"type":"response.completed","response":{"id":"r1","error":null}}`,
		`{"error":{"message":"max_tokens is too large","type":"invalid_request_error"}}`,
		`[DONE] error`,
	} {
		assert.Equal(t, data, ClientStreamEvent(c, data))
	}
}
