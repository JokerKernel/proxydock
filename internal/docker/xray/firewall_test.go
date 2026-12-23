package xray

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"proxydock/internal/docker/model"
)

func TestFirewallCompatibility(t *testing.T) {
	codec := New()
	n := model.Node{InboundTag: "main", AccessPolicy: model.AccessPolicy{
		Mode:      model.AccessModeWhitelist,
		Whitelist: []model.AccessEntry{{Type: "domain", Value: "example.com"}},
	}}
	server, err := codec.RenderServer(n)
	if err != nil {
		t.Fatal(err)
	}
	client, err := codec.RenderClient(n)
	if err != nil {
		t.Fatal(err)
	}
	for name, config := range map[string][]byte{"server": server, "client": client} {
		t.Run(name, func(t *testing.T) {
			var root struct {
				Outbounds []struct {
					Tag, Protocol string
					Settings      map[string]any
				}
			}
			if err := json.Unmarshal(config, &root); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"private-block": "block"}
			if name == "server" {
				want["access-deny"] = "block"
				want["access-direct"] = "allow"
				want["direct"] = "allow"
			}
			for _, o := range root.Outbounds {
				if action, ok := want[o.Tag]; ok {
					if o.Protocol != "freedom" || !reflect.DeepEqual(o.Settings["firewall"], []any{map[string]any{"action": action}}) {
						t.Fatalf("bad %s: %+v", o.Tag, o)
					}
					delete(want, o.Tag)
				}
			}
			if len(want) > 0 {
				t.Fatalf("missing %v", want)
			}
			legacy, err := codec.FirewallForVersion(config, "Xray 26.4.1")
			if err != nil || bytes.Contains(legacy, []byte(`"firewall"`)) || !bytes.Contains(legacy, []byte(`"blackhole"`)) {
				t.Fatalf("legacy conversion: %v", err)
			}
			restored, err := codec.FirewallForVersion(legacy, "Xray 26.12.22 Custom")
			if err != nil || !bytes.Equal(config, restored) {
				t.Fatalf("round trip: %v", err)
			}
		})
	}
}

func TestCustomFirewallPreserved(t *testing.T) {
	config := []byte(`{"outbounds":[{"protocol":"freedom","tag":"direct","settings":{"firewall":[{"action":"allow","network":"tcp"},{"action":"block"}]}}]}`)
	codec := New()
	if _, err := codec.FirewallForVersion(config, "Xray 26.4.1"); err == nil {
		t.Fatal("unsafe downgrade accepted")
	}
	patched, err := codec.PatchOutboundIPStrategy(config, model.OutboundIPIPv4Only)
	if err != nil {
		t.Fatal(err)
	}
	_, out, err := parseDirectFreedomOutbound(patched, "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(out["settings"].(map[string]any)["firewall"].([]any)) != 2 {
		t.Fatal("custom firewall changed")
	}
}
