package pluginkit

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetainTaskData(t *testing.T) {
	source := func(value, protocol, exports string) string {
		return strings.Replace(protocolPluginSource("acme", `["model"]`, protocol, exports), "apiVersion: 1,", "apiVersion: 1, retainTaskData: "+value+",", 1)
	}
	plugin, err := CompilePlugin(source("false", `["openai_video"]`, videoProtocolExport), Options{})
	require.NoError(t, err)
	require.NotNil(t, plugin.Meta.RetainTaskData)
	assert.False(t, *plugin.Meta.RetainTaskData)

	_, err = CompilePlugin(source(`"no"`, `["openai_video"]`, videoProtocolExport), Options{})
	require.ErrorContains(t, err, "retainTaskData must be a boolean")

	_, err = CompilePlugin(source("false", `["openai_image"]`, `export const protocols = {openai_image: {decodeRequest() {}, render() {}}};`), Options{})
	require.ErrorContains(t, err, "cannot be combined with openai_image")
}
