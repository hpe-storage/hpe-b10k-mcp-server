/*
 * Copyright (c) 2026, Hewlett Packard Enterprise Development LP.
 *
 * Permission is hereby granted, free of charge, to any person obtaining a copy
 * of this software and associated documentation files (the “Software”), to
 * deal in the Software without restriction, including without limitation the
 * rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
 * sell copies of the Software, and to permit persons to whom the Software is
 * furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in
 * all copies or substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED “AS IS”, WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 * IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 * FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 * LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
 * FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */

package openapi

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// buildDoc creates a minimal OpenAPI document for testing.
// pathSchemaRef is the $ref for the 200 response schema.
// schemas is a map of schema name → schema object added to components/schemas.
func buildDoc(t *testing.T, path string, pathSchemaRef string, schemas map[string]interface{}) []byte {
	t.Helper()
	doc := map[string]interface{}{
		"paths": map[string]interface{}{
			path: map[string]interface{}{
				"get": map[string]interface{}{
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": pathSchemaRef,
									},
								},
							},
						},
					},
				},
			},
		},
		"components": map[string]interface{}{
			"schemas": schemas,
		},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("failed to marshal test doc: %v", err)
	}
	return b
}

func TestDescribeResource_UnknownResource(t *testing.T) {
	_, err := DescribeResource([]byte(`{}`), "notaresource")
	if err == nil {
		t.Fatal("expected error for unknown resource")
	}
	// Error must not echo the invalid resource name (prevent injection).
	if strings.Contains(err.Error(), "notaresource") {
		t.Errorf("error message should not echo resource name, got: %v", err)
	}
}

func TestDescribeResource_BasicCollection(t *testing.T) {
	schemas := map[string]interface{}{
		"VolumeCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"total": map[string]interface{}{"type": "integer"},
				"members": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"$ref": "#/components/schemas/VolumeDetails",
					},
				},
			},
		},
		"VolumeDetails": map[string]interface{}{
			"properties": map[string]interface{}{
				"id": map[string]interface{}{
					"type":        "integer",
					"description": "Unique volume identifier",
				},
				"name": map[string]interface{}{
					"type":        "string",
					"description": "Volume name",
				},
				"provisioningType": map[string]interface{}{
					"type":        "string",
					"description": "Provisioning type",
					"enum":        []interface{}{"FULL", "TPVV", "TDVV"},
				},
			},
		},
	}
	doc := buildDoc(t, "/api/v3/volumes", "#/components/schemas/VolumeCollection", schemas)

	fields, err := DescribeResource(doc, "volumes")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byName := make(map[string]FieldInfo)
	for _, f := range fields {
		byName[f.Name] = f
	}

	if f, ok := byName["id"]; !ok {
		t.Error("expected 'id' field")
	} else {
		if f.Type != "integer" {
			t.Errorf("id.Type = %q, want integer", f.Type)
		}
		if f.Description != "Unique volume identifier" {
			t.Errorf("id.Description = %q", f.Description)
		}
	}

	if f, ok := byName["provisioningType"]; !ok {
		t.Error("expected 'provisioningType' field")
	} else {
		if len(f.EnumValues) != 3 {
			t.Errorf("provisioningType enum count = %d, want 3", len(f.EnumValues))
		}
	}
}

func TestDescribeResource_AdditionalProperties(t *testing.T) {
	schemas := map[string]interface{}{
		"HostCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"additionalProperties": map[string]interface{}{
						"$ref": "#/components/schemas/HostDetails",
					},
				},
			},
		},
		"HostDetails": map[string]interface{}{
			"properties": map[string]interface{}{
				"name": map[string]interface{}{
					"type":        "string",
					"description": "Host name",
				},
			},
		},
	}
	doc := buildDoc(t, "/api/v3/hosts", "#/components/schemas/HostCollection", schemas)

	fields, err := DescribeResource(doc, "hosts")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) == 0 {
		t.Error("expected at least one field via additionalProperties")
	}
	found := false
	for _, f := range fields {
		if f.Name == "name" {
			found = true
		}
	}
	if !found {
		t.Error("expected 'name' field via additionalProperties")
	}
}

