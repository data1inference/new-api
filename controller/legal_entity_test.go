package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/model"

	"github.com/stretchr/testify/assert"
)

func TestRegistryWarning(t *testing.T) {
	status, body := http.StatusOK, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	original := taxRegistryURL
	taxRegistryURL = server.URL
	defer func() { taxRegistryURL = original }()

	entity := &model.LegalEntity{TaxId: "100582333", LegalAddress: model.LegalEntityAddress{Country: "BY"}}
	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"active":       {http.StatusOK, `{"row":{"vnaimp":"A","ckodsost":"1"}}`, ""},
		"liquidating":  {http.StatusOK, `{"row":{"vnaimp":"A","ckodsost":"2"}}`, "inactive"},
		"not listed":   {http.StatusBadRequest, "", "not_found"},
		"rate limited": {http.StatusTooManyRequests, "", ""},
		"broken reply": {http.StatusOK, "<html>", ""},
	} {
		status, body = tc.status, tc.body
		assert.Equal(t, tc.want, registryWarning(context.Background(), entity), name)
	}

	status = http.StatusBadRequest
	entity.LegalAddress.Country = "RU"
	assert.Empty(t, registryWarning(context.Background(), entity), "foreign numbers are not looked up")
}
