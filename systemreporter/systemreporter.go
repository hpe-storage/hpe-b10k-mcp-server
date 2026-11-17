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

package systemreporter

import (
	"context"
	"fmt"
	"strings"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RequestFunc is a function that makes HTTP requests to the storage array
type RequestFunc func(array, method, path string, body interface{}) (map[string]interface{}, error)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// filterField defines an optional filtering parameter for a System Reporter endpoint
type filterField struct {
	jsonKey     string   // JSON key in the POST body (top-level, sibling of baseParams)
	paramType   string   // "string" or "array"
	description string   // human-readable description for the tool schema
	enum        []string // optional enum values (for string type only)
}

// statConfig defines a System Reporter statistics endpoint configuration
type statConfig struct {
	name        string
	endpoint    string
	description string
	filters     []filterField
}

// Common filter field definitions
var (
	filterNode = filterField{
		jsonKey: "node", paramType: "array",
		description: "Filter by node numbers",
	}
	filterDiskTypes = filterField{
		jsonKey: "diskTypes", paramType: "array",
		description: "Filter by disk types (e.g. SSD, FC, NL)",
	}
	filterDiskSpeeds = filterField{
		jsonKey: "diskSpeeds", paramType: "array",
		description: "Filter by disk speeds",
	}
	filterPdids = filterField{
		jsonKey: "pdids", paramType: "array",
		description: "Filter by physical disk IDs",
	}
	filterFsOption = filterField{
		jsonKey: "option", paramType: "string",
		description: "Filesystem stats grouping option",
		enum:        []string{"FSIO", "BLOCK", "NODE"},
	}
)

// Standard System Reporter statistics endpoints
var statConfigs = []statConfig{
	{"cpu", "cpu", "CPU utilization metrics (user, system, idle percentages). Can filter by node.",
		[]filterField{filterNode}},
	{"cache", "cache", "cache hit/miss rates, read/write cache metrics, and utilization. Can filter by node.",
		[]filterField{filterNode}},
	{"cpgspace", "cpgspace", "capacity usage, growth rates, and space allocation metrics for Common Provisioning Groups. Can filter by disk type, RAID type, or CPG name.",
		[]filterField{
			filterDiskTypes,
			{jsonKey: "raidType", paramType: "array", description: "Filter by RAID type"},
			{jsonKey: "cpgName", paramType: "string", description: "Filter by CPG name"},
		}},
	{"disks", "disks", "disk IOPS, throughput, service time, queue depth, and busy percentage metrics. Can filter by disk type, speed, or physical disk ID.",
		[]filterField{filterDiskTypes, filterDiskSpeeds, filterPdids}},
	{"diskspace", "diskspace", "disk capacity usage, free space, and space allocation metrics. Can filter by disk type, speed, or physical disk ID.",
		[]filterField{filterDiskTypes, filterDiskSpeeds, filterPdids}},
	{"lds", "lds", "logical disk (LD) IOPS, throughput, service time, and utilization metrics. Can filter by CPG, node, or LD name.",
		[]filterField{
			{jsonKey: "cpg", paramType: "array", description: "Filter by CPG name(s)"},
			filterNode,
			{jsonKey: "ldName", paramType: "array", description: "Filter by logical disk name(s)"},
		}},
	{"ldspace", "ldspace", "logical disk (LD) capacity usage, free space, and allocation metrics. Can filter by CPG name, disk type, RAID type, owner, or LD name.",
		[]filterField{
			{jsonKey: "cpgName", paramType: "array", description: "Filter by CPG name(s)"},
			filterDiskTypes,
			{jsonKey: "raidType", paramType: "array", description: "Filter by RAID type"},
			{jsonKey: "owner", paramType: "array", description: "Filter by owner node(s)"},
			{jsonKey: "ldName", paramType: "string", description: "Filter by logical disk name"},
		}},
	{"ports", "ports", "port IOPS, throughput, packet rates, and utilization metrics. Can filter by port type or specific ports.",
		[]filterField{
			{jsonKey: "portTypes", paramType: "array", description: "Filter by port types"},
			{jsonKey: "ports", paramType: "array", description: "Filter by specific port identifiers (e.g. 0:1:1)"},
		}},
	{"qos", "qos", "QoS (Quality of Service) rule performance, latency targets, IOPS limits, and bandwidth metrics. Can filter by VV set or target.",
		[]filterField{
			{jsonKey: "vvsets", paramType: "array", description: "Filter by VV set name(s)"},
			{jsonKey: "target", paramType: "array", description: "Filter by target name(s)"},
		}},
	{"rgiodensity", "rgiodensity", "IO distribution patterns and density metrics across RAID groups. Can filter by VV name/set or CPG name.",
		[]filterField{
			{jsonKey: "vvNameSet", paramType: "array", description: "Filter by volume name(s) or volume set name(s)"},
			{jsonKey: "cpgName", paramType: "string", description: "Filter by CPG name"},
		}},
	{"statfs", "statfs", "filesystem usage, capacity, and metadata metrics. Can group by FSIO, BLOCK, or NODE.",
		[]filterField{filterFsOption}},
	{"fsspace", "fsspace", "filesystem capacity, usage, and space allocation metrics. Can filter by disk type or filesystem name.",
		[]filterField{
			filterDiskTypes,
			{jsonKey: "fsName", paramType: "string", description: "Filter by filesystem name"},
		}},
	{"sysspace", "sysspace", "system capacity usage, reserved space, and allocation metrics. Can filter by disk type.",
		[]filterField{filterDiskTypes}},
	{"vv", "vv", "volume I/O performance including read/write IOPS, throughput, latency, queue depth, and busy percentage aggregated across all volumes (VV). Can filter by user CPG, snap CPG, provisioning type, or volume name/set.",
		[]filterField{
			{jsonKey: "userCpg", paramType: "array", description: "Filter by user CPG name(s)"},
			{jsonKey: "snapCpg", paramType: "array", description: "Filter by snap CPG name(s)"},
			{jsonKey: "provisioningType", paramType: "array", description: "Filter by provisioning type, lowercase (e.g. tpvv, tdvv, dds, peer, snp)"},
			{jsonKey: "vvNameSet", paramType: "array", description: "Filter by volume name(s) or volume set name(s)"},
		}},
	{"vvspace", "vvspace", "virtual volume (VV) capacity usage, provisioned space, and deduplication metrics. Can filter by user CPG, snap CPG, provisioning type, or volume name/set.",
		[]filterField{
			{jsonKey: "userCpg", paramType: "array", description: "Filter by user CPG name(s)"},
			{jsonKey: "snapCpg", paramType: "array", description: "Filter by snap CPG name(s)"},
			{jsonKey: "provisioningType", paramType: "array", description: "Filter by provisioning type, lowercase (e.g. tpvv, tdvv, dds, peer, snp)"},
			{jsonKey: "vvNameSet", paramType: "array", description: "Filter by volume name(s) or volume set name(s)"},
		}},
}

// createStatTool creates a tool definition for a System Reporter statistics endpoint
func createStatTool(cfg statConfig) mcp.Tool {
	properties := map[string]interface{}{
		"array": map[string]interface{}{
			"type":        "string",
			"description": "Hostname or IP of the HPE Alletra Storage array",
		},
		"resolution": map[string]interface{}{
			"type":        "string",
			"description": "Resolution for statistics (HI, HOURLY, DAILY, AI)",
			"default":     "HI",
		},
	}

	for _, f := range cfg.filters {
		prop := map[string]interface{}{
			"description": f.description,
		}
		if f.paramType == "array" {
			prop["type"] = "array"
			prop["items"] = map[string]interface{}{"type": "string"}
		} else {
			prop["type"] = "string"
			if len(f.enum) > 0 {
				prop["enum"] = f.enum
			}
		}
		properties[f.jsonKey] = prop
	}

	return mcp.Tool{
		Name:        "get-performance-stats-" + cfg.name,
		Description: fmt.Sprintf("Get %s at specified resolution (HI/HOURLY/DAILY/AI). Uses System Reporter %s statistics.", cfg.description, cfg.name),
		InputSchema: mcp.ToolInputSchema{
			Type:       "object",
			Properties: properties,
			Required:   []string{"array"},
		},
	}
}

// handleStatRequest is a generic handler for System Reporter statistics requests
func handleStatRequest(request mcp.CallToolRequest, makeRequest RequestFunc, cfg statConfig) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	resolution := request.GetString("resolution", "HI")

	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	requestBody := map[string]interface{}{
		"baseParams": map[string]interface{}{
			"resolution": resolution,
		},
	}

	// Add filter fields to the request body (top-level, sibling of baseParams)
	for _, f := range cfg.filters {
		if f.paramType == "array" {
			if vals := request.GetStringSlice(f.jsonKey, nil); len(vals) > 0 {
				requestBody[f.jsonKey] = vals
			}
		} else {
			if val := request.GetString(f.jsonKey, ""); val != "" {
				requestBody[f.jsonKey] = val
			}
		}
	}

	statsData, err := makeRequest(array, "POST", fmt.Sprintf("/api/v3/sr/%s?sync=true", cfg.endpoint), requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to request %s statistics: %v", cfg.name, err)
	}

	result := fmt.Sprintf("%s statistics (resolution: %s):\n\n%s",
		cfg.name, resolution, utils.FormatResponse(statsData))
	return mcp.NewToolResultText(result), nil
}

