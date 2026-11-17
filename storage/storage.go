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

package storage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// CollectionRequestFunc is a function that makes collection-based HTTP requests to the storage array
type CollectionRequestFunc func(array, method, path string, body interface{}, isCollectAll bool) (map[string]interface{}, error)

// RegisterStorageTools registers all storage resource related tools
func RegisterStorageTools(srv interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, makeCollectionRequest CollectionRequestFunc) {

	// List volumes tool
	srv.AddTool(mcp.Tool{
		Name:        "list-volumes",
		Description: "Query volume resources on the array. Returns volume metadata (name, sizeMiB, provType, userCpg, policy, etc.) combined with capacity fields (usedSizeMiB, totalSpaceMiB, compressRatio, thinRatio, userSpace, adminSpace, etc.). Includes base volumes and snapshots. By default, excludes internal/system-reserved volumes (names prefixed with '.', e.g. .shared.SSD_r6_1, .mgmtdata, .srdata) since these are not what a caller means by \"volumes\" in casual language; pass includeSystem=true to include them.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"includeSystem": map[string]interface{}{
					"type":        "boolean",
					"description": "Include internal/system-reserved volumes (names prefixed with '.'). Default false: these are excluded unless explicitly requested.",
				},
			},
			Required: []string{"array"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleListVolumes(request, makeCollectionRequest)
	})

	// List VLUNs tool
	srv.AddTool(mcp.Tool{
		Name:        "list-vluns",
		Description: "Query all VLUN (Virtual LUN) resources. Returns volume exports with host mappings, LUN IDs, port assignments, and export states.",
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
		return handleListVLUNs(request, makeCollectionRequest)
	})

	// List snapshots tool
	srv.AddTool(mcp.Tool{
		Name:        "list-snapshots",
		Description: "Query volume resources filtered to snapshots (type VVTYPE_SNAPSHOT). Returns snapshot metadata including expiration times, retention times, parent volume, and creation timestamps. Can filter by expiration window.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]interface{}{
				"array": map[string]interface{}{
					"type":        "string",
					"description": "Hostname or IP of the HPE Alletra Storage array",
				},
				"expiring-within-hours": map[string]interface{}{
					"type":        "number",
					"description": "Optional: Only show snapshots expiring within this many hours",
				},
			},
			Required: []string{"array"},
		},
	}, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleListSnapshots(request, makeCollectionRequest)
	})

	// List CPGs tool
	srv.AddTool(mcp.Tool{
		Name:        "list-cpgs",
		Description: "Query all CPG (Common Provisioning Group) resources. Returns storage pool definitions with RAID configurations, disk types, growth parameters, capacity usage, and deduplication settings.",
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
		return handleListCPGs(request, makeCollectionRequest)
	})

	// List hosts tool
	srv.AddTool(mcp.Tool{
		Name:        "list-hosts",
		Description: "Query all host resources. Returns host definitions including initiators (WWN/iSCSI), personas, descriptors, and domain associations.",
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
		return handleListHosts(request, makeCollectionRequest)
	})

	// List host sets tool
	srv.AddTool(mcp.Tool{
		Name:        "list-hostsets",
		Description: "Query all host set resources. Returns collections of hosts grouped for management, with member host lists used for VLUN exports and access control.",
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
		return handleListHostSets(request, makeCollectionRequest)
	})

	// List host paths tool
	srv.AddTool(mcp.Tool{
		Name:        "list-hostpaths",
		Description: "Query all host path resources. Returns host-to-port connectivity paths with initiator-target mappings, path states, failover status, multipath configurations, and active/standby designations.",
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
		return handleListHostPaths(request, makeCollectionRequest)
	})

	// List QoS configs tool
	srv.AddTool(mcp.Tool{
		Name:        "list-qosconfigs",
		Description: "Query all QoS (Quality of Service) configuration resources. Returns QoS rules with IOPS limits, bandwidth limits, latency goals, priority settings, and target volumes or volume sets.",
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
		return handleListQoSConfigs(request, makeCollectionRequest)
	})

	// List domains tool
	srv.AddTool(mcp.Tool{
		Name:        "list-domains",
		Description: "Query all domain resources. Returns multi-tenancy domain definitions with member resources, capacity allocations, user permissions, and domain hierarchy relationships.",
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
		return handleListDomains(request, makeCollectionRequest)
	})

	// List domain sets tool
	srv.AddTool(mcp.Tool{
		Name:        "list-domainsets",
		Description: "Query all domain set resources. Returns collections of domains grouped for management, with member domain lists and set-level policies.",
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
		return handleListDomainSets(request, makeCollectionRequest)
	})
}

