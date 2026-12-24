package convert

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"strings"
)

func parseTsubasa(line string, names map[string]int) map[string]any {
	const prefix = "tsubasa://import/v1/"
	if strings.HasPrefix(line, prefix) {
		return parseTsubasaImport(strings.TrimPrefix(line, prefix), names)
	}
	u, err := url.Parse(line)
	if err != nil || u.Hostname() == "" || u.Port() == "" || u.User == nil || u.Path != "" {
		return nil
	}
	password := u.User.Username()
	if suffix, ok := u.User.Password(); ok {
		password += ":" + suffix
	}
	if password == "" {
		return nil
	}
	name := u.Fragment
	if name == "" {
		name = u.Host
	}
	node := map[string]any{"name": uniqueName(names, name), "type": "tsubasa", "server": u.Hostname(), "port": u.Port(), "password": password}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || query.Has("via") {
		return nil
	}
	for _, key := range []string{"fec", "streams", "udp-streams"} {
		if query.Has(key) {
			value, err := strconv.ParseBool(query.Get(key))
			if err != nil {
				return nil
			}
			node[key] = value
		}
	}
	for _, key := range []string{"transport", "obfs", "ip", "sni", "paths", "hop", "look", "mtu", "tun-mtu"} {
		if value := query.Get(key); value != "" {
			node[key] = value
		}
	}
	for _, key := range []string{"transport", "look", "obfs"} {
		if value, ok := node[key].(string); ok {
			node[key] = strings.ToLower(value)
		}
	}
	return node
}

// Android import/v1 wraps the endpoint and tunnel settings in base64url JSON.
// VPN-wide settings (routes, DNS, etc.) remain under Clash's control.
func parseTsubasaImport(payload string, names map[string]int) map[string]any {
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(payload, "="))
	var cfg struct {
		V                                              int
		Name, Password, Transport, ObfsPrefix, TunAddr string
		Servers                                        []string
		Paths, WireMTU, TunMTU, HopSeconds             int
		FEC, Obfs                                      bool
	}
	if err != nil || json.Unmarshal(data, &cfg) != nil || cfg.V != 1 || len(cfg.Servers) != 1 || cfg.Password == "" || cfg.HopSeconds < 0 {
		return nil
	}
	host, port, err := net.SplitHostPort(cfg.Servers[0])
	if err != nil || host == "" {
		return nil
	}
	if cfg.Name == "" {
		cfg.Name = cfg.Servers[0]
	}
	node := map[string]any{"name": uniqueName(names, cfg.Name), "type": "tsubasa", "server": host, "port": port, "password": cfg.Password, "fec": cfg.FEC, "streams": false}
	if cfg.Obfs {
		switch cfg.ObfsPrefix {
		case "none", "":
			node["obfs"] = "plain"
		case "tls":
			node["obfs"] = "tls"
		default:
			return nil
		}
	}
	if cfg.Transport != "" {
		node["transport"] = cfg.Transport
	}
	if cfg.TunAddr != "" {
		node["ip"] = cfg.TunAddr
	}
	if cfg.HopSeconds > 0 {
		node["hop"] = strconv.Itoa(cfg.HopSeconds) + "s"
	}
	for k, v := range map[string]int{"paths": cfg.Paths, "mtu": cfg.WireMTU, "tun-mtu": cfg.TunMTU} {
		if v != 0 {
			node[k] = v
		}
	}
	return node
}
