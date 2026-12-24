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
sni, look, streams and udp-streams. Single-server Android
`tsubasa://import/v1/<base64url>` profiles import endpoint, password, FEC,
obfuscation, paths, transport, IPv4 address, MTUs and hop interval. They
use packet mode; Clash controls DNS, routes and IPv6 policy. Multi-server
JSON, port ranges, raw fake-TCP and relay chaining (via/dialer-proxy)
are unsupported.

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
