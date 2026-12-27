"""Stage the pinned core without modifying the Mihomo submodule."""
from pathlib import Path
import shutil

root = Path(__file__).resolve().parent
dest = root.parent / "build/tsubasa/golang"
source = root.parent / "src/foss/golang"
if dest.exists():
    shutil.rmtree(dest)
shutil.copytree(source, dest, ignore=shutil.ignore_patterns(".git"))
shutil.copytree(root / "assets", dest.parent / "assets", dirs_exist_ok=True)


def replace(file, before, after):
    path = dest / "clash" / file
    text = path.read_text()
    if text.count(before) != 1:
        raise RuntimeError("Check Mihomo integration in " + file)
    path.write_text(text.replace(before, after))


def insert(file, before, extra):
    replace(file, before, extra + before)


mod = dest / "go.mod"
mod.write_text(mod.read_text().replace("../../main/golang", "../../../src/main/golang"))
insert("constant/adapters.go", "\tGostRelay\n", "\tTsubasa\n")
insert("constant/adapters.go", "\tcase GostRelay:", '\tcase Tsubasa:\n\t\treturn "Tsubasa"\n')
insert("adapter/parser.go", '\tcase "socks5":', """\tcase "tsubasa":
        option := outbound.DefaultTsubasaOption(basicOption)
        if err = decoder.Decode(mapping, &option); err == nil {
            proxy, err = outbound.NewTsubasa(option)
        }
""")
insert("common/convert/converter.go", '\t\tcase "hysteria":', """\t\tcase "tsubasa":
            if node := parseTsubasa(line, names); node != nil {
                proxies = append(proxies, node)
            }
""")
insert("tunnel/tunnel.go", "func handleTCPConn(connCtx C.ConnContext) {", """
// A cold Tsubasa dial starts a helper and may need to fail over before SOCKS is ready.
func tsubasaDialTimeout(proxy C.Proxy, metadata *C.Metadata, fallback time.Duration) time.Duration {
    for p := proxy; p != nil; p = p.Unwrap(metadata, false) {
        if p.Type() == C.Tsubasa && fallback < 20*time.Second {
            return 20*time.Second
        }
    }
    return fallback
}

""")
for network in ("TCP", "UDP"):
    timeout = f"C.Default{network}Timeout"
    replace("tunnel/tunnel.go", f"context.WithTimeout(context.Background(), {timeout})",
            f"context.WithTimeout(context.Background(), tsubasaDialTimeout(proxy, dialMetadata, {timeout}))")

for path in (root / "adapter").glob("*.go"):
    package = "common/convert" if path.name.startswith("convert") else "adapter/outbound"
    shutil.copy(path, dest / "clash" / package / path.name)
