package main

import (
	"encoding/json"
	"testing"
)

func TestOutboundRoute(t *testing.T) {
	batch, err := parse(testLink)
	if err != nil {
		t.Fatal(err)
	}
	n := batch.Nodes[0]
	for _, name := range []string{"", "pdp_ip2", "cellular0"} {
		raw, err := routedConfig(n, networkRoute{Interface: name})
		if err != nil {
			t.Fatal(err)
		}
		var v struct {
			Outbounds []struct {
				StreamSettings struct{ Sockopt map[string]string }
			}
		}
		if err := json.Unmarshal(raw, &v); err != nil || len(v.Outbounds) != 1 {
			t.Fatal("expected one VLESS outbound")
		}
		opt := v.Outbounds[0].StreamSettings.Sockopt
		if opt["interface"] != name || (name == "" && opt != nil) {
			t.Fatal("unexpected route")
		}
	}
	if _, err := routedConfig(n, networkRoute{Interface: "bad/name"}); err == nil {
		t.Fatal("invalid interface")
	}
	defer shutdown()
	normal := networkRoute{Generation: 1}
	a, err := getEngine(n, normal)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := getEngine(n, normal); err != nil || b != a {
		t.Fatal("same path must reuse")
	}
	if _, err := startMedia(a.Instance); err != nil {
		t.Fatal(err)
	}
	next := networkRoute{Generation: 2}
	if _, err := getEngine(n, next); err == nil || state.active != a || state.media == nil {
		t.Fatal("active media interrupted")
	}
	stopMedia()
	b, err := getEngine(n, next)
	if err != nil || b == a {
		t.Fatal("stale path")
	}
	c, err := getEngine(n, networkRoute{Interface: "pdp_ip1", Generation: 2})
	if err != nil || c == b {
		t.Fatal("mode switch failed")
	}
}
