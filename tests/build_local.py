"""本地打包, 复刻 .github/workflows/build.yml 的 "Build module zip" 步骤。

用法: python tests/build_local.py <version> <versionCode>
输出: out/SetoSkins_Thermal_<version>.zip, 并打印其路径
需要本机有 Go: 打包前编译 src/seto/cmd/* -> 包内 system/<程序名>
"""
import os
import shutil
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "SetoSkins"
OUT = ROOT / "out"
GO_SRC = ROOT / "src" / "seto"
# 常驻程序: src/seto/cmd/<名> -> 包内 system/<名>; 目录不存在的跳过
GO_CMDS = ("Seto_desc", "Seto_bypass")
EXCLUDE_TOP = {"工口本"}
# 仓库里可能残留的编译产物, 打包时一律用现编译的
EXCLUDE_REL = {f"system/{c}" for c in GO_CMDS}
# 文本文件统一 LF (promote.yml 也对 .sh 做了 sed 's/\r$//')
LF_SUFFIXES = {".sh", ".prop", ".conf", ".rc", ".xml"}
LF_NAMES = {"update-binary", "updater-script"}


def build_go(cmd: str, out_file: Path) -> bool:
    go = shutil.which("go")
    if not go:
        print("error: 找不到 go, 无法编译 src/seto", file=sys.stderr)
        return False
    env = dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH="arm64")
    r = subprocess.run(
        [go, "build", "-trimpath", "-ldflags", "-s -w", "-o", str(out_file), "./cmd/" + cmd],
        cwd=GO_SRC, env=env,
    )
    if r.returncode != 0:
        print(f"error: 编译 {cmd} 失败", file=sys.stderr)
        return False
    return True


def add(zf: zipfile.ZipFile, name: str, data: bytes) -> None:
    info = zipfile.ZipInfo(name)
    info.compress_type = zipfile.ZIP_DEFLATED
    info.external_attr = 0o755 << 16
    zf.writestr(info, data)


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    version, code = sys.argv[1], sys.argv[2]
    OUT.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        bins = {}
        for cmd in GO_CMDS:
            if not (GO_SRC / "cmd" / cmd).is_dir():
                continue
            bins[cmd] = Path(tmp) / cmd
            if not build_go(cmd, bins[cmd]):
                return 1
        zip_path = OUT / f"SetoSkins_Thermal_{version}.zip"
        with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED) as zf:
            for path in sorted(SRC.rglob("*")):
                rel = path.relative_to(SRC)
                if rel.parts[0] in EXCLUDE_TOP or rel.as_posix() in EXCLUDE_REL or not path.is_file():
                    continue
                data = path.read_bytes()
                if path.suffix in LF_SUFFIXES or path.name in LF_NAMES:
                    data = data.replace(b"\r\n", b"\n")
                if rel.as_posix() in ("module.prop", "customize.sh"):
                    data = data.replace(b"__VERSIONCODE__", code.encode())
                    data = data.replace(b"__VERSION__", version.encode())
                add(zf, rel.as_posix(), data)
            for cmd, path in bins.items():
                add(zf, f"system/{cmd}", path.read_bytes())
    print(zip_path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