func TestDescribeResource_AllOfMerge(t *testing.T) {
	schemas := map[string]interface{}{
		"CPGCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"$ref": "#/components/schemas/CPGDetails",
					},
				},
			},
		},
		"CPGDetails": map[string]interface{}{
			"allOf": []interface{}{
				map[string]interface{}{
					"$ref": "#/components/schemas/CPGBase",
				},
				map[string]interface{}{
					"properties": map[string]interface{}{
						"extraField": map[string]interface{}{
							"type":        "string",
							"description": "Extra field from allOf",
						},
					},
				},
			},
		},
		"CPGBase": map[string]interface{}{
			"properties": map[string]interface{}{
				"name": map[string]interface{}{
					"type":        "string",
					"description": "CPG name",
				},
			},
		},
	}
	doc := buildDoc(t, "/api/v3/cpgs", "#/components/schemas/CPGCollection", schemas)

	fields, err := DescribeResource(doc, "cpgs")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byName := make(map[string]FieldInfo)
	for _, f := range fields {
		byName[f.Name] = f
	}

	if _, ok := byName["name"]; !ok {
		t.Error("expected 'name' field from allOf $ref base")
	}
	if _, ok := byName["extraField"]; !ok {
		t.Error("expected 'extraField' from allOf inline properties")
	}
}

func TestDescribeResource_AnyOfAnnotated(t *testing.T) {
	schemas := map[string]interface{}{
		"TaskCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"$ref": "#/components/schemas/TaskDetails",
					},
				},
			},
		},
		"TaskDetails": map[string]interface{}{
			"anyOf": []interface{}{
				map[string]interface{}{
					"properties": map[string]interface{}{
						"state": map[string]interface{}{
							"type":        "string",
							"description": "Task state",
						},
					},
				},
			},
		},
	}
	doc := buildDoc(t, "/api/v3/tasks", "#/components/schemas/TaskCollection", schemas)

	fields, err := DescribeResource(doc, "tasks")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// anyOf fields should still be returned but with "union(...)" type annotation.
	found := false
	for _, f := range fields {
		if f.Name == "state" {
			found = true
			if !strings.Contains(f.Type, "union") {
				t.Errorf("anyOf field should have union type annotation, got: %q", f.Type)
			}
		}
	}
	if !found {
		t.Error("expected 'state' field from anyOf")
	}
}

func TestDescribeResource_CycleGuard(t *testing.T) {
	// Schema that references itself — must not loop forever.
	schemas := map[string]interface{}{
		"NodeCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"$ref": "#/components/schemas/Node",
					},
				},
			},
		},
		"Node": map[string]interface{}{
			"properties": map[string]interface{}{
				"id": map[string]interface{}{
					"type": "integer",
				},
				"children": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"$ref": "#/components/schemas/Node", // self-reference
					},
				},
			},
		},
	}
	doc := buildDoc(t, "/api/v3/systems", "#/components/schemas/NodeCollection", schemas)

	// Must complete without hanging or panicking.
	fields, err := DescribeResource(doc, "systems")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	byName := make(map[string]FieldInfo)
	for _, f := range fields {
		byName[f.Name] = f
	}
	if _, ok := byName["id"]; !ok {
		t.Error("expected 'id' field")
	}
}

func TestDescribeResource_ResourceNameNormalization(t *testing.T) {
	schemas := map[string]interface{}{
		"VolumeCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"$ref": "#/components/schemas/VolumeDetails",
					},
				},
			},
		},
		"VolumeDetails": map[string]interface{}{
			"properties": map[string]interface{}{
				"id": map[string]interface{}{"type": "integer"},
			},
		},
	}
	doc := buildDoc(t, "/api/v3/volumes", "#/components/schemas/VolumeCollection", schemas)

	for _, name := range []string{"volumes", "VOLUMES", " volumes "} {
		fields, err := DescribeResource(doc, name)
		if err != nil {
			t.Errorf("DescribeResource(%q): unexpected error: %v", name, err)
			continue
		}
		if len(fields) == 0 {
			t.Errorf("DescribeResource(%q): expected fields, got none", name)
		}
	}
}

