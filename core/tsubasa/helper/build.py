"""Build a standalone, noncommercial Yamabiko SOCKS executable, not a Go library."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

version = "v1.310.35-0.20261223165909-ea74a17ad383"
module = "github.com/AFK-in-RL/yamabiko@" + version
go = os.environ.get("YAMABIKO_GO", "go")
env = dict(os.environ, GOTOOLCHAIN="go1.27.5")
info = json.loads(subprocess.check_output([go, "mod", "download", "-json", module], env=env))
if info["Sum"] != "h1:vJa8L0YbLAOb9yyHqTS5shLIKKyNZAmrNY6ThCFUdjs=":
    sys.exit("Unexpected Yamabiko source checksum")


def replace(file, before, after):
    path = src / "internal" / file
    text = path.read_text()
    if before not in text:
        sys.exit("Incompatible upstream: " + file)
    path.chmod(0o644)
    path.write_text(text.replace(before, after))


with tempfile.TemporaryDirectory() as temp:
    src = Path(temp) / "yamabiko"
    shutil.copytree(info["Dir"], src)
    for directory in [src, src / "cmd"]:
        directory.chmod(0o755)
    shutil.copytree(Path(__file__).parent, src / "cmd" / "mobile-proxy")
    # Other Android apps share loopback. Never exempt them from authentication.
    replace("socks/socks.go", "if ip.IsLoopback() {\n\t\treturn true, false",
            "if ip.IsLoopback() {\n\t\treturn true, true")
    replace("yamabiko/configvalidate.go", "if addr != \"\" {\n\t\t\tif err := validateListenAddress",
            'if key == "socks-listen" && addr == "127.0.0.1:0" { continue }; '
            'if addr != "" {\n\t\t\tif err := validateListenAddress')
    replace("yamabiko/proxy.go", 'import (', 'import (\n "syscall"')
    replace("yamabiko/proxy.go", 'func RunProxy(',
            'var RelayPassword string\nvar SocketControl func(string,string,syscall.RawConn) error\n\nfunc RunProxy(')
    replace("yamabiko/proxy.go", "return runSocksMode(",
            "pre.cfg.Control = SocketControl\n return runSocksMode(")
    # Leave room for the TCP handshake within Mihomo's five-second dial budget.
    replace("yamabiko/socksmode.go", "case <-time.After(8 * time.Second):",
            "case <-time.After(2 * time.Second):")
    replace("yamabiko/socksmode.go", "relay.StreamDialer(addrs[0].String(), tlsConf)",
            "relay.StreamDialerControl(addrs[0].String(), tlsConf, cfg.Control)")
    replace("yamabiko/socksmode.go", 'client = relay.NewPacketClient(app, addrs, cfg, doc.Dur("keepalive", 15*time.Second))',
            '''if RelayPassword == "" {
                client = relay.NewPacketClient(app, addrs, cfg, doc.Dur("keepalive", 15*time.Second))
            } else {
                hop, inner := cfg, cfg
                hop.PSK = pskFor(RelayPassword)
                inner.MaxWire, _ = relay.CarriedSizes(cfg.MaxWire)
                client = relay.NewCarriedClientVia(app, addrs, hop, inner, doc.Dur("keepalive", 15*time.Second))
            }''')
    output = Path(sys.argv[1]).resolve()
    output.parent.mkdir(parents=True, exist_ok=True)
    if len(sys.argv) > 2:
        env.update(GOOS="android", GOARCH=sys.argv[2], CGO_ENABLED="1", CC=sys.argv[3])
    subprocess.run([go, "build", "-trimpath", "-ldflags=-s -w", "-o", output,
                    "./cmd/mobile-proxy"], cwd=src, env=env, check=True)
