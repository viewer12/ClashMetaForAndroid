package outbound

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"golang.org/x/sys/unix"
)

type TsubasaOption struct {
	BasicOption
	Name       string   `proxy:"name"`
	Server     string   `proxy:"server"`
	Servers    []string `proxy:"servers,omitempty"`
	Port       int      `proxy:"port"`
	Password   string   `proxy:"password"`
	Transport  string   `proxy:"transport,omitempty"`
	Obfs       string   `proxy:"obfs,omitempty"`
	IP         string   `proxy:"ip,omitempty"`
	SNI        string   `proxy:"sni,omitempty"`
	Look       string   `proxy:"look,omitempty"`
	Paths      int      `proxy:"paths,omitempty"`
	MTU        int      `proxy:"mtu,omitempty"`
	TunMTU     int      `proxy:"tun-mtu,omitempty"`
	FEC        bool     `proxy:"fec,omitempty"`
	Streams    bool     `proxy:"streams,omitempty"`
	UDPStreams bool     `proxy:"udp-streams,omitempty"`
	UDP        bool     `proxy:"udp,omitempty"`
	Hop        string   `proxy:"hop,omitempty"`
	Via        string   `proxy:"via,omitempty"`
}

func DefaultTsubasaOption(b BasicOption) TsubasaOption {
	return TsubasaOption{BasicOption: b, Transport: "udp", Obfs: "none", Paths: 1, MTU: 1452, TunMTU: 1380, FEC: true, Streams: true, UDP: true, IP: "10.9.0.2/24", Hop: "0s"}
}

type Tsubasa struct {
	*Base
	option    *TsubasaOption
	endpoints []string
	mu        sync.Mutex
	session   *tsubasaSession
	closed    bool
}

type tsubasaSession struct {
	cancel context.CancelFunc
	ready  chan struct{}
	done   chan struct{}
	proxy  *Socks5
	err    error
}

func NewTsubasa(o TsubasaOption) (*Tsubasa, error) {
	if o.Name == "" || strings.TrimSpace(o.Server) == "" || o.Port < 1 || o.Port > 65535 || strings.TrimSpace(o.Password) == "" {
		return nil, errors.New("tsubasa: invalid name, server, port or password")
	}
	if o.Transport != "udp" && o.Transport != "tcp" && o.Transport != "auto" {
		return nil, errors.New("tsubasa: expected udp, tcp or auto")
	}
	if o.Obfs != "none" && o.Obfs != "tls" && o.Obfs != "plain" {
		return nil, errors.New("tsubasa: expected obfs none, plain or tls")
	}
	if o.MTU < 1 || o.MTU > 65535 || o.TunMTU < 1 || o.TunMTU > 65535 {
		return nil, errors.New("tsubasa: invalid MTU")
	}
	if o.Paths < 1 || o.Paths > 16 {
		return nil, errors.New("tsubasa: paths must be 1-16")
	}
	if ip, err := netip.ParsePrefix(o.IP); err != nil || !ip.Addr().Is4() {
		return nil, errors.New("tsubasa: ip must be an IPv4 prefix")
	}
	if hop, err := time.ParseDuration(o.Hop); err != nil || hop < 0 {
		return nil, errors.New("tsubasa: invalid hop duration")
	}
	if o.Look != "" && (o.SNI == "" || o.Obfs != "none" || !(o.Look == "quic" && o.Transport == "udp" || o.Look == "tls" && o.Transport == "tcp")) {
		return nil, errors.New("tsubasa: look needs matching transport, sni and no obfs")
	}
	if o.DialerProxy != "" {
		return nil, errors.New("tsubasa: chaining is not supported")
	}
	if o.Via != "" && (o.Transport != "udp" || o.Via == o.Password) {
		return nil, errors.New("tsubasa: via requires UDP and a distinct relay password")
	}
	endpoints, err := o.endpoints()
	if err != nil {
		return nil, err
	}
	return &Tsubasa{endpoints: endpoints, Base: NewBase(BaseOption{Name: o.Name, Addr: net.JoinHostPort(o.Server, strconv.Itoa(o.Port)), Type: C.Tsubasa, ProviderName: o.ProviderName, UDP: o.UDP}), option: &o}, nil
}

func (o *TsubasaOption) endpoints() ([]string, error) {
	if len(o.Servers) == 0 {
		return []string{net.JoinHostPort(o.Server, strconv.Itoa(o.Port))}, nil
	}
	var addresses []string
	for _, server := range o.Servers {
		host, ports, err := net.SplitHostPort(server)
		if err != nil || host == "" {
			return nil, errors.New("tsubasa: invalid server endpoint")
		}
		first, last, span := strings.Cut(ports, "-")
		if !span {
			last = first
		}
		lo, e1 := strconv.Atoi(first)
		hi, e2 := strconv.Atoi(last)
		if e1 != nil || e2 != nil || lo < 1 || hi > 65535 || lo > hi || hi-lo+1 > 64-len(addresses) {
			return nil, errors.New("tsubasa: invalid port range or more than 64 endpoints")
		}
		for port := lo; port <= hi; port++ {
			addresses = append(addresses, net.JoinHostPort(host, strconv.Itoa(port)))
		}
	}
	if len(addresses) > 1 && o.Transport != "udp" {
		return nil, errors.New("tsubasa: multiple endpoints require UDP")
	}
	return addresses, nil
}