func TestDescribeResource_MissingPathInDoc(t *testing.T) {
	// Document has no paths at all.
	doc := []byte(`{"openapi":"3.0.0","components":{"schemas":{}}}`)
	_, err := DescribeResource(doc, "volumes")
	if err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestAllowedResourceNames_Sorted(t *testing.T) {
	names := AllowedResourceNames()
	if !slices.IsSorted(names) {
		t.Fatal("AllowedResourceNames should return names in sorted order")
	}
}

func TestUncoveredResources(t *testing.T) {
	// Build a doc with three paths: two already in allowedResources, one new.
	type pathEntry map[string]interface{}
	doc := map[string]interface{}{
		"paths": map[string]interface{}{
			"/api/v3/volumes": pathEntry{
				"get": map[string]interface{}{},
			},
			"/api/v3/volumecapacity": pathEntry{ // in additionalPaths — must be excluded
				"get": map[string]interface{}{},
			},
			"/api/v3/newresource": pathEntry{ // new, GET present — must be reported
				"get": map[string]interface{}{},
			},
			"/api/v3/writeonly": pathEntry{ // no GET — must be excluded
				"post": map[string]interface{}{},
			},
			"/api/v1/legacy": pathEntry{ // not /api/v3 — must be excluded
				"get": map[string]interface{}{},
			},
		},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("failed to marshal test doc: %v", err)
	}

	uncovered, err := UncoveredResources(b)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(uncovered) != 1 || uncovered[0] != "/api/v3/newresource" {
		t.Errorf("expected only [/api/v3/newresource], got %v", uncovered)
	}
}

func TestUncoveredResources_InvalidDoc(t *testing.T) {
	_, err := UncoveredResources([]byte(`not json`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestDescribeResource_FieldsSortedByName(t *testing.T) {
	schemas := map[string]interface{}{
		"VolumeCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"$ref": "#/components/schemas/VolumeDetails",
					},
				},
			},
		},
		"VolumeDetails": map[string]interface{}{
			"properties": map[string]interface{}{
				"zeta":  map[string]interface{}{"type": "string"},
				"alpha": map[string]interface{}{"type": "integer"},
			},
		},
	}
	doc := buildDoc(t, "/api/v3/volumes", "#/components/schemas/VolumeCollection", schemas)

	fields, err := DescribeResource(doc, "volumes")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) < 2 {
		t.Fatalf("expected at least two fields, got %d", len(fields))
	}
	if fields[0].Name != "alpha" || fields[1].Name != "zeta" {
		t.Fatalf("fields not sorted by name: got first two %q, %q", fields[0].Name, fields[1].Name)
	}
}

// buildTwoPathDoc creates a minimal OpenAPI document with two paths, each
// referencing their own item schema in components/schemas.
func buildTwoPathDoc(t *testing.T, schemas map[string]interface{}, pathRefs map[string]string) []byte {
	t.Helper()
	paths := make(map[string]interface{})
	for path, ref := range pathRefs {
		paths[path] = map[string]interface{}{
			"get": map[string]interface{}{
				"responses": map[string]interface{}{
					"200": map[string]interface{}{
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{"$ref": ref},
							},
						},
					},
				},
			},
		}
	}
	doc := map[string]interface{}{
		"paths":      paths,
		"components": map[string]interface{}{"schemas": schemas},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("failed to marshal test doc: %v", err)
	}
	return b
}

