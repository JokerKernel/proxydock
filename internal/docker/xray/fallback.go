package xray

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"proxydock/internal/docker/model"
)

// Replace only the managed fallback rule group, keeping its position among
// policy, relay and user rules. Refuse to overwrite a customized group.
func (*Codec) PatchFallbackPolicy(config []byte, old, next model.Node) ([]byte, error) {
	if old.IsTLS() || !old.XrayFallbackGuard {
		return nil, fmt.Errorf("未启用 REALITY 回落防护")
	}
	if old.XrayFallbackHTTPDomain == next.XrayFallbackHTTPDomain && old.XrayFallbackExactDomain == next.XrayFallbackExactDomain {
		return config, nil
	}
	var root map[string]any
	d := json.NewDecoder(bytes.NewReader(config))
	d.UseNumber()
	if err := d.Decode(&root); err != nil {
		return nil, err
	}
	in, err := xrayInbound(root, fallbackGuardInboundTag)
	if err != nil {
		return nil, err
	}
	sniff, err := xrayChildObject(in, "sniffing", "回落入站 sniffing")
	if err != nil {
		return nil, err
	}
	overrides, err := normalizeXrayValue(fallbackOverrides(old))
	if err != nil {
		return nil, err
	}
	if in["protocol"] != "tunnel" || sniff["enabled"] != true || sniff["routeOnly"] != true || !reflect.DeepEqual(sniff["destOverride"], overrides) {
		return nil, fmt.Errorf("回落入站嗅探设置与受管配置不一致，无法安全修改")
	}
	routing, err := xrayChildObject(root, "routing", "Xray routing")
	if err != nil {
		return nil, err
	}
	rules, err := xrayObjectList(routing, "rules", "Xray routing.rules")
	if err != nil {
		return nil, err
	}
	start, count := -1, 0
	for i, r := range rules {
		if xrayStringListContains(r["inboundTag"], fallbackGuardInboundTag) {
			if start < 0 {
				start = i
			}
			count++
		}
	}
	expected := fallbackRules(old)
	replacement := fallbackRules(next)
	if count != len(expected) || start+count > len(rules) {
		return nil, fmt.Errorf("回落路由数量异常，无法安全修改")
	}
	// Older configurations used the direct outbound and bare SNI.
	if rules[start]["outboundTag"] == "direct" {
		for i := range expected[:len(expected)-1] {
			expected[i].OutboundTag = "direct"
		}
		for i := range replacement[:len(replacement)-1] {
			replacement[i].OutboundTag = "direct"
		}
	}
	if !old.XrayFallbackExactDomain && xrayStringListContains(rules[start]["domain"], old.SNI) {
		for i := range expected[:len(expected)-1] {
			expected[i].Domain = []string{old.SNI}
		}
	}
	want, err := normalizeXrayValue(expected)
	if err != nil {
		return nil, err
	}
	raw := routing["rules"].([]any)
	if !reflect.DeepEqual(raw[start:start+count], want) {
		return nil, fmt.Errorf("回落路由已自定义或顺序异常，无法安全修改")
	}
	updated, err := normalizeXrayValue(replacement)
	if err != nil {
		return nil, err
	}
	sniff["destOverride"] = fallbackOverrides(next)
	routing["rules"] = slices.Replace(raw, start, start+count, updated.([]any)...)
	return marshalXray(root)
}
