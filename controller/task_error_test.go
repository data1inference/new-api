package controller

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// The raw body of an upstream error reply must not reach the client: it can
// name the upstream or tell the state of the gateway's account.
func TestRespondTaskErrorHidesUpstreamText(t *testing.T) {
	const account = `{"code":402,"msg":"Vendorix balance insufficient, top up at https://vendorix.example/billing"}`
	upstream := func(status int, body string) *taskdto.TaskError {
		return service.TaskErrorWrapper(errors.New(body), "fail_to_fetch_task", status)
	}
	tests := []struct {
		name       string
		err        *taskdto.TaskError
		wantStatus int
		wantText   string
	}{
		{"account state", upstream(http.StatusPaymentRequired, account), http.StatusBadGateway, "temporarily unavailable"},
		{"account state as 400", upstream(http.StatusBadRequest, account), http.StatusBadGateway, "temporarily unavailable"},
		{"rejected key", upstream(http.StatusUnauthorized, account), http.StatusBadGateway, "temporarily unavailable"},
		{"server error", upstream(http.StatusInternalServerError, account), http.StatusInternalServerError, "temporarily unavailable"},
		{"not JSON", upstream(http.StatusBadGateway, "<html>vendorix</html>"), http.StatusBadGateway, "temporarily unavailable"},
		{"names the upstream", upstream(http.StatusBadRequest, `{"message":"see vendorix docs"}`), http.StatusBadRequest, "rejected by the model"},
		{"400 without a message", upstream(http.StatusBadRequest, "vendorix says no"), http.StatusBadRequest, "rejected by the model"},
		{"about the request", upstream(http.StatusBadRequest, `{"code":400,"msg":"duration is out of range"}`), http.StatusBadRequest, "duration is out of range"},
		{"written by the gateway", service.TaskErrorWrapperLocal(errors.New("channel is missing"), "get_channel_failed", http.StatusServiceUnavailable), http.StatusServiceUnavailable, "channel is missing"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
			c.Set(string(constant.ContextKeyChannelBaseUrl), "https://api.vendorix.example")
			respondTaskError(c, test.err)
			assert.Equal(t, test.wantStatus, recorder.Code)
			assert.Contains(t, recorder.Body.String(), test.wantText)
			assert.NotContains(t, recorder.Body.String(), "endorix")
		})
	}
}

func TestTaskMediaHeadersDropUpstreamFileName(t *testing.T) {
	header := http.Header{}
	copyTaskMediaResponseHeaders(header, http.Header{
		"Content-Type":        {"video/mp4"},
		"Content-Disposition": {`attachment; filename="vendorix.mp4"`},
		"X-Vendorix":          {"1"},
	})
	assert.Equal(t, http.Header{"Content-Type": {"video/mp4"}, "Content-Disposition": {"attachment"}}, header)
}
