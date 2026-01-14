// Copyright (C) 2025 Intel Corporation

// This program is free software; you can redistribute it and/or modify it
// under the terms of the GNU General Public License version 2 or later, as published
// by the Free Software Foundation.

// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.

// You should have received a copy of the GNU General Public License
// along with this program; if not, see <http://www.gnu.org/licenses/>.

// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"log/slog"
	"testing"

	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

func TestGroupDevicesByNuma(t *testing.T) {
	devs := []*pluginapi.Device{
		{ID: "dev1", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
		{ID: "dev2", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 1}}}},
		{ID: "dev3", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
		{ID: "dev4", Topology: nil},
	}
	grouped := groupDevicesByNuma(devs)
	if len(grouped) != 3 {
		t.Errorf("expected 3 NUMA groups, got %d", len(grouped))
	}
	if len(grouped[0]) != 2 {
		t.Errorf("expected 2 devices in NUMA 0, got %d", len(grouped[0]))
	}
	if len(grouped[1]) != 1 {
		t.Errorf("expected 1 device in NUMA 1, got %d", len(grouped[1]))
	}
	if len(grouped[-1]) != 1 {
		t.Errorf("expected 1 device in NUMA -1, got %d", len(grouped[-1]))
	}
}

func TestAllocateAcrossNuma(t *testing.T) {
	devs := map[int64][]*pluginapi.Device{
		0: {{ID: "a"}, {ID: "b"}},
		1: {{ID: "c"}},
	}
	result := allocateAcrossNuma(devs, 2)
	if len(result) != 2 {
		t.Errorf("expected 2 devices, got %d", len(result))
	}
	found := map[string]bool{"a": false, "b": false, "c": false}
	for _, id := range result {
		found[id] = true
	}
	if !found["a"] && !found["b"] {
		t.Error("expected device a or b in result")
	}
}

// Minimal stub for ResourceManager

type stubResourceManager struct{}

func (s stubResourceManager) Devices() ([]*pluginapi.Device, error) {
	return []*pluginapi.Device{
		{ID: "dev1", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
		{ID: "dev2", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 1}}}},
	}, nil
}

