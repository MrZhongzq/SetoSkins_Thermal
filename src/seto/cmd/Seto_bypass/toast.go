package main

import (
	"fmt"
	"os"
	"os/exec"

	"seto/internal/atomicfile"
)

// toastText 返回进入 / 退出时要弹的文字; 返回 "" 表示不弹。
// 热重载 (stop) 不弹: 否则 WebUI 每次保存都会先弹「退出」, 30 秒后又弹「进入」。
func toastText(a Action, s Sample, cfg Config) string {
	temp := fmt.Sprintf("%d.%d℃", s.TempDeci/10, s.TempDeci%10)
	if a.Enter {
		return "🔁 已进入闭环旁路 · 电池 " + temp
	}
	switch a.Reason {
	case "cap_below_floor_on_enter":
		return "闭环旁路：温控上限过低，本次插电不进入"
	}
	if !a.Exit {
		return ""
	}
	switch a.Reason {
	case "cooled":
		return "✅ 已退出闭环旁路：电池降到 " + temp
	case "unplugged":
		return "已退出闭环旁路：已拔线"
	case "not_pps":
		return "已退出闭环旁路：不是电荷泵直充"
	case "low_soc":
		return fmt.Sprintf("已退出闭环旁路：电量低于 %d%%", cfg.MinSOC)
	case "scene":
		return "已退出闭环旁路：检测到 Scene 的旁路，已让路"
	case "cp_gone":
		return "已退出闭环旁路：电荷泵直充断开"
	case "floor_over_cap", "cap_below_floor":
		return "已退出闭环旁路：温控上限过低，本次插电不再进入"
	case "config":
		return "已退出闭环旁路：功能已关闭"
	case "left_scene":
		return "已退出闭环旁路：已离开名单应用"
	}
	return ""
}

// toastCommand 构造弹 Toast 的命令: 以 system (uid 1000) 运行 app_process 加载 seto_toast.dex。
// 必须是 uid 1000: 通知服务登记 Toast 时会检查调用方与包名 (系统上下文为 android) 是否一致,
// root (uid 0) 会被拒。dex 不存在 (构建时没有 Android SDK) 时返回 nil, 即不弹。
func toastCommand(dex, text string) *exec.Cmd {
	if _, err := os.Stat(dex); err != nil {
		return nil
	}
	cmd := exec.Command("/system/bin/app_process", "/system/bin", "seto.Toast", text)
	cmd.Args[0] = "app_process"
	cmd.Env = append(os.Environ(), "CLASSPATH="+dex)
	cmd.Dir = "/" // 不继承 /data/adb 下的工作目录: system 用户进不去
	setSystemCredential(cmd)
	return cmd
}

// dex 的位置。模块目录在 /data/adb 下 (700 root), 切到 uid 1000 的 app_process 读不到,
// 所以把它放在模块的 system/etc/seto/ 里, 由 Magisk / KSU 开机时 systemless 挂载到
// /system/etc/seto/ (所有用户可读; 文件本体只在模块里, 卸载模块后挂载消失)。
// 刚装完还没重启等挂载不存在的情况, 才复制一份到 /dev (tmpfs, 重启清空)。
const (
	mountedDex = "/system/etc/seto/seto_toast.dex"
	moduleDex  = "system/etc/seto/seto_toast.dex" // 相对模块根
	stagedDex  = "/dev/seto_toast.dex"
)

// pickDex 返回可用的 dex 路径: 优先挂载路径, 其次把模块里的复制到 staged; 都没有返回 ""。
func pickDex(mounted, module, staged string) string {
	if _, err := os.Stat(mounted); err == nil {
		return mounted
	}
	if stageDex(module, staged) {
		return staged
	}
	return ""
}

// stageDex 把 src 复制到 dst (0644), 源文件不存在或复制失败返回 false。
func stageDex(src, dst string) bool {
	b, err := os.ReadFile(src)
	if err != nil {
		return false
	}
	return atomicfile.Write(dst, b, 0644) == nil
}
