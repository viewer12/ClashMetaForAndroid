//go:build tsubasa

package profile

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	_ "github.com/metacubex/mihomo/hub/executor"
)

func TestTsubasaRawConfig(t *testing.T) {
	for _, input := range []string{
		"tsubasa://test@example.org:15300?obfs=tls#Test",
		"proxies: [{name: Test, type: tsubasa, server: example.org, port: 15300, password: test}]\nrules: ['MATCH,Test']\n",
	} {
		raw, err := Parse([]byte(input))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := config.ParseRawConfig(raw)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Proxies["Test"] == nil || cfg.Proxies["Test"].Type().String() != "Tsubasa" {
			t.Fatal("missing proxy")
		}
	}
}

func TestTsubasaWithSnellV6(t *testing.T) {
	raw, err := Parse([]byte(`proxies:
  - {name: Home, type: tsubasa, server: example.org, port: 15300, password: test}
  - {name: Work, type: snell, server: example.org, port: 443, version: 6, psk: test-placeholder, udp: true}
rules:
  - MATCH,Work
`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.ParseRawConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	for name, kind := range map[string]C.AdapterType{"Home": C.Tsubasa, "Work": C.Snell} {
		if p := cfg.Proxies[name]; p == nil || p.Type() != kind {
			t.Fatalf("missing or incorrect proxy: %s", name)
		}
	}
}

func TestSnellV6Interop(t *testing.T) {
	psk := os.Getenv("SNELL_V6_TEST_PSK")
	if psk == "" {
		t.Skip("requires a local snell-server v6 on 127.0.0.1:15906")
	}
	testEcho(t, "127.0.0.1", map[string]any{
		"name": "local", "type": "snell", "server": "127.0.0.1", "port": 15906,
		"version": 6, "psk": psk, "udp": true,
	})
}

func TestAndroidTsubasaImport(t *testing.T) {
	data := []byte(`{"v":1,"name":"Android","servers":["example.com:15300-15303","example.org:15300"],"password":"test","obfs":true,"obfsPrefix":"none","fec":true,"paths":4,"wireMtu":1452,"tunMtu":1380,"tunAddr":"10.9.0.2/24"}`)
	cfg, err := Parse([]byte("tsubasa://import/v1/" + base64.RawURLEncoding.EncodeToString(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Proxy) != 1 || cfg.Proxy[0]["obfs"] != "plain" || cfg.Proxy[0]["streams"] != false {
		t.Fatal("invalid Android profile")
	}
	p, err := adapter.ParseProxy(cfg.Proxy[0])
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
}

func TestTsubasaProfiles(t *testing.T) {
	const link = "tsubasa://a%40b:c@[2001:db8::1]:15300?paths=2&fec=true&obfs=tls&ip=10.9.0.5%2F24#Tokyo"
	for _, data := range []string{link, base64.StdEncoding.EncodeToString([]byte(link + "\n" + link))} {
		cfg, err := Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if len(cfg.ProxyGroup) != 1 || cfg.Proxy[0]["password"] != "a@b:c" || cfg.Proxy[0]["server"] != "2001:db8::1" {
			t.Fatal("link did not round trip")
		}
		if data != link && (len(cfg.Proxy) != 2 || cfg.Proxy[1]["name"] != "Tokyo-01") {
			t.Fatal("duplicate subscription name")
		}
		p, err := adapter.ParseProxy(cfg.Proxy[0])
		if err != nil {
			t.Fatal(err)
		}
		if p.Type().String() != "Tsubasa" || p.Addr() != "[2001:db8::1]:15300" || !p.SupportUDP() {
			t.Fatal("invalid adapter")
		}
		p.Close()
	}
	for _, bad := range []string{"tsubasa://secret@host:99999", "tsubasa://secret@host:80?paths=17", "tsubasa://secret@host:80?via=unsupported&transport=tcp", "tsubasa://secret@host:10-100", "tsubasa://secret@host:55-44", "tsubasa://secret@host:42?transport=faketcp", "tsubasa://host:443", "tsubasa://secret@host:80?transport=bad"} {
		cfg, err := Parse([]byte(bad))
		if err == nil {
			_, err = adapter.ParseProxy(cfg.Proxy[0])
		}
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid link accepted or credential leaked")
		}
	}
}

// Run beside tsubasa-tun -mode server -tun-addr 10.9.0.1/24 -fec -obfs -streams.
// Both echo listeners bind to the server's tunnel address, never a public port.
func TestTsubasaInterop(t *testing.T) {
	password := os.Getenv("TSUBASA_TEST_PASSWORD")
	if password == "" {
		t.Skip("requires a local tsubasa-tun server")
	}
	t.Run("direct", func(t *testing.T) {
		testEcho(t, "10.9.0.1", map[string]any{"name": "local", "type": "tsubasa", "server": "127.0.0.1", "port": 15300, "password": password, "obfs": "tls", "paths": 2})
	})
	t.Run("multi-server", func(t *testing.T) {
		data, err := json.Marshal(map[string]any{"v": 1, "name": "Failover", "servers": []string{"127.0.0.1:15299", "127.0.0.1:15300"}, "password": password, "obfs": true, "obfsPrefix": "tls", "fec": true, "paths": 2})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := Parse([]byte("tsubasa://import/v1/" + base64.RawURLEncoding.EncodeToString(data)))
		if err != nil {
			t.Fatal(err)
		}
		testEcho(t, "10.9.0.1", raw.Proxy[0])
	})
	if os.Getenv("TSUBASA_TEST_TCP") != "" {
		for _, transport := range []string{"tcp", "auto"} {
			t.Run(transport, func(t *testing.T) {
				testEcho(t, "10.11.0.1", map[string]any{"name": "local", "type": "tsubasa", "server": "127.0.0.1", "port": 15320, "password": password, "transport": transport, "ip": "10.11.0.2/24", "obfs": "tls"})
			})
		}
	}
	if via := os.Getenv("TSUBASA_TEST_VIA"); via != "" {
		t.Run("relay", func(t *testing.T) {
			raw, err := Parse([]byte("tsubasa://" + url.User(password).String() + "@127.0.0.1:15314-15316?obfs=tls&paths=2&ip=10.10.0.2%2F24&via=" + url.QueryEscape(via)))
			if err != nil {
				t.Fatal(err)
			}
			testEcho(t, "10.10.0.1", raw.Proxy[0])
		})
	}
}

func testEcho(t *testing.T, host string, node map[string]any) {
	addr := netip.MustParseAddr(host)
	ln, err := net.Listen("tcp", host+":0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			defer c.Close()
			io.Copy(c, c)
		}
	}()
	udp, err := net.ListenPacket("udp", host+":0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	go func() {
		buf := make([]byte, 1024)
		n, from, err := udp.ReadFrom(buf)
		if err == nil {
			udp.WriteTo(buf[:n], from)
		}
	}()
	p, err := adapter.ParseProxy(node)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), C.DefaultTCPTimeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	c, err := p.DialContext(ctx, &C.Metadata{NetWork: C.TCP, DstIP: addr, DstPort: uint16(ln.Addr().(*net.TCPAddr).Port)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(deadline)
	const payload = "Tsubasa echo"
	buf := make([]byte, 1024)
	if _, err = c.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	if n, err := io.ReadFull(c, buf[:len(payload)]); err != nil || string(buf[:n]) != payload {
		t.Fatalf("TCP echo: %v", err)
	}
	t.Log("TCP echo passed")
	pc, err := p.ListenPacketContext(ctx, &C.Metadata{NetWork: C.UDP, DstIP: addr, DstPort: uint16(udp.LocalAddr().(*net.UDPAddr).Port)})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	pc.SetDeadline(deadline)
	if _, err = pc.WriteTo([]byte(payload), udp.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	if n, from, err := pc.ReadFrom(buf); err != nil || string(buf[:n]) != payload || from.String() != udp.LocalAddr().String() {
		t.Fatalf("UDP echo: %v", err)
	}
	t.Log("UDP echo passed")
}
