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

// Package openapi provides schema extraction from the HPE Alletra OpenAPI
// document.
//
// THE OPENAPI DOCUMENT IS THE SOURCE OF TRUTH FOR FIELD MEANINGS.
//
// Every field name, type, and description returned by DescribeResource is
// extracted verbatim from the array's own API schema at runtime.  If you need
// to understand what a field means, what units it uses, or what values it
// accepts, call describe-resource (or DescribeResource directly) rather than
// guessing from the field name or prior knowledge.  The schema description is
// authoritative; documentation, comments, and heuristics are not.
package openapi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// FieldInfo describes a single field in a resource schema.
type FieldInfo struct {
	Name        string
	Type        string
	Description string
	EnumValues  []string
}

// allowedResources is a security whitelist that maps the resource name accepted
// by the describe-resource tool to its canonical /api/v3/... path.
//
// WHY THIS IS A STATIC WHITELIST (not auto-generated from the OpenAPI doc):
// The array's OpenAPI document contains many endpoints beyond what the AI agent
// should be able to inspect — including write-only provisioning paths, internal
// endpoints, and action paths that are not resource collections.  Allowing the
// AI to query schemas for those paths could expose unintended attack surface.
// This list is therefore intentionally curated to read-only list/collection
// resources only.
//
// WHEN TO UPDATE THIS MAP:
//  1. A new list-* tool is added (e.g. in storage/storage.go or another
//     package).  The resource it queries must be added here so callers can
//     ask describe-resource about its fields.
//  2. The array firmware introduces a new read-only collection endpoint that
//     should be accessible to the AI agent.
//
// CRITERIA FOR INCLUSION:
//   - The endpoint must support GET and return a collection of resources.
//   - It must be safe to expose its schema to the AI agent (no sensitive-only
//     or write-only paths).
//   - Internal/provisioning/action endpoints (e.g. /api/v3/provisioning,
//     /api/v3/credentials) must NOT be added.
//
// CONVENTION: the resource name (map key) is the last path segment of the
// /api/v3/... path (map value).  Keep entries sorted alphabetically.
//
// AUDIT: call UncoveredResources(doc) with a live OpenAPI document to find
// GET collection endpoints in the doc that are not yet in this whitelist.
var allowedResources = map[string]string{
	"alerts":                 "/api/v3/alerts",
	"applicationsets":        "/api/v3/applicationsets",
	"certificates":           "/api/v3/certificates",
	"contacts":               "/api/v3/contacts",
	"cpgs":                   "/api/v3/cpgs",
	"disks":                  "/api/v3/disks",
	"domains":                "/api/v3/domains",
	"domainsets":             "/api/v3/domainsets",
	"hostpaths":              "/api/v3/hostpaths",
	"hosts":                  "/api/v3/hosts",
	"hostsets":               "/api/v3/hostsets",
	"installationsites":      "/api/v3/installationsites",
	"ports":                  "/api/v3/ports",
	"ports-internal":         "/api/v3/ports-internal",
	"ports-mgmt":             "/api/v3/ports-mgmt",
	"qosconfigs":             "/api/v3/qosconfigs",
	"remotecopy":             "/api/v3/remotecopy",
	"remotecopygroups":       "/api/v3/remotecopygroups",
	"remotecopygrouptargets": "/api/v3/remotecopygrouptargets",
	"remotecopygroupvolumes": "/api/v3/remotecopygroupvolumes",
	"remotecopylinks":        "/api/v3/remotecopylinks",
	"remotecopytargets":      "/api/v3/remotecopytargets",
	"rights":                 "/api/v3/rights",
	"roles":                  "/api/v3/roles",
	"schedules":              "/api/v3/schedules",
	"sralertcrit":            "/api/v3/sralertcrit",
	"switches":               "/api/v3/switches",
	"switch-port":            "/api/v3/switch-port",
	"syscapacity":            "/api/v3/syscapacity",
	"systems":                "/api/v3/systems",
	"tasks":                  "/api/v3/tasks",
	"trustcerts":             "/api/v3/trustcerts",
	"users":                  "/api/v3/users",
	"vcentersettings":        "/api/v3/vcentersettings",
	"vluns":                  "/api/v3/vluns",
	"volumes":                "/api/v3/volumes",
}