func TestDescribeResource_VolumesMergesCapacityFields(t *testing.T) {
	schemas := map[string]interface{}{
		"VolumeCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"additionalProperties": map[string]interface{}{
						"$ref": "#/components/schemas/Volume",
					},
				},
			},
		},
		"Volume": map[string]interface{}{
			"properties": map[string]interface{}{
				"name":    map[string]interface{}{"type": "string", "description": "Volume name"},
				"sizeMiB": map[string]interface{}{"type": "number", "description": "Volume size in MiB"},
			},
		},
		"VolumeCapacityCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"additionalProperties": map[string]interface{}{
						"$ref": "#/components/schemas/VolumeCapacity",
					},
				},
			},
		},
		"VolumeCapacity": map[string]interface{}{
			"properties": map[string]interface{}{
				"sizeMiB":     map[string]interface{}{"type": "number", "description": "Size (capacity schema)"},
				"usedSizeMiB": map[string]interface{}{"type": "number", "description": "Used size in MiB"},
			},
		},
	}
	doc := buildTwoPathDoc(t, schemas, map[string]string{
		"/api/v3/volumes":        "#/components/schemas/VolumeCollection",
		"/api/v3/volumecapacity": "#/components/schemas/VolumeCapacityCollection",
	})

	fields, err := DescribeResource(doc, "volumes")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fieldMap := make(map[string]FieldInfo)
	for _, f := range fields {
		fieldMap[f.Name] = f
	}

	// Capacity-only field must be present.
	if _, ok := fieldMap["usedSizeMiB"]; !ok {
		t.Error("expected usedSizeMiB from volumecapacity to be merged into volumes schema")
	}

	// Shared field: volumes description must take precedence.
	if f, ok := fieldMap["sizeMiB"]; !ok {
		t.Error("expected sizeMiB field")
	} else if f.Description != "Volume size in MiB" {
		t.Errorf("volumes sizeMiB description should take precedence, got %q", f.Description)
	}
}

func TestMergeFields_PrimaryTakesPrecedence(t *testing.T) {
	primary := []FieldInfo{
		{Name: "shared", Type: "string", Description: "primary desc"},
		{Name: "only-primary", Type: "integer"},
	}
	extra := []FieldInfo{
		{Name: "shared", Type: "number", Description: "extra desc"},
		{Name: "only-extra", Type: "boolean"},
	}

	result := mergeFields(primary, extra)

	fieldMap := make(map[string]FieldInfo)
	for _, f := range result {
		fieldMap[f.Name] = f
	}

	if len(result) != 3 {
		t.Errorf("expected 3 merged fields, got %d", len(result))
	}
	if fieldMap["shared"].Description != "primary desc" {
		t.Errorf("primary field should take precedence, got %q", fieldMap["shared"].Description)
	}
	if _, ok := fieldMap["only-extra"]; !ok {
		t.Error("expected only-extra from extra fields to be present")
	}
}

func TestMergeFields_NoDuplicates(t *testing.T) {
	primary := []FieldInfo{{Name: "a"}, {Name: "b"}}
	extra := []FieldInfo{{Name: "b"}, {Name: "c"}}
	result := mergeFields(primary, extra)
	if len(result) != 3 {
		t.Errorf("expected 3 fields after merge, got %d", len(result))
	}
	seen := make(map[string]int)
	for _, f := range result {
		seen[f.Name]++
	}
	for name, count := range seen {
		if count > 1 {
			t.Errorf("duplicate field %q in merged result", name)
		}
	}
}

func TestDedupeFields(t *testing.T) {
	fields := []FieldInfo{
		{Name: "a", Description: "first"},
		{Name: "b"},
		{Name: "a", Description: "second"},
		{Name: "c"},
	}
	result := dedupeFields(fields)
	if len(result) != 3 {
		t.Errorf("expected 3 fields after dedup, got %d", len(result))
	}
	fieldMap := make(map[string]FieldInfo)
	for _, f := range result {
		fieldMap[f.Name] = f
	}
	if fieldMap["a"].Description != "first" {
		t.Errorf("dedup should keep first occurrence, got description %q", fieldMap["a"].Description)
	}
}