// RegisterSystemReporterTools registers all system reporter related tools
func RegisterSystemReporterTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeRequest RequestFunc, makeCollectionRequest CollectionRequestFunc) {

	// List system reporter alert criteria tool
	srv.AddTool(mcp.Tool{
		Name:        "list-sralertcrit",
		Description: "Query all System Reporter alert criteria resources. Returns performance monitoring alert rules with threshold definitions, metric types, evaluation windows, and notification actions.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
			},
			Required: []string{"array"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleListSRAlertCrit(request, makeCollectionRequest)
	})

	// Get performance statistics tool for VLUNs (special case with volumes parameter)
	srv.AddTool(mcp.Tool{
		Name:        "get-performance-stats-vluns",
		Description: "Retrieve System Reporter VLUN performance statistics synchronously. Returns IOPS, throughput (KB/s), latency (ms), queue length, and busy percentage metrics at the specified resolution (HI/HOURLY/DAILY/AI) for the given volumes.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"volumes": map[string]interface{}{
					"type":        "array",
					"description": "List of volume names to get statistics for",
					"items": map[string]interface{}{
						"type": "string",
					},
				},
				"resolution": map[string]interface{}{
					"type":        "string",
					"description": "Resolution for statistics (HI, HOURLY, DAILY, AI)",
					"default":     "HI",
				},
			},
			Required: []string{"array", "volumes"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleGetPerformanceStatsVluns(request, makeRequest)
	})

	// Register all standard stat tools
	for _, cfg := range statConfigs {
		cfg := cfg // capture loop variable
		tool := createStatTool(cfg)

		srv.AddTool(tool, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return handleStatRequest(request, makeRequest, cfg)
		})
	}
}
func handleListSRAlertCrit(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/sralertcrit", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No system reporter alert criteria on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d system reporter alert criteria on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleGetPerformanceStatsVluns(request mcp.CallToolRequest, makeRequest RequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	volumesRaw := request.GetStringSlice("volumes", nil)
	resolution := request.GetString("resolution", "HI")

	if array == "" || len(volumesRaw) == 0 {
		return nil, fmt.Errorf("missing required parameters")
	}

	volumes := make([]string, len(volumesRaw))
	for i, str := range volumesRaw {
		if strings.TrimSpace(str) == "" {
			return nil, fmt.Errorf("invalid volume at index %d: each volume must be a non-empty string", i)
		}
		volumes[i] = str
	}

	// Request statistics collection synchronously
	requestBody := map[string]interface{}{
		"vv": volumes,
		"baseParams": map[string]interface{}{
			"resolution": resolution,
		},
	}

	statsData, err := makeRequest(array, "POST", "/api/v3/sr/vluns?sync=true", requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to request statistics: %v", err)
	}

	result := fmt.Sprintf("Performance statistics for volumes %v (resolution: %s):\n\n%s",
		volumes, resolution, utils.FormatResponse(statsData))
	return mcp.NewToolResultText(result), nil
}
