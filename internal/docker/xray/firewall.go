package xray

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"

	"proxydock/internal/docker/xray/accesspolicy"
)

// Use the verified firewall format from 26.12.22 onward. Older cores can
// silently ignore an unknown firewall field and turn a deny into a direct dial.
func (*Codec) FirewallForVersion(config []byte, version string) ([]byte, error) {
	var year, month, day int
	if _, err := fmt.Sscanf(version, "Xray %d.%d.%d", &year, &month, &day); err != nil {
		return nil, fmt.Errorf("无法判断 Xray 防火墙兼容性: %q", version)
	}
	modern := year > 26 || year == 26 && (month > 12 || month == 12 && day >= 22)
	if !json.Valid(config) {
		return nil, fmt.Errorf("配置必须是有效 JSON")
	}
	var root map[string]any
	decoder := json.NewDecoder(bytes.NewReader(config))
	decoder.UseNumber()
	if err := decoder.Decode(&root); err != nil {
		return nil, err
	}
	outs, _ := root["outbounds"].([]any)
	changed := false
	for _, item := range outs {
		out, _ := item.(map[string]any)
		settings, _ := out["settings"].(map[string]any)
		tag, _ := out["tag"].(string)
		switch tag {
		case "private-block", accesspolicy.Prefix + "deny":
			if modern && out["protocol"] == "blackhole" && settings != nil && len(settings) == 0 {
				out["protocol"], out["settings"] = "freedom", accesspolicy.BlockSettings()
				changed = true
			} else if !modern && out["protocol"] == "freedom" && reflect.DeepEqual(settings, accesspolicy.BlockSettings()) {
				out["protocol"], out["settings"] = "blackhole", map[string]any{}
				changed = true
			}
		case "direct", accesspolicy.Prefix + "direct":
			if out["protocol"] != "freedom" {
				continue
			}
			from, to := "finalRules", "firewall"
			if !modern {
				from, to = to, from
			}
			if rules, ok := settings[from]; ok && !hasAnyXrayKey(settings, to) && reflect.DeepEqual(rules, []any{map[string]any{"action": "allow"}}) {
				settings[to] = rules
				delete(settings, from)
				changed = true
			}
		}
		if !modern && out["protocol"] == "freedom" && hasAnyXrayKey(settings, "firewall") {
			return nil, fmt.Errorf("无法安全转换出站 %q 的自定义 firewall 规则，请检查目标 Xray 版本", tag)
		}
	}
	if !changed {
		return config, nil
	}
	return marshalXray(root)
}
