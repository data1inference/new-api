package controller

import (
	"net/http"
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelFactsDatabaseMatrix(t *testing.T) {
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			if dialect.env != "" && os.Getenv(dialect.env) == "" {
				t.Skip("set " + dialect.env + " to run this database")
			}
			db := modelManagementDB(t, dialect.kind, os.Getenv(dialect.env))

			// A record from before the column existed survives the upgrade.
			require.NoError(t, db.Migrator().DropColumn(&model.Model{}, "facts"))
			require.NoError(t, db.Exec("INSERT INTO models (model_name, description, status, sync_official, name_rule) VALUES ('facts-model', 'Old', 1, 1, 0)").Error)
			require.NoError(t, db.AutoMigrate(&model.Model{}))
			require.NoError(t, db.AutoMigrate(&model.Model{}))
			var stored model.Model
			require.NoError(t, db.Where("model_name = ?", "facts-model").First(&stored).Error)
			assert.Equal(t, "Old", stored.Description)
			assert.Nil(t, stored.Facts)

			save := func(facts any) bool {
				body := map[string]any{"id": stored.Id, "model_name": "facts-model", "description": "New", "status": 1, "sync_official": 1}
				if facts != nil {
					body["facts"] = facts
				}
				var response struct{ Success bool }
				modelManagementRequest(t, UpdateModelMeta, http.MethodPut, "/api/models/", body, &response)
				return response.Success
			}
			facts := func() *model.ModelFacts {
				var current model.Model
				require.NoError(t, db.First(&current, stored.Id).Error)
				return current.Facts
			}

			full := &model.ModelFacts{
				ContextLength: 1048576, MaxOutputTokens: 131072, ParameterCount: 2_800_000_000_000,
				KnowledgeCutoff: "2026-04", ReleaseDate: "2026-07-16",
				InputModalities: []string{"text", "image"}, OutputModalities: []string{"text"},
			}
			require.True(t, save(full))
			assert.Equal(t, full, facts())

			// A client that omits the facts keeps them; invalid facts change nothing.
			require.True(t, save(nil))
			for _, invalid := range []map[string]any{
				{"context_length": -1},
				{"parameter_count": int64(maxFactCountForTest) + 1},
				{"release_date": "July 2026"},
				{"knowledge_cutoff": "2026-13"},
				{"input_modalities": []string{"smell"}},
				{"output_modalities": []string{"text", "text"}},
			} {
				assert.False(t, save(invalid), "%v", invalid)
			}
			assert.Equal(t, full, facts())

			// The catalog receives the facts beside the other model fields.
			require.NoError(t, db.Create(&model.Channel{Id: 1, Name: "c", Key: "k", Status: 1, Group: "default", Models: "facts-model"}).Error)
			require.NoError(t, db.Create(&model.Ability{Group: "default", Model: "facts-model", ChannelId: 1, Enabled: true}).Error)
			model.RefreshPricing()
			var listed map[string]any
			for _, pricing := range model.GetPricing() {
				if pricing.ModelName == "facts-model" {
					encoded, err := common.Marshal(pricing)
					require.NoError(t, err)
					require.NoError(t, common.Unmarshal(encoded, &listed))
				}
			}
			require.NotNil(t, listed)
			assert.EqualValues(t, 1048576, listed["context_length"])
			assert.Equal(t, "2026-07-16", listed["release_date"])
			assert.Equal(t, []any{"text", "image"}, listed["input_modalities"])

			require.True(t, save(map[string]any{}))
			assert.Equal(t, &model.ModelFacts{}, facts())

			// New records store the facts, or nothing.
			var response struct{ Success bool }
			modelManagementRequest(t, CreateModelMeta, http.MethodPost, "/api/models/", map[string]any{"model_name": "facts-new", "status": 1, "facts": full}, &response)
			require.True(t, response.Success)
			modelManagementRequest(t, CreateModelMeta, http.MethodPost, "/api/models/", map[string]any{"model_name": "facts-none", "status": 1}, &response)
			require.True(t, response.Success)
			var created model.Model
			require.NoError(t, db.Where("model_name = ?", "facts-new").First(&created).Error)
			assert.Equal(t, full, created.Facts)
		})
	}
}

const maxFactCountForTest = 1_000_000_000_000_000
