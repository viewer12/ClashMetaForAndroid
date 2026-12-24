package profile

import (
	"bytes"
	"errors"

	"github.com/metacubex/mihomo/common/convert"
	"github.com/metacubex/mihomo/config"
)

func Parse(data []byte) (*config.RawConfig, error) {
	decoded := bytes.TrimSpace(convert.DecodeBase64(bytes.TrimSpace(data)))
	if !bytes.HasPrefix(decoded, []byte("tsubasa://")) {
		return config.UnmarshalRawConfig(data)
	}
	nodes, err := convert.ConvertsV2Ray(decoded)
	if err != nil || len(nodes) == 0 {
		return nil, errors.New("invalid Tsubasa link or build without Tsubasa support")
	}
	names := make([]string, 0, len(nodes))
	for _, node := range nodes {
		name, ok := node["name"].(string)
		if !ok || name == "" {
			return nil, errors.New("invalid subscription node name")
		}
		names = append(names, name)
	}
	cfg := config.DefaultRawConfig()
	cfg.Proxy = nodes
	cfg.ProxyGroup = []map[string]any{{"name": "Tsubasa select", "type": "select", "proxies": names}}
	cfg.Rule = []string{"MATCH,Tsubasa select"}
	return cfg, nil
}
