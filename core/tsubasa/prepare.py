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


def insert(file, before, extra):
    path = dest / "clash" / file
    text = path.read_text()
    if text.count(before) != 1:
        raise RuntimeError("Check Mihomo integration in " + file)
    path.write_text(text.replace(before, extra + before))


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
for path in (root / "adapter").glob("*.go"):
    package = "common/convert" if path.name.startswith("convert") else "adapter/outbound"
    shutil.copy(path, dest / "clash" / package / path.name)
