"""本地打包, 复刻 .github/workflows/build.yml 的 "Build module zip" 步骤。

用法: python tests/build_local.py <version> <versionCode>
输出: out/SetoSkins_Thermal_<version>.zip, 并打印其路径
"""
import os
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "SetoSkins"
OUT = ROOT / "out"
EXCLUDE_TOP = {"工口本"}
# 文本文件统一 LF (promote.yml 也对 .sh 做了 sed 's/\r$//')
LF_SUFFIXES = {".sh", ".prop", ".conf", ".rc", ".xml"}
LF_NAMES = {"update-binary", "updater-script"}


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    version, code = sys.argv[1], sys.argv[2]
    OUT.mkdir(exist_ok=True)
    zip_path = OUT / f"SetoSkins_Thermal_{version}.zip"
    with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED) as zf:
        for path in sorted(SRC.rglob("*")):
            rel = path.relative_to(SRC)
            if rel.parts[0] in EXCLUDE_TOP or not path.is_file():
                continue
            data = path.read_bytes()
            if path.suffix in LF_SUFFIXES or path.name in LF_NAMES:
                data = data.replace(b"\r\n", b"\n")
            if rel.as_posix() in ("module.prop", "customize.sh"):
                data = data.replace(b"__VERSIONCODE__", code.encode())
                data = data.replace(b"__VERSION__", version.encode())
            info = zipfile.ZipInfo(rel.as_posix())
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o755 << 16
            zf.writestr(info, data)
    print(zip_path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
