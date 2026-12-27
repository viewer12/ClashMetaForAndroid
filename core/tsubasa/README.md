# Optional Tsubasa outbound

This build runs a pinned [Yamabiko](https://github.com/AFK-in-RL/yamabiko)
proxy as a separate process. Yamabiko and [Tsubasa](https://github.com/AFK-in-RL/tsubasa)
are PolyForm Noncommercial 1.0.0, **not GPL**. Review the upstream terms and
[required notice](assets/TSUBASA-NOTICE.txt) before use or redistribution.
The default build does not download or package the helper.

On Linux x86_64 with Python 3, JDK 21, Android SDK 35, NDK 29.0.14206865,
Go 1.26 with toolchain downloads enabled (the helper uses Go 1.27.5), the
Mihomo submodule and the project debug keystore:

    ./gradlew -Ptsubasa=true :app:assembleAgentDebug

This targets Android 7+ arm64-v8a and x86_64. Use
`-Pandroid.injected.build.abi=x86_64` for the emulator. The helper is
installed in the extracted native library directory. Its authenticated SOCKS
endpoint listens only on loopback. Configuration and ephemeral credentials
pass over private pipes; a socket pair passes transport descriptors to the
VPN process for protection. The first connection starts the tunnel; closing
the adapter stops it.

## Profiles

Paste a link into the profile URL field, import a file of links (one per
line, optionally Base64 encoded), or use a YAML profile:

    tsubasa://PASSWORD@example.org:15300?obfs=tls&paths=2&ip=10.9.0.2%2F24#Home

    proxies:
      - name: Home
        type: tsubasa
        server: example.org
        port: 15300
        password: "PASSWORD"
        transport: udp
        obfs: tls
        ip: 10.9.0.2/24
        paths: 2
        fec: true
        streams: true
        udp: true
    rules:
      - MATCH,Home

Percent-encode special characters in passwords. Treat links and exported
profiles as credentials. Match the server's FEC, obfuscation and IP settings.
Options include transport (udp, tcp, auto), obfs (none, tls, plain for
obfuscation without a prefix), paths (1–16), hop (duration), mtu, tun-mtu,
sni, look, streams and udp-streams. Android
`tsubasa://import/v1/<base64url>` profiles import endpoint, password, FEC,
obfuscation, paths, transport, IPv4 address, MTUs and hop interval. They
use packet mode; Clash controls DNS, routes and IPv6 policy. For UDP, the JSON `servers` array or an optional YAML `servers` list can
specify multiple endpoints with inclusive port ranges (64 total ports max).
The first server and port supply the YAML node's display address. For example:

    servers: ["example.org:15300-15303", "backup.example.org:443"]

A URL can also use `host:15300-15303`. For a Tsubasa relay, specify the first
relay as the endpoint, use the exit password as usual, and supply a distinct
relay password with `via` (URL query or YAML). This uses UDP and the server's
carry listener, not Mihomo's generic dialer-proxy chaining. TCP and auto
use one endpoint. Raw fake-TCP is rejected: [upstream's Linux socket
implementation](https://github.com/AFK-in-RL/tsubasa/blob/d6cf4c093d4a83f612ddde01053c2f8f82f99070/internal/faketcp/raw_linux.go#L21-L53)
requires CAP_NET_RAW and CAP_NET_ADMIN, not granted by Android VpnService.

## Integration test

From core/, outside a running Gradle build:

    python3 tsubasa/prepare.py
    python3 tsubasa/helper/build.py build/yamabiko
    export CMFA_YAMABIKO=$PWD/build/yamabiko
    cd build/tsubasa/golang
    go test -count=1 -tags=cmfa,with_gvisor,tsubasa -v cfa/native/profile

The echo test skips unless TSUBASA_TEST_PASSWORD is set. Start an upstream
tsubasa-tun server on 127.0.0.1:15300 with tunnel 10.9.0.1/24, FEC,
TLS-prefix obfuscation and streams enabled. Supply the same password via
the test environment. The test opens TCP and UDP listeners on the server's
tunnel address and compares the echoed bytes through the Mihomo adapter.

The multi-server case puts an unused port (15299) before the real server.
Set TSUBASA_TEST_TCP=1 to check TCP and automatic UDP-to-TCP fallback.
Run an additional server on 10.11.0.1/24 with TCP on 127.0.0.1:15320
and UDP on 127.0.0.1:15319, keeping UDP port 15320 unused. Auto mode
tries UDP for two seconds to leave time for TCP within Mihomo's dial timeout.
On Android the tunnel allows at least 20 seconds for a Tsubasa dial, including
helper startup and endpoint failover. Other outbound types keep their defaults.

To test a relay as well, set TSUBASA_TEST_VIA to a separate relay password.
Use a second server on 127.0.0.1:15310-15312 with a separate TUN device
(10.10.0.1/24), the same exit password, and a carry listener on
127.0.0.1:15313 with the relay password. Run tsubasa-middle on
127.0.0.1:15314-15316 forwarding to that listener. Enable FEC and obfs
on both, and streams on the exit.

The same suite parses a mixed Snell v6 and Tsubasa profile. For the
optional Snell TCP/UDP echo test, run snell-server v6 in default mode on
127.0.0.1:15906 and supply its PSK via SNELL_V6_TEST_PSK. The pinned core
supports plain v6 without the optional userkey extension.