// additionalPaths maps resource names to extra API paths whose item schemas
// are merged into the primary schema when DescribeResource is called.
// Primary path fields take precedence for any shared field names.
var additionalPaths = map[string]string{
	"volumes": "/api/v3/volumecapacity",
}

// AllowedResourceNames returns the sorted list of accepted resource names for
// use in tool descriptions and error messages.
func AllowedResourceNames() []string {
	names := make([]string, 0, len(allowedResources))
	for k := range allowedResources {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// UncoveredResources parses doc and returns the /api/v3/... paths that have a
// GET operation with a 200 response but are not present in allowedResources.
// Use this to audit coverage when the array firmware adds new endpoints or
// when a new list-* tool is introduced — any path it returns is a candidate
// for addition to allowedResources (subject to the inclusion criteria above).
//
// Paths that are in additionalPaths (merge-only sources such as
// /api/v3/volumecapacity) are excluded from the result because they are
// intentionally omitted from the whitelist.
func UncoveredResources(doc []byte) ([]string, error) {
	var root struct {
		Paths map[string]map[string]interface{} `json:"paths"`
	}
	if err := json.Unmarshal(doc, &root); err != nil {
		return nil, fmt.Errorf("OpenAPI document could not be parsed")
	}

	// Build a set of already-covered paths (both primary and merge-only).
	covered := make(map[string]bool, len(allowedResources)+len(additionalPaths))
	for _, path := range allowedResources {
		covered[path] = true
	}
	for _, path := range additionalPaths {
		covered[path] = true
	}

	var uncovered []string
	for path, methods := range root.Paths {
		if !strings.HasPrefix(path, "/api/v3/") {
			continue
		}
		if covered[path] {
			continue
		}
		if _, hasGET := methods["get"]; !hasGET {
			continue
		}
		uncovered = append(uncovered, path)
	}
	sort.Strings(uncovered)
	return uncovered, nil
}

// DescribeResource extracts field descriptions for the named resource from the
// raw OpenAPI JSON document.  resource is matched against the allowed-resource
// list (e.g. "volumes", "hosts"); unrecognised values are rejected.
//
// The returned slice is sorted by field name.  Only fields with at least a
// name are included; entries with no description are still returned so callers
// can see what fields exist.
func DescribeResource(doc []byte, resource string) ([]FieldInfo, error) {
	apiPath, ok := allowedResources[strings.ToLower(strings.TrimSpace(resource))]
	if !ok {
		// Do not echo the resource name verbatim to avoid leaking anything
		// from the schema into the error path.
		return nil, fmt.Errorf("unknown resource; see describe-resource tool description for the list of supported values")
	}

	var root map[string]interface{}
	if err := json.Unmarshal(doc, &root); err != nil {
		return nil, fmt.Errorf("OpenAPI document could not be parsed")
	}

	itemSchema, err := findItemSchema(root, apiPath)
	if err != nil {
		return nil, err
	}

	fields := extractFields(root, itemSchema, 0, make(map[string]bool))

	// Merge additional schema fields if defined for this resource.
	// Extra fields that share a name with a primary field are skipped.
	if extraPath, ok := additionalPaths[strings.ToLower(strings.TrimSpace(resource))]; ok {
		if extraSchema, err := findItemSchema(root, extraPath); err == nil {
			extraFields := extractFields(root, extraSchema, 0, make(map[string]bool))
			fields = mergeFields(fields, extraFields)
		}
	}

	fields = dedupeFields(fields)

	sort.Slice(fields, func(i, j int) bool {
		return fields[i].Name < fields[j].Name
	})
	return fields, nil
}

// findItemSchema navigates the OpenAPI document to find the schema that
// describes a single member of the collection at apiPath.
func findItemSchema(root map[string]interface{}, apiPath string) (map[string]interface{}, error) {
	// paths[apiPath].get.responses.200.content.application/json.schema
	schema, err := navigatePath(root, "paths", apiPath, "get", "responses", "200",
		"content", "application/json", "schema")
	if err != nil {
		return nil, fmt.Errorf("resource schema not found in API document")
	}

	// Resolve top-level $ref (collection wrapper schema)
	schema, err = resolveRef(root, schema)
	if err != nil {
		return nil, fmt.Errorf("resource schema could not be resolved")
	}

	// Try members.items (array of objects — most common HPE pattern)
	if members, ok := nestedMap(schema, "properties", "members"); ok {
		if itemSchema, found := itemSchemaFrom(root, members); found {
			return itemSchema, nil
		}
	}

	// Try root items (schema is itself an array)
	if itemSchema, found := itemSchemaFrom(root, schema); found {
		return itemSchema, nil
	}

	// Fall back to the schema's own properties (non-collection single resource)
	if _, hasProps := schema["properties"]; hasProps {
		return schema, nil
	}

	return nil, fmt.Errorf("resource schema not found in API document")
}

// itemSchemaFrom extracts the item schema from an array schema node.
// It handles items.$ref and additionalProperties.$ref.
func itemSchemaFrom(root map[string]interface{}, node map[string]interface{}) (map[string]interface{}, bool) {
	// items (array)
	if items, ok := node["items"].(map[string]interface{}); ok {
		resolved, err := resolveRef(root, items)
		if err == nil {
			return resolved, true
		}
	}
	// additionalProperties (map-style collection)
	if ap, ok := node["additionalProperties"].(map[string]interface{}); ok {
		resolved, err := resolveRef(root, ap)
		if err == nil {
			return resolved, true
		}
	}
	return nil, false
}

// extractFields walks a schema node and collects FieldInfo entries.
// depth and seen guard against infinite recursion through $ref cycles.
func extractFields(root, schema map[string]interface{}, depth int, seen map[string]bool) []FieldInfo {
	const maxDepth = 8

	if depth > maxDepth {
		return nil
	}

	// Resolve $ref at this level.
	resolved, err := resolveRef(root, schema)
	if err == nil {
		schema = resolved
	}

	var fields []FieldInfo

	// Handle allOf: merge properties from every member.
	if allOf, ok := schema["allOf"].([]interface{}); ok {
		for _, item := range allOf {
			if m, ok := item.(map[string]interface{}); ok {
				fields = append(fields, extractFields(root, m, depth+1, seen)...)
			}
		}
	}

	// Handle anyOf / oneOf: annotate but do not silently skip.
	for _, kw := range []string{"anyOf", "oneOf"} {
		if variants, ok := schema[kw].([]interface{}); ok {
			for _, v := range variants {
				if m, ok := v.(map[string]interface{}); ok {
					for _, f := range extractFields(root, m, depth+1, seen) {
						f.Type = "union(" + f.Type + ")"
						fields = append(fields, f)
					}
				}
			}
		}
	}

	// Walk direct properties.
	props, _ := schema["properties"].(map[string]interface{})
	for name, raw := range props {
		prop, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}

		fi := FieldInfo{Name: name}
		fi.Description, _ = prop["description"].(string)
		fi.Type = fieldType(root, prop, depth, seen)

		if enumRaw, ok := prop["enum"].([]interface{}); ok {
			for _, v := range enumRaw {
				if s, ok := v.(string); ok {
					fi.EnumValues = append(fi.EnumValues, s)
				}
			}
		}

		fields = append(fields, fi)

		// Expand sub-properties of object fields one level deeper so nested
		// fields (e.g. adminSpace.grownMiB) are discoverable.  We reuse
		// extractFields to handle allOf / anyOf / $ref inside the sub-schema
		// consistently, then prefix each returned name with "parent.".
		if depth < maxDepth {
			propSchema, _ := resolveRef(root, prop)
			if _, hasSubProps := propSchema["properties"]; hasSubProps {
				for _, sf := range extractFields(root, propSchema, depth+1, copySet(seen)) {
					sf.Name = name + "." + sf.Name
					fields = append(fields, sf)
				}
			}
		}
	}

	return fields
}

// fieldType returns a compact type string for a property schema node.
func fieldType(root map[string]interface{}, prop map[string]interface{}, depth int, seen map[string]bool) string {
	// Resolve $ref to pull in type information.
	if ref, ok := prop["$ref"].(string); ok {
		if seen[ref] {
			return "object"
		}
		seen2 := copySet(seen)
		seen2[ref] = true
		if resolved, ok := resolveRefByString(root, ref); ok {
			t := primaryType(root, resolved, depth+1, seen2)
			// Use the schema name as a hint if it's an object.
			if t == "object" || t == "" {
				if name := schemaNameFromRef(ref); name != "" {
					return "object<" + name + ">"
				}
			}
			return t
		}
		return "object"
	}

	return primaryType(root, prop, depth, seen)
}

// primaryType returns the primary type string for a schema node.
func primaryType(root map[string]interface{}, schema map[string]interface{}, depth int, seen map[string]bool) string {
	if depth > 8 {
		return "object"
	}

	typ, _ := schema["type"].(string)

	switch typ {
	case "array":
		if items, ok := schema["items"].(map[string]interface{}); ok {
			inner := fieldType(root, items, depth+1, seen)
			return "array<" + inner + ">"
		}
		return "array"
	case "object", "":
		if _, hasProps := schema["properties"]; hasProps {
			return "object"
		}
		if _, hasAllOf := schema["allOf"]; hasAllOf {
			return "object"
		}
	}

	if typ != "" {
		return typ
	}
	return "object"
}

// navigatePath traverses a nested map[string]interface{} by the given keys.
func navigatePath(root interface{}, keys ...string) (map[string]interface{}, error) {
	cur := root
	for _, k := range keys {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("navigation failed")
		}
		cur = m[k]
		if cur == nil {
			return nil, fmt.Errorf("navigation failed")
		}
	}
	m, ok := cur.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("navigation failed")
	}
	return m, nil
}