func TestGetPreferredAllocation_SingleNuma(t *testing.T) {
	plugin := &HabanalabsDevicePlugin{
		ResourceManager: stubResourceManager{},
		log:             slog.Default(),
		devs: []*pluginapi.Device{
			{ID: "dev1", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
			{ID: "dev2", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
		},
	}
	request := &pluginapi.PreferredAllocationRequest{
		ContainerRequests: []*pluginapi.ContainerPreferredAllocationRequest{
			{
				AvailableDeviceIDs: []string{"dev1", "dev2"},
				AllocationSize:     2,
			},
		},
	}
	resp, err := plugin.GetPreferredAllocation(context.Background(), request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.ContainerResponses) != 1 {
		t.Fatalf("expected 1 response, got %d", len(resp.ContainerResponses))
	}
	if len(resp.ContainerResponses[0].DeviceIDs) != 2 {
		t.Errorf("expected 2 device IDs, got %d", len(resp.ContainerResponses[0].DeviceIDs))
	}
}

func TestGetPreferredAllocationNuma(t *testing.T) {
	plugin := &HabanalabsDevicePlugin{
		ResourceManager: stubResourceManager{},
		log:             slog.Default(),
		devs: []*pluginapi.Device{
			{ID: "dev1", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
			{ID: "dev2", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
			{ID: "dev3", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
			{ID: "dev4", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
			{ID: "dev5", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 1}}}},
			{ID: "dev6", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 1}}}},
			{ID: "dev7", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 1}}}},
			{ID: "dev8", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 1}}}},
		},
	}
	cases := []struct {
		name                   string
		allocation             []int32
		expectedCrossNumaCount int
	}{
		{
			name:                   "1,1,1,1,1,1,1,1",
			allocation:             []int32{1, 1, 1, 1, 1, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,1,1,1,1,1",
			allocation:             []int32{2, 1, 1, 1, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,1,1,1,1,1",
			allocation:             []int32{1, 2, 1, 1, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,2,1,1,1,1",
			allocation:             []int32{1, 1, 2, 1, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,1,2,1,1,1",
			allocation:             []int32{1, 1, 1, 2, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,2,1,1,1,1",
			allocation:             []int32{2, 2, 1, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,2,1,1,1",
			allocation:             []int32{2, 1, 2, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,1,2,1,1",
			allocation:             []int32{2, 1, 1, 2, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,1,2,1,1",
			allocation:             []int32{1, 2, 1, 2, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,2,2,1,1",
			allocation:             []int32{1, 1, 2, 2, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,1,1,2,1",
			allocation:             []int32{2, 1, 1, 1, 2, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,1,1,2,1",
			allocation:             []int32{1, 2, 1, 1, 2, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,2,1,2,1",
			allocation:             []int32{1, 1, 2, 1, 2, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,1,2,2,1",
			allocation:             []int32{1, 1, 1, 2, 2, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,1,1,1,2",
			allocation:             []int32{2, 1, 1, 1, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,1,1,1,2",
			allocation:             []int32{1, 2, 1, 1, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,2,1,1,2",
			allocation:             []int32{1, 1, 2, 1, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,1,2,1,2",
			allocation:             []int32{1, 1, 1, 2, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,1,1,2,2",
			allocation:             []int32{1, 1, 1, 1, 2, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "4,1,1,1,1",
			allocation:             []int32{4, 1, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,4,1,1,1",
			allocation:             []int32{1, 4, 1, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,2,2,1,1",
			allocation:             []int32{2, 2, 2, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,4,1,1",
			allocation:             []int32{1, 1, 4, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,2,2,1",
			allocation:             []int32{1, 2, 2, 2, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,1,4,1",
			allocation:             []int32{1, 1, 1, 4, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,2,1,1,2",
			allocation:             []int32{2, 2, 1, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,2,1,2",
			allocation:             []int32{2, 1, 2, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,2,1,2",
			allocation:             []int32{1, 2, 2, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,1,2,2",
			allocation:             []int32{2, 1, 1, 2, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,1,2,2",
			allocation:             []int32{1, 2, 1, 2, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,2,2,2",
			allocation:             []int32{1, 1, 2, 2, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,1,1,4",
			allocation:             []int32{1, 1, 1, 1, 4},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "4,2,1,1",
			allocation:             []int32{4, 2, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,4,1,1",
			allocation:             []int32{2, 4, 1, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "4,1,2,1",
			allocation:             []int32{4, 1, 2, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,4,2,1",
			allocation:             []int32{1, 4, 2, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,4,1",
			allocation:             []int32{2, 1, 4, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,4,1",
			allocation:             []int32{1, 2, 4, 1},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "4,1,1,2",
			allocation:             []int32{4, 1, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,4,1,2",
			allocation:             []int32{1, 4, 1, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,2,2,2",
			allocation:             []int32{2, 2, 2, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,4,2",
			allocation:             []int32{1, 1, 4, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,1,1,4",
			allocation:             []int32{2, 1, 1, 4},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,2,1,4",
			allocation:             []int32{1, 2, 1, 4},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "1,1,2,4",
			allocation:             []int32{1, 1, 2, 4},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "4,2,2",
			allocation:             []int32{4, 2, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,4,2",
			allocation:             []int32{2, 4, 2},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "2,2,4",
			allocation:             []int32{2, 2, 4},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "3,3",
			allocation:             []int32{3, 3},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "4,4",
			allocation:             []int32{4, 4},
			expectedCrossNumaCount: 0,
		},
		{
			name:                   "5,1,1,1",
			allocation:             []int32{5, 1, 1, 1},
			expectedCrossNumaCount: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			crossNumaCount := 0
			availableDevs := []string{}
			for _, d := range plugin.devs {
				availableDevs = append(availableDevs, d.ID)
			}
			for _, size := range tc.allocation {
				request := &pluginapi.PreferredAllocationRequest{
					ContainerRequests: []*pluginapi.ContainerPreferredAllocationRequest{
						{
							AvailableDeviceIDs: availableDevs,
							AllocationSize:     size,
						},
					},
				}
				resp, err := plugin.GetPreferredAllocation(context.Background(), request)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if len(resp.ContainerResponses) != 1 {
					t.Fatalf("expected 1 response, got %d", len(resp.ContainerResponses))
				}
				if len(resp.ContainerResponses[0].DeviceIDs) != int(size) {
					t.Errorf("expected %d device IDs, got %d", size, len(resp.ContainerResponses[0].DeviceIDs))
				}
				usedNuma := map[int64]bool{}
				for _, id := range resp.ContainerResponses[0].DeviceIDs {
					for _, d := range plugin.devs {
						if d.ID == id && d.Topology != nil && len(d.Topology.Nodes) > 0 {
							usedNuma[d.Topology.Nodes[0].ID] = true
						}
					}
				}
				if len(usedNuma) != 1 {
					crossNumaCount += 1
				}

				// Remove used devices from available list, we do not care about order
				for _, devId := range resp.ContainerResponses[0].DeviceIDs {
					for i, availId := range availableDevs {
						if devId == availId {
							availableDevs[i] = availableDevs[len(availableDevs)-1]
							availableDevs = availableDevs[:len(availableDevs)-1]
							break
						}
					}
				}
			}
			if crossNumaCount != tc.expectedCrossNumaCount {
				t.Errorf("expected at most %d cross-NUMA allocations, got %d", tc.expectedCrossNumaCount, crossNumaCount)
			}
		})
	}
}

func TestGetPreferredAllocation_InsufficientDevices(t *testing.T) {
	plugin := &HabanalabsDevicePlugin{
		ResourceManager: stubResourceManager{},
		log:             slog.Default(),
		devs: []*pluginapi.Device{
			{ID: "dev1", Topology: &pluginapi.TopologyInfo{Nodes: []*pluginapi.NUMANode{{ID: 0}}}},
		},
	}
	request := &pluginapi.PreferredAllocationRequest{
		ContainerRequests: []*pluginapi.ContainerPreferredAllocationRequest{
			{
				AvailableDeviceIDs: []string{"dev1"},
				AllocationSize:     2,
			},
		},
	}
	resp, err := plugin.GetPreferredAllocation(context.Background(), request)
	if err == nil {
		t.Fatal("expected error due to insufficient devices, got nil")
	}
	if resp != nil {
		t.Errorf("expected nil response due to error, got %+v", resp)
	}
}
