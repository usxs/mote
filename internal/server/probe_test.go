package server

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCFServerToServer(t *testing.T) {
	raw := map[string]any{
		"id": "abc", "name": "NetCup 1o", "region": "DE", "server_group": "Default",
		"last_updated": float64(time.Now().UnixMilli()), "is_online": nil,
		"cpu": 0.4, "ram_used": 622.0, "ram_total": 967.0,
		"disk_used": 7373.0, "disk_total": 30063.0,
		"net_in_speed": 6137.0, "net_out_speed": 3261.0,
		"ping_ct": 222.0, "ping_cu": 209.0, "ping_cm": 276.0, "ping_bd": false,
	}
	server := cfServerToServer(raw)
	if !server.Online {
		t.Fatalf("expected recent server to be online")
	}
	if server.Name != "NetCup 1o" || server.Region != "DE" || server.Group != "Default" {
		t.Fatalf("unexpected identity: %+v", server)
	}
	if server.CPU != 0.4 || server.MemTotal != 967 || server.DiskTotal != 30063 {
		t.Fatalf("unexpected metrics: %+v", server)
	}
	if len(server.Pings) != 3 {
		t.Fatalf("expected 3 numeric pings, got %+v", server.Pings)
	}
	raw["is_online"] = true
	if !cfServerToServer(raw).Online {
		t.Fatalf("explicit is_online=true should win")
	}
	raw["is_online"] = false
	if cfServerToServer(raw).Online {
		t.Fatalf("explicit is_online=false should win")
	}
	raw["last_updated"] = float64(time.Now().Add(-10 * time.Minute).UnixMilli())
	delete(raw, "is_online")
	if cfServerToServer(raw).Online {
		t.Fatalf("stale server should be offline")
	}
}

func TestMinimalNodeToServer(t *testing.T) {
	raw := map[string]any{
		"id": "n1", "name": "node", "country": "JP", "group": "g1", "online": true,
		"last_seen": float64(1700000000),
		"metrics": map[string]any{
			"cpu": 12.5, "load": []any{0.8, 0.4},
			"mem_used": float64(8 * 1024 * 1024 * 1024), "mem_total": float64(16 * 1024 * 1024 * 1024),
			"disk_used": float64(100 * 1024 * 1024 * 1024), "disk_total": float64(200 * 1024 * 1024 * 1024),
			"net_rx": 1024.0, "net_tx": 2048.0, "uptime": 3600.0,
		},
	}
	server := minimalNodeToServer(raw)
	if !server.Online || server.Load != 0.8 || server.MemTotal != 16384 || server.DiskTotal != 204800 {
		t.Fatalf("unexpected minimal mapping: %+v", server)
	}
	if server.LastUpdated != 1700000000000 {
		t.Fatalf("unexpected last updated: %d", server.LastUpdated)
	}
}

func TestProbeToMB(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{0, 0}, {622, 622}, {967, 967}, {3_000_000, 3}, {8 * 1024 * 1024 * 1024, 8192},
	}
	for _, tc := range cases {
		got := probeToMB(tc.in)
		if math.Abs(got-tc.want) > 1 {
			t.Fatalf("probeToMB(%v) = %v, want ~%v", tc.in, got, tc.want)
		}
	}
}

func TestFetchProbeCFAndMinimal(t *testing.T) {
	cf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/servers" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"servers": []any{map[string]any{
				"id": 1, "name": "s1", "region": "US", "server_group": "g",
				"last_updated": time.Now().UnixMilli(), "cpu": 1.5,
				"ram_used": 1, "ram_total": 2, "disk_used": 3, "disk_total": 4,
				"net_in_speed": 5, "net_out_speed": 6, "ping_ct": 42,
			}},
		})
	}))
	defer cf.Close()

	result, err := fetchProbe(context.Background(), ProbeConfig{Enabled: true, Provider: "cf", URL: cf.URL})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Servers) != 1 || result.Stats.Online != 1 || result.Stats.Total != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Servers[0].ID != "1" || result.Servers[0].Pings[0].MS != 42 {
		t.Fatalf("unexpected server: %+v", result.Servers[0])
	}

	minimal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/nodes" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"nodes":[{"id":"n","name":"m","online":true,"last_seen":1700000000,"metrics":{"cpu":3,"load":[0.5],"mem_used":1048576,"mem_total":2097152,"disk_used":1,"disk_total":2,"net_rx":7,"net_tx":8}}]}`))
	}))
	defer minimal.Close()
	result, err = fetchProbe(context.Background(), ProbeConfig{Enabled: true, Provider: "minimal", URL: minimal.URL})
	if err != nil {
		t.Fatal(err)
	}
	if result.Servers[0].MemTotal != 2 || result.Servers[0].Load != 0.5 {
		t.Fatalf("unexpected minimal result: %+v", result.Servers[0])
	}
}

func TestFetchProbeErrors(t *testing.T) {
	if _, err := fetchProbe(context.Background(), ProbeConfig{Enabled: true, Provider: "cf", URL: "http://127.0.0.1:1"}); err == nil {
		t.Fatal("expected connection error")
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	if _, err := fetchProbe(context.Background(), ProbeConfig{Enabled: true, Provider: "cf", URL: bad.URL}); err == nil {
		t.Fatal("expected status error")
	}
}
