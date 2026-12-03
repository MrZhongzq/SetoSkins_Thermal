package seto;

import android.content.Context;
import android.os.Handler;
import android.os.Looper;

/**
 * 以系统身份弹一条 Toast, 供 Seto_bypass 在进入 / 退出闭环旁路时提示 (打游戏时看不到模块简介)。
 *
 * 用法 (必须以 system 用户 uid 1000 运行; root 会被通知服务拒绝, 因为它要求调用方与包名
 * android 一致):
 *   CLASSPATH=<模块根>/lib/seto_toast.dex app_process /system/bin seto.Toast "文字"
 *
 * Seto_bypass 本身是 root, 用 SysProcAttr.Credential 把子进程切成 uid 1000, 不经过 su,
 * 所以不会触发 Magisk 的授权提示。
 */
public final class Toast {
    public static void main(String[] args) throws Exception {
        String text = args.length > 0 ? args[0] : "Seto";
        Looper.prepareMainLooper();
        // ActivityThread.systemMain().getSystemContext() 是隐藏 API, 走反射
        Class<?> at = Class.forName("android.app.ActivityThread");
        Object thread = at.getMethod("systemMain").invoke(null);
        Context ctx = (Context) at.getMethod("getSystemContext").invoke(thread);
        android.widget.Toast.makeText(ctx, text, android.widget.Toast.LENGTH_LONG).show();
        // 进程退出会撤掉还没显示的 Toast (前面可能还排着别的 Toast); LENGTH_LONG 约 3.5 秒, 留足时间
        new Handler(Looper.getMainLooper()).postDelayed(() -> System.exit(0), 5000);
        Looper.loop();
    }
}
