package xray

import (
	"encoding/json"
	"reflect"
	"testing"

	"proxydock/internal/docker/model"
)

func TestFlatVLESSOutbounds(t *testing.T) {
	node := model.Node{
		InboundTag: "docker-one", Server: "example.com", Port: 443, SNI: "example.com",
		Target: "example.com:443", UUID: "39804e31-e9e3-4a00-99bf-caaa930868eb", UserName: "one",
		XrayFallbackGuard: true, XrayFallbackPort: 62000,
	}
	peer := model.LandingPeer{Server: "landing.example.com", Port: 8443, UUID: "43430b99-fd11-41fa-ad91-df736c72177a"}
	codec := New()
	client, err := codec.RenderClient(node)
	if err != nil {
		t.Fatal(err)
	}
	checkVLESSOutbound(t, client, "proxy", node.Server, node.Port, node.UUID)

	node.RelayLinks = []model.RelayLink{{
		Name: "relay", Enabled: true, UserName: "relay-user",
		UUID: "c9be144c-1a10-4bc4-931e-65a14d59a118", Upstream: peer,
	}}
	server, err := codec.RenderServer(node)
	if err != nil {
		t.Fatal(err)
	}
	checkVLESSOutbound(t, server, model.RelayOutboundTag("relay"), peer.Server, peer.Port, peer.UUID)
}

func checkVLESSOutbound(t *testing.T, config []byte, tag, address string, port int, id string) {
	t.Helper()
	var root struct {
		Outbounds []struct {
			Tag      string
			Protocol string
			Settings map[string]any
		}
	}
	if err := json.Unmarshal(config, &root); err != nil {
		t.Fatal(err)
	}
	for _, out := range root.Outbounds {
		if out.Tag == tag && out.Protocol == "vless" {
			want := map[string]any{"address": address, "port": float64(port), "id": id, "encryption": "none", "flow": model.VisionFlow}
			if !reflect.DeepEqual(out.Settings, want) {
				t.Fatalf("%s settings = %v, want %v", tag, out.Settings, want)
			}
			return
		}
	}
	t.Fatalf("missing VLESS outbound %q", tag)
}
