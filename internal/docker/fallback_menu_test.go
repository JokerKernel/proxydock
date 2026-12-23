package docker

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"proxydock/internal/docker/model"
)

func TestFallbackGuardMenu(t *testing.T) {
	ctx := context.Background()
	m, f := fallbackDeployment(t, networkPublish, true)
	var out bytes.Buffer
	f.calls = nil
	if err := m.modifyMenu(ctx, newUI(strings.NewReader("6\n1\n2\n1\n0\n0\n"), &out)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"6   回落防护设置", "严格模式 [关闭]", "HTTP Host 限制 [关闭]", "严格模式 [开启]", "HTTP Host 限制 [开启]"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q: %s", want, out.String())
		}
	}
	s, _, err := m.managedConfig()
	if err != nil || s.Node.XrayFallbackExactDomain || !s.Node.XrayFallbackHTTPDomain {
		t.Fatalf("incorrect flags: %v", err)
	}
	restarts, checks := 0, 0
	for _, call := range f.calls {
		if contains(call, "restart") {
			restarts++
		}
		if contains(call, "-test") {
			checks++
		}
	}
	if restarts != 3 || checks != 3 {
		t.Fatalf("restarts=%d checks=%d", restarts, checks)
	}
	m, _ = deployed(t)
	out.Reset()
	if err := m.modifyMenu(ctx, newUI(strings.NewReader("0\n"), &out)); err != nil || strings.Contains(out.String(), "回落防护设置") {
		t.Fatalf("standard menu: %v %s", err, out.String())
	}
	if err := m.PatchSetting(ctx, "fallback-exact-domain", "on"); err == nil {
		t.Fatal("unguarded node accepted")
	}
}

func TestFallbackGuardIndependentUpdates(t *testing.T) {
	ctx := context.Background()
	m, _ := fallbackDeployment(t, networkPublish, true)
	if err := m.SetPolicy(ctx, model.AccessPolicy{Mode: model.AccessModeWhitelist, Whitelist: []model.AccessEntry{{Type: "domain", Value: "example.org"}}}); err != nil {
		t.Fatal(err)
	}
	root := configRoot(t, readFile(t, m.paths.Config()))
	root["custom"] = "keep"
	if err := m.ApplyEdited(ctx, rootBytes(t, root)); err != nil {
		t.Fatal(err)
	}
	before, raw, err := m.managedConfig()
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		key, value   string
		strict, http bool
	}{
		{"fallback-http-domain", "on", false, true},
		{"fallback-exact-domain", "on", true, true},
		{"fallback-http-domain", "off", true, false},
		{"fallback-exact-domain", "off", false, false},
	} {
		if err := m.PatchSetting(ctx, step.key, step.value); err != nil {
			t.Fatal(err)
		}
		s, b, err := m.managedConfig()
		if err != nil {
			t.Fatal(err)
		}
		if s.Node.XrayFallbackExactDomain != step.strict || s.Node.XrayFallbackHTTPDomain != step.http || s.Node.UUID != before.Node.UUID {
			t.Fatalf("bad state after %+v", step)
		}
		cfg := configRoot(t, b)
		sniff := editedInbound(t, cfg, "fallback-in")["sniffing"].(map[string]any)
		overrides := []any{"tls"}
		domain := "domain:" + s.Node.SNI
		if step.strict {
			domain = "full:" + s.Node.SNI
		}
		protocols := []any{nil}
		if step.http {
			overrides = []any{"http", "tls"}
			protocols = []any{[]any{"tls"}, []any{"http"}}
		}
		if !reflect.DeepEqual(sniff["destOverride"], overrides) {
			t.Fatalf("bad sniffing %v", sniff)
		}
		seen := 0
		for _, item := range cfg["routing"].(map[string]any)["rules"].([]any) {
			r := item.(map[string]any)
			if r["outboundTag"] != "fallback-out" {
				continue
			}
			if seen >= len(protocols) || !reflect.DeepEqual(r["protocol"], protocols[seen]) || !reflect.DeepEqual(r["domain"], []any{domain}) {
				t.Fatalf("unexpected route %v", r)
			}
			seen++
		}
		if seen != len(protocols) {
			t.Fatal("missing fallback rule")
		}
	}
	if !sameJSON(raw, readFile(t, m.paths.Config())) {
		t.Fatal("toggle cycle changed unrelated settings")
	}
}

func TestFallbackGuardRollback(t *testing.T) {
	m, f := fallbackDeployment(t, networkPublish, true)
	before := managedSnapshots(t, m)
	backups, _ := os.ReadDir(m.paths.Backups())
	f.healthFailures = 1
	if err := m.PatchSetting(context.Background(), "fallback-http-domain", "on"); err == nil {
		t.Fatal("failed health check accepted")
	}
	if !reflect.DeepEqual(before, managedSnapshots(t, m)) || !f.container.State.Running {
		t.Fatal("rollback failed")
	}
	after, _ := os.ReadDir(m.paths.Backups())
	if len(after) != len(backups)+1 {
		t.Fatal("missing backup")
	}
}

func TestFallbackGuardLegacyAndCustomRules(t *testing.T) {
	m, _ := fallbackDeployment(t, networkPublish, true)
	state, b, err := m.managedConfig()
	if err != nil {
		t.Fatal(err)
	}
	n := state.Node
	root := configRoot(t, b)
	rules := root["routing"].(map[string]any)["rules"].([]any)
	allow := rules[0].(map[string]any)
	allow["domain"] = []any{n.SNI}
	allow["outboundTag"] = "direct"
	next := n
	next.XrayFallbackHTTPDomain = true
	updated, err := m.codec.PatchFallbackPolicy(rootBytes(t, root), n, next)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(updated, []byte("domain:"+n.SNI)) != 2 {
		t.Fatal("legacy rules not upgraded")
	}
	reset := next
	reset.SNI = "other.example.org"
	reset.Target = reset.SNI + ":443"
	updated, err = m.codec.PatchServer(updated, next, reset, true)
	if err != nil || bytes.Count(updated, []byte("domain:"+reset.SNI)) != 2 {
		t.Fatalf("SNI reset: %v", err)
	}
	allow["port"] = "443"
	if _, err = m.codec.PatchFallbackPolicy(rootBytes(t, root), n, next); err == nil {
		t.Fatal("custom fallback rule overwritten")
	}
}
