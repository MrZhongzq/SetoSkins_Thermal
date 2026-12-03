"""本地打包, 复刻 .github/workflows/build.yml 的 "Build module zip" 步骤。

用法: python tests/build_local.py <version> <versionCode>
输出: out/SetoSkins_Thermal_<version>.zip, 并打印其路径
需要本机有 Go: 打包前编译 src/seto/cmd/* -> 包内 system/<程序名>
有 Android SDK + javac 时另编译 src/toast -> 包内 system/etc/seto/seto_toast.dex (没有则跳过, 只是不弹 Toast)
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
EXCLUDE_REL = {f"system/{c}" for c in GO_CMDS} | {"system/etc/seto/seto_toast.dex"}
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


TOAST_SRC = ROOT / "src" / "toast"
TOAST_REL = "system/etc/seto/seto_toast.dex"  # Magisk / KSU 开机挂载到 /system/etc/seto/, 所有用户可读


def _sdk() -> Path | None:
    for env in ("ANDROID_HOME", "ANDROID_SDK_ROOT"):
        if os.environ.get(env):
            return Path(os.environ[env])
    local = Path(os.environ.get("LOCALAPPDATA", "")) / "Android" / "Sdk"
    return local if local.is_dir() else None


def _latest(d: Path, pattern: str, need: str) -> Path | None:
    cands = [p for p in d.glob(pattern) if (p / need).exists()] if d.is_dir() else []
    return max(cands, key=lambda p: [int(x) if x.isdigit() else 0 for x in p.name.replace("android-", "").split(".")], default=None)


def build_toast(out_dex: Path) -> bool:
    """编译 src/toast -> seto_toast.dex。没有 Android SDK / javac 时跳过 (返回 False, 只打警告):
    此时模块照常工作, Seto_bypass 只是不弹 Toast。"""
    sdk, javac = _sdk(), shutil.which("javac")
    platform = _latest(sdk / "platforms", "android-*", "android.jar") if sdk else None
    tools = _latest(sdk / "build-tools", "*", "d8.bat" if os.name == "nt" else "d8") if sdk else None
    if not (sdk and javac and platform and tools):
        print("warning: 没有 Android SDK / javac, 跳过 seto_toast.dex (闭环旁路不会弹 Toast)", file=sys.stderr)
        return False
    jar = platform / "android.jar"
    with tempfile.TemporaryDirectory() as tmp:
        classes = Path(tmp) / "classes"
        classes.mkdir()
        srcs = [str(p) for p in TOAST_SRC.rglob("*.java")]
        r = subprocess.run([javac, "-encoding", "UTF-8", "--release", "8", "-nowarn", "-cp", str(jar), "-d", str(classes), *srcs],
                           capture_output=True, text=True)
        if r.returncode != 0:
            print("error: 编译 Toast.java 失败\n" + r.stderr, file=sys.stderr)
            return False
        d8 = tools / ("d8.bat" if os.name == "nt" else "d8")
        r = subprocess.run([str(d8), "--min-api", "26", "--lib", str(jar), "--output", tmp,
                            *[str(p) for p in classes.rglob("*.class")]], capture_output=True, text=True, shell=(os.name == "nt"))
        if r.returncode != 0:
            print("error: d8 失败\n" + r.stderr, file=sys.stderr)
            return False
        shutil.copy(Path(tmp) / "classes.dex", out_dex)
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
        toast = Path(tmp) / "seto_toast.dex"
        has_toast = build_toast(toast)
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
            if has_toast:
                add(zf, TOAST_REL, toast.read_bytes())
    print(zip_path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