func handleListVolumes(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}
	includeSystem := request.GetBool("includeSystem", false)

	type fetchResult struct {
		data map[string]interface{}
		err  error
	}

	// Fetch volumes and capacity concurrently. Buffered channels ensure neither
	// goroutine blocks if the caller returns before reading both results.
	volCh := make(chan fetchResult, 1)
	capCh := make(chan fetchResult, 1)

	go func() {
		data, err := makeCollectionRequest(array, "GET", "/api/v3/volumes", nil, false)
		volCh <- fetchResult{data, err}
	}()
	go func() {
		data, err := makeCollectionRequest(array, "GET", "/api/v3/volumecapacity", nil, false)
		capCh <- fetchResult{data, err}
	}()

	volRes := <-volCh
	capRes := <-capCh

	if volRes.err != nil {
		return nil, volRes.err
	}

	data := volRes.data

	// Merge capacity fields into each matching volume entry (joined by UID key).
	// Volume fields take precedence for any field name present in both schemas.
	capacityNote := ""
	if capRes.err != nil {
		capacityNote = fmt.Sprintf("\nNote: capacity data unavailable (%v)", capRes.err)
	} else if capMembers, ok := capRes.data["members"].(map[string]interface{}); ok {
		if volMembers, ok := data["members"].(map[string]interface{}); ok {
			for uid, capRaw := range capMembers {
				capEntry, ok := capRaw.(map[string]interface{})
				if !ok {
					continue
				}
				volEntry, ok := volMembers[uid].(map[string]interface{})
				if !ok {
					continue
				}
				for k, v := range capEntry {
					if _, exists := volEntry[k]; !exists {
						volEntry[k] = v
					}
				}
			}
		}
	}

	members, ok := data["members"].(map[string]interface{})
	if !ok {
		return mcp.NewToolResultText(utils.FormatResponse(data)), nil
	}

	systemNote := ""
	if !includeSystem {
		excluded := 0
		for uid, entry := range members {
			volEntry, ok := entry.(map[string]interface{})
			if !ok {
				continue
			}
			if name, ok := volEntry["name"].(string); ok && strings.HasPrefix(name, ".") {
				delete(members, uid)
				excluded++
			}
		}
		data["total"] = len(members)
		if excluded > 0 {
			systemNote = fmt.Sprintf("\nNote: %d internal/system-reserved volume(s) (name prefixed with '.') excluded by default; pass includeSystem=true to include them.", excluded)
		}
	}

	result := fmt.Sprintf("Found %d volumes on %s:\n\n", len(members), array)
	result += utils.FormatResponse(data)
	result += systemNote
	result += capacityNote

	return mcp.NewToolResultText(result), nil
}

func handleListVLUNs(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/vluns", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d VLUNs on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListSnapshots(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")

	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	// Get all volumes
	volumesData, err := makeCollectionRequest(array, "GET", "/api/v3/volumes", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := volumesData["members"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid volumes response")
	}

	// Filter snapshots
	var snapshots []map[string]interface{}
	expiringHours := request.GetFloat("expiring-within-hours", -1.0)

	now := time.Now()
	cutoff := now.Add(time.Duration(expiringHours) * time.Hour)

	for _, v := range members {
		if vol, ok := v.(map[string]interface{}); ok {
			if volType, ok := vol["type"].(string); ok && volType == "VVTYPE_SNAPSHOT" {
				// If filtering by expiration time
				if expiringHours > 0 {
					if expTime, ok := vol["expirationTime"].(map[string]interface{}); ok {
						if ms, ok := expTime["ms"].(float64); ok {
							expTimestamp := time.Unix(int64(ms/1000), 0)
							if expTimestamp.After(now) && expTimestamp.Before(cutoff) {
								snapshots = append(snapshots, vol)
							}
						}
					}
				} else {
					snapshots = append(snapshots, vol)
				}
			}
		}
	}

	result := fmt.Sprintf("Found %d snapshots on %s", len(snapshots), array)
	if expiringHours > 0 {
		result += fmt.Sprintf(" expiring within %.0f hours", expiringHours)
	}
	result += ":\n\n"

	for _, snap := range snapshots {
		name, _ := snap["name"].(string)
		result += fmt.Sprintf("  %s", name)

		if expTime, ok := snap["expirationTime"].(map[string]interface{}); ok {
			if ms, ok := expTime["ms"].(float64); ok {
				tz, _ := expTime["tz"].(string)
				expTimestamp := time.Unix(int64(ms/1000), 0)
				result += fmt.Sprintf(" - Expires: %s %s", expTimestamp.Format("2006-01-02 15:04:05"), tz)
			}
		} else {
			result += " - No expiration"
		}
		result += "\n"
	}

	return mcp.NewToolResultText(result), nil
}

func handleListCPGs(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/cpgs", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d CPGs on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListHosts(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/hosts", nil, false)
	if err != nil {
		return nil, err
	}

	result := fmt.Sprintf("Hosts on %s:\n\n%s", array, utils.FormatResponse(data))
	return mcp.NewToolResultText(result), nil
}

func handleListHostSets(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/hostsets", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No host sets on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d host sets on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListHostPaths(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/hostpaths", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		result := fmt.Sprintf("Found %d host paths on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListQoSConfigs(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/qosconfigs", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No QoS configurations on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d QoS configurations on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListDomains(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/domains", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No domains configured on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d domains on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}

func handleListDomainSets(request mcp.CallToolRequest, makeCollectionRequest CollectionRequestFunc) (*mcp.CallToolResult, error) {
	array := request.GetString("array", "")
	if array == "" {
		return nil, fmt.Errorf("missing required parameter: array")
	}

	data, err := makeCollectionRequest(array, "GET", "/api/v3/domainsets", nil, false)
	if err != nil {
		return nil, err
	}

	members, ok := data["members"].(map[string]interface{})
	if ok {
		if len(members) == 0 {
			return mcp.NewToolResultText(fmt.Sprintf("No domain sets on %s", array)), nil
		}
		result := fmt.Sprintf("Found %d domain sets on %s:\n\n%s", len(members), array, utils.FormatResponse(data))
		return mcp.NewToolResultText(result), nil
	}

	return mcp.NewToolResultText(utils.FormatResponse(data)), nil
}