func TestDescribeResource_NestedObjectSubfields(t *testing.T) {
	schemas := map[string]interface{}{
		"VolumeCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"additionalProperties": map[string]interface{}{
						"$ref": "#/components/schemas/Volume",
					},
				},
			},
		},
		"Volume": map[string]interface{}{
			"properties": map[string]interface{}{
				"name": map[string]interface{}{
					"type":        "string",
					"description": "Volume name",
				},
				"adminSpace": map[string]interface{}{
					"type":        "object",
					"description": "Admin space details",
					"properties": map[string]interface{}{
						"grownMiB": map[string]interface{}{
							"type":        "number",
							"description": "Grown space in MiB",
						},
						"usedMiB": map[string]interface{}{
							"type":        "number",
							"description": "Used space in MiB",
						},
					},
				},
			},
		},
	}
	doc := buildDoc(t, "/api/v3/volumes", "#/components/schemas/VolumeCollection", schemas)

	fields, err := DescribeResource(doc, "volumes")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fieldMap := make(map[string]FieldInfo)
	for _, f := range fields {
		fieldMap[f.Name] = f
	}

	// Parent object field must still be present.
	if _, ok := fieldMap["adminSpace"]; !ok {
		t.Error("expected parent field 'adminSpace' to be present")
	}

	// Nested sub-fields must appear with dot-notation names.
	if f, ok := fieldMap["adminSpace.grownMiB"]; !ok {
		t.Error("expected 'adminSpace.grownMiB' sub-field to be present")
	} else {
		if f.Description != "Grown space in MiB" {
			t.Errorf("adminSpace.grownMiB description = %q, want 'Grown space in MiB'", f.Description)
		}
		if f.Type != "number" {
			t.Errorf("adminSpace.grownMiB type = %q, want number", f.Type)
		}
	}

	if _, ok := fieldMap["adminSpace.usedMiB"]; !ok {
		t.Error("expected 'adminSpace.usedMiB' sub-field to be present")
	}
}

func TestDescribeResource_NestedSubfieldsMergedFromCapacity(t *testing.T) {
	// grownMiB is only available in volumecapacity as adminSpace.grownMiB.
	// It must appear in the merged volumes schema.
	schemas := map[string]interface{}{
		"VolumeCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"additionalProperties": map[string]interface{}{
						"$ref": "#/components/schemas/Volume",
					},
				},
			},
		},
		"Volume": map[string]interface{}{
			"properties": map[string]interface{}{
				"name":    map[string]interface{}{"type": "string"},
				"sizeMiB": map[string]interface{}{"type": "number", "description": "Volume size in MiB"},
			},
		},
		"VolumeCapacityCollection": map[string]interface{}{
			"properties": map[string]interface{}{
				"members": map[string]interface{}{
					"additionalProperties": map[string]interface{}{
						"$ref": "#/components/schemas/VolumeCapacity",
					},
				},
			},
		},
		"VolumeCapacity": map[string]interface{}{
			"properties": map[string]interface{}{
				"sizeMiB": map[string]interface{}{"type": "number", "description": "Size (capacity schema)"},
				"adminSpace": map[string]interface{}{
					"type":        "object",
					"description": "Admin space details",
					"properties": map[string]interface{}{
						"grownMiB": map[string]interface{}{
							"type":        "number",
							"description": "Grown space in MiB",
						},
					},
				},
			},
		},
	}
	doc := buildTwoPathDoc(t, schemas, map[string]string{
		"/api/v3/volumes":        "#/components/schemas/VolumeCollection",
		"/api/v3/volumecapacity": "#/components/schemas/VolumeCapacityCollection",
	})

	fields, err := DescribeResource(doc, "volumes")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fieldMap := make(map[string]FieldInfo)
	for _, f := range fields {
		fieldMap[f.Name] = f
	}

	// adminSpace only exists in volumecapacity — must be merged in.
	if _, ok := fieldMap["adminSpace"]; !ok {
		t.Error("expected 'adminSpace' to be merged from volumecapacity")
	}

	// adminSpace.grownMiB must appear via sub-property expansion of merged field.
	if f, ok := fieldMap["adminSpace.grownMiB"]; !ok {
		t.Error("expected 'adminSpace.grownMiB' to appear after merging volumecapacity")
	} else if f.Description != "Grown space in MiB" {
		t.Errorf("adminSpace.grownMiB description = %q", f.Description)
	}

	// volumes-only field must remain present.
	if _, ok := fieldMap["name"]; !ok {
		t.Error("expected 'name' from primary volumes schema")
	}

	// sizeMiB present in both — primary description takes precedence.
	if f, ok := fieldMap["sizeMiB"]; !ok {
		t.Error("expected sizeMiB")
	} else if f.Description != "Volume size in MiB" {
		t.Errorf("primary sizeMiB description should take precedence, got %q", f.Description)
	}

	// No duplicate field names.
	seen := make(map[string]int)
	for _, f := range fields {
		seen[f.Name]++
	}
	for name, count := range seen {
		if count > 1 {
			t.Errorf("duplicate field %q in result", name)
		}
	}
}