// resolveRef follows a "$ref" key in schema if present, otherwise returns
// schema unchanged.
func resolveRef(root map[string]interface{}, schema map[string]interface{}) (map[string]interface{}, error) {
	ref, ok := schema["$ref"].(string)
	if !ok {
		return schema, nil
	}
	resolved, ok := resolveRefByString(root, ref)
	if !ok {
		return nil, fmt.Errorf("ref could not be resolved")
	}
	return resolved, nil
}

// resolveRefByString resolves a JSON Reference string (e.g.
// "#/components/schemas/Volume") against the document root.
func resolveRefByString(root map[string]interface{}, ref string) (map[string]interface{}, bool) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, false // external refs not supported
	}
	parts := strings.Split(strings.TrimPrefix(ref, "#/"), "/")
	var cur interface{} = root
	for _, part := range parts {
		// Unescape JSON Pointer segments per RFC 6901.
		part = strings.ReplaceAll(part, "~1", "/")
		part = strings.ReplaceAll(part, "~0", "~")
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil, false
		}
		cur = m[part]
		if cur == nil {
			return nil, false
		}
	}
	m, ok := cur.(map[string]interface{})
	return m, ok
}

// nestedMap navigates a chain of string keys through maps.
func nestedMap(m map[string]interface{}, keys ...string) (map[string]interface{}, bool) {
	cur := m
	for _, k := range keys {
		next, ok := cur[k].(map[string]interface{})
		if !ok {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

// schemaNameFromRef extracts the last segment of a $ref path
// (e.g. "#/components/schemas/Volume" → "Volume").
func schemaNameFromRef(ref string) string {
	parts := strings.Split(ref, "/")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func copySet(s map[string]bool) map[string]bool {
	out := make(map[string]bool, len(s))
	for k, v := range s {
		out[k] = v
	}
	return out
}

// mergeFields appends fields from extra to primary, skipping any whose name
// already appears in primary (primary fields take precedence).
func mergeFields(primary, extra []FieldInfo) []FieldInfo {
	seen := make(map[string]bool, len(primary))
	for _, f := range primary {
		seen[f.Name] = true
	}
	for _, f := range extra {
		if !seen[f.Name] {
			primary = append(primary, f)
		}
	}
	return primary
}

// dedupeFields removes duplicate field names from fields, keeping the first
// occurrence of each name.  This handles duplicates that can arise from
// allOf / anyOf composition or from sub-property expansion.
func dedupeFields(fields []FieldInfo) []FieldInfo {
	seen := make(map[string]bool, len(fields))
	out := fields[:0]
	for _, f := range fields {
		if !seen[f.Name] {
			seen[f.Name] = true
			out = append(out, f)
		}
	}
	return out
}