func (o *TsubasaOption) config(servers []string) string {
	prefix := "none"
	if o.Obfs == "tls" {
		prefix = "tls"
	}
	sni, lookName := o.SNI, ""
	if o.Look != "" {
		sni, lookName = "", o.SNI
	}
	return fmt.Sprintf(`%q
socks-listen = "127.0.0.1:0"
server = [%s]
password = %q
transport = %q
tcp-sni = %q
look = %q
look-name = %q
tun-addr = %q
mtu = %d
tun-mtu = %d
paths = %d
hop = %q
[fec]
enabled = %t
[obfs]
enabled = %t
prefix = %q
[streams]
tcp = %t
udp = %t
`, o.Via, strings.Join(servers, ","), o.Password, o.Transport, sni, o.Look, lookName, o.IP, o.MTU, o.TunMTU, o.Paths, o.Hop, o.FEC, o.Obfs != "none", prefix, o.Streams, o.UDPStreams)
}

// Android's VPN belongs to this process. A private socket pair lets the child
// request the same socket hook as a native outbound, even on path changes.
func protectTsubasaSockets(control *os.File) {
	defer control.Close()
	data := make([]byte, 1)
	oob := make([]byte, unix.CmsgSpace(4))
	for {
		n, size, _, _, err := unix.Recvmsg(int(control.Fd()), data, oob, unix.MSG_CMSG_CLOEXEC)
		if err == syscall.EINTR {
			continue
		}
		if err != nil || n != 1 {
			return
		}
		msgs, err := unix.ParseSocketControlMessage(oob[:size])
		if err != nil || len(msgs) != 1 {
			return
		}
		fds, err := unix.ParseUnixRights(&msgs[0])
		if err != nil || len(fds) != 1 {
			return
		}
		socket := os.NewFile(uintptr(fds[0]), "tsubasa")
		raw, err := socket.SyscallConn()
		if err == nil && dialer.DefaultSocketHook != nil {
			err = dialer.DefaultSocketHook("", "", raw)
		}
		socket.Close()
		if err != nil {
			return
		}
		if _, err = control.Write([]byte{1}); err != nil {
			return
		}
	}
}

// Starting a whole subscription simultaneously would exhaust Android memory.
var tsubasaSlots = make(chan struct{}, 4)

func (s *tsubasaSession) run(ctx context.Context, o *TsubasaOption, endpoints []string) {
	defer close(s.done)
	defer func() {
		if s.err != nil {
			close(s.ready)
		}
	}()
	select {
	case tsubasaSlots <- struct{}{}:
		defer func() {
			if s.err != nil {
				<-tsubasaSlots
			}
		}()
	case <-ctx.Done():
		s.err = ctx.Err()
		return
	}
	var servers []string
	resolved := make(map[string]netip.Addr)
	for _, endpoint := range endpoints {
		host, port, _ := net.SplitHostPort(endpoint)
		ip, ok := resolved[host]
		if !ok {
			var err error
			ip, err = resolver.ResolveIPWithResolver(ctx, host, resolver.ProxyServerHostResolver)
			if err != nil {
				continue
			}
			resolved[host] = ip
		}
		servers = append(servers, strconv.Quote(net.JoinHostPort(ip.String(), port)))
	}
	if len(servers) == 0 {
		s.err = errors.New("tsubasa: no resolvable servers")
		return
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		s.err = err
		return
	}
	parent := os.NewFile(uintptr(pair[0]), "parent")
	child := os.NewFile(uintptr(pair[1]), "child")
	cmd := exec.CommandContext(ctx, os.Getenv("CMFA_YAMABIKO"))
	cmd.ExtraFiles = []*os.File{child}
	cmd.Stdin = strings.NewReader(o.config(servers))
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	child.Close()
	if err != nil {
		parent.Close()
		s.err = fmt.Errorf("tsubasa: start proxy: %w", err)
		return
	}
	go protectTsubasaSockets(parent)
	defer cmd.Wait()
	defer s.cancel()
	var addr, key string
	if _, err = fmt.Fscan(bufio.NewReader(stdout), &addr, &key); err != nil {
		s.err = errors.New("tsubasa: handshake failed; check server, password and transport")
		return
	}
	endpoint, err := netip.ParseAddrPort(addr)
	if err != nil || !endpoint.Addr().IsLoopback() || endpoint.Port() == 0 || key == "" {
		s.err = errors.New("tsubasa: invalid local endpoint")
		return
	}
	s.proxy, s.err = NewSocks5(Socks5Option{Name: o.Name, Server: endpoint.Addr().String(), Port: int(endpoint.Port()), UserName: "client", Password: key, UDP: o.UDP, BasicOption: BasicOption{ProviderName: o.ProviderName}})
	if s.err != nil {
		return
	}
	close(s.ready)
	<-tsubasaSlots
	io.Copy(io.Discard, stdout)
}

func (t *Tsubasa) client(ctx context.Context) (*Socks5, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil, net.ErrClosed
	}
	if t.session != nil {
		select {
		case <-t.session.done:
			t.session = nil
		default:
		}
	}
	if t.session == nil {
		life, cancel := context.WithCancel(context.Background())
		t.session = &tsubasaSession{cancel: cancel, ready: make(chan struct{}), done: make(chan struct{})}
		go t.session.run(life, t.option, t.endpoints)
	}
	s := t.session
	t.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.ready:
		return s.proxy, s.err
	}
}

func (t *Tsubasa) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	proxy, err := t.client(ctx)
	if err != nil {
		return nil, err
	}
	return proxy.DialContext(ctx, m)
}

func (t *Tsubasa) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	proxy, err := t.client(ctx)
	if err != nil {
		return nil, err
	}
	return proxy.ListenPacketContext(ctx, m)
}

func (t *Tsubasa) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	if t.session != nil {
		t.session.cancel()
	}
	return nil
}
