package helper

import (
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

// ClientStreamEvent returns the JSON of a stream event the upstream wrote, with
// the text of an error in it replaced as types.UpstreamErrorForClient decides.
// The error is the event itself, its error member or that of its response.
func ClientStreamEvent(c *gin.Context, data string) string {
	if !strings.Contains(data, "error") || !ojson.Valid(data) {
		return data
	}
	path := ""
	for _, candidate := range []string{"error", "response.error"} {
		if value := ojson.Get(data, candidate); value.IsObject() || value.Type == ojson.String && value.String() != "" {
			path = candidate
			break
		}
	}
	root := ojson.Get(data, "type").String()
	if path == "" && root != "error" && root != "response.error" {
		return data
	}
	member := func(name string) string {
		if path == "" {
			return name
		}
		return path + "." + name
	}
	message := ojson.Get(data, member("message")).String()
	if value := ojson.Get(data, path); path != "" && !value.IsObject() {
		message = value.String()
	}
	kind := strings.TrimSpace(ojson.Get(data, member("code")).String())
	if path != "" {
		kind += " " + ojson.Get(data, member("type")).String()
	}
	_, replacement := types.UpstreamErrorForClient(0, kind, message, common.UpstreamAddresses(c)...)
	if replacement == "" {
		return data
	}
	if path == "" {
		// The Responses error event keeps its members at the top level.
		event := gin.H{"type": root, "code": "server_error", "message": replacement, "param": nil}
		if sequence := ojson.Get(data, "sequence_number"); sequence.Exists() {
			event["sequence_number"] = sequence.Int()
		}
		encoded, err := common.Marshal(event)
		if err != nil {
			return ""
		}
		return string(encoded)
	}
	// The whole object is replaced: other members can hold upstream details.
	object := gin.H{"code": "server_error", "message": replacement}
	if path == "error" {
		object["type"] = "server_error"
	}
	patched, err := ojson.Set(data, path, object)
	if err != nil {
		return ""
	}
	return patched
}
