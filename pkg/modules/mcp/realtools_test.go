// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package mcp

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"code.vikunja.io/api/pkg/config"
	apiv2 "code.vikunja.io/api/pkg/routes/api/v2"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func realTools(t *testing.T) map[string]*tool {
	t.Helper()
	config.InitDefaultConfig()
	e := echo.New()
	api := apiv2.NewAPI(e, e.Group(apiv2.GroupPrefix))
	apiv2.RegisterAll(api)
	index, _, err := buildTools(api.OpenAPI(), apiv2.GroupPrefix)
	require.NoError(t, err)
	return index
}

func schemaSize(t *testing.T, s *jsonschema.Schema) int {
	t.Helper()
	raw, err := json.Marshal(s)
	require.NoError(t, err)
	return len(raw)
}

func walkSchema(s *jsonschema.Schema, path string, visit func(path string, s *jsonschema.Schema)) {
	if s == nil {
		return
	}
	visit(path, s)
	for name, p := range s.Properties {
		walkSchema(p, path+"."+name, visit)
	}
	walkSchema(s.Items, path+"[]", visit)
	if s.AdditionalProperties != nil {
		walkSchema(s.AdditionalProperties, path+"{}", visit)
	}
	for _, list := range [][]*jsonschema.Schema{s.AnyOf, s.OneOf, s.AllOf} {
		for _, v := range list {
			walkSchema(v, path, visit)
		}
	}
}

// Largest real schema is ~4.5 KB; before read-only stripping it was 125 KB.
const maxInputSchemaBytes = 7000

func TestRealTools_InputSchemasHaveNoReadOnlyProperties(t *testing.T) {
	for name, tl := range realTools(t) {
		walkSchema(tl.spec.schema, name, func(path string, s *jsonschema.Schema) {
			if s.ReadOnly {
				t.Errorf("%s is read-only", path)
			}
		})
	}
}

func TestRealTools_InputSchemaSizeBudget(t *testing.T) {
	for name, tl := range realTools(t) {
		if size := schemaSize(t, tl.spec.schema); size > maxInputSchemaBytes {
			t.Errorf("%s input schema is %d bytes, budget %d", name, size, maxInputSchemaBytes)
		}
	}
}

func TestRealTools_ReferenceIDsSurvive(t *testing.T) {
	tools := realTools(t)
	labels := tools["task_labels_bulk_replace"].spec.schema.Properties["labels"]
	require.NotNil(t, labels)
	require.NotNil(t, labels.Items)
	assert.Contains(t, labels.Items.Properties, "id")
	assignees := tools["task_assignees_bulk"].spec.schema.Properties["assignees"]
	require.NotNil(t, assignees)
	require.NotNil(t, assignees.Items)
	assert.Contains(t, assignees.Items.Properties, "id")
}

func TestRealTools_BulkTaskAssigneesAreIDOnly(t *testing.T) {
	tools := realTools(t)
	create := tools["tasks_bulk_create"].spec.schema.Properties["tasks"]
	require.NotNil(t, create)
	require.NotNil(t, create.Items)
	assert.NotContains(t, create.Items.Properties, "id")
	assert.NotContains(t, create.Items.Properties, "labels")
	update := tools["tasks_bulk_update"].spec.schema.Properties["values"]
	require.NotNil(t, update)
	for name, assignees := range map[string]*jsonschema.Schema{
		"tasks_bulk_create": create.Items.Properties["assignees"],
		"tasks_bulk_update": update.Properties["assignees"],
	} {
		require.NotNil(t, assignees, name)
		require.NotNil(t, assignees.Items, name)
		assert.Equal(t, []string{"id"}, slices.Collect(maps.Keys(assignees.Items.Properties)), name)
		assert.NotContains(t, assignees.Description, "Read-only", name)
	}
	assert.NotContains(t, update.Properties, "id")
	assert.NotContains(t, update.Properties, "labels")
}

func TestRealTools_UnwritableBucketID(t *testing.T) {
	tools := realTools(t)
	assert.NotContains(t, tools["tasks_update"].spec.schema.Properties, "bucket_id")
	assert.Contains(t, tools["tasks_update"].description, "task_bucket_update")
	assert.Contains(t, tools["tasks_create"].spec.schema.Properties, "bucket_id")
	assert.NotContains(t, tools["tasks_create"].description, "task_bucket_update")
	values := tools["tasks_bulk_update"].spec.schema.Properties["values"]
	require.NotNil(t, values)
	assert.NotContains(t, values.Properties, "bucket_id")
}

func TestRealTools_UnwritableHintOnlyWhenPassed(t *testing.T) {
	spec := realTools(t)["tasks_update"].spec
	_, err := decodeArgs(spec, json.RawMessage(`{"task":4,"bucket_id":1}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "task_bucket_update")
	_, err = decodeArgs(spec, json.RawMessage(`{"task":4,"bogus":1}`))
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "task_bucket_update")
}
