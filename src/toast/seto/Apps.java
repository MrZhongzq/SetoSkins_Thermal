package seto;

import android.content.Context;
import android.content.pm.ApplicationInfo;
import android.content.pm.PackageManager;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.drawable.Drawable;
import android.os.Looper;
import android.util.Base64;

import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.PrintStream;
import java.nio.file.Files;
import java.util.List;

/**
 * 给 WebUI 的应用勾选列表提供数据 (KSU WebUI Standalone 没有列应用 / 取图标的接口)。
 *
 *   app_process /system/bin seto.Apps list
 *     每行一个应用: 包名 \t 应用名 \t 是否系统应用 (0/1) \t lastUpdateTime (毫秒)
 *     不输出没有代码的包 (主题 / 资源覆盖类 overlay), 这是「框架应用」的唯一过滤条件。
 *
 *   app_process /system/bin seto.Apps icons <缓存目录> <包名>...
 *     每个包输出一行: 包名 \t 96×96 PNG 的 base64 (取不到时为空)。
 *     PNG 缓存在 <缓存目录>/<包名>.png, mtime 设为 lastUpdateTime; 应用更新后重画。
 */
public final class Apps {
    private static final int ICON_PX = 96;

    public static void main(String[] args) throws Exception {
        PrintStream out = new PrintStream(System.out, true, "UTF-8");
        if (args.length == 0) {
            System.err.println("usage: seto.Apps list | icons <dir> <pkg>...");
            System.exit(2);
        }
        Looper.prepareMainLooper();
        // ActivityThread.systemMain().getSystemContext() 是隐藏 API, 走反射 (同 Toast)
        Class<?> at = Class.forName("android.app.ActivityThread");
        Object thread = at.getMethod("systemMain").invoke(null);
        Context ctx = (Context) at.getMethod("getSystemContext").invoke(thread);
        PackageManager pm = ctx.getPackageManager();
        if ("list".equals(args[0])) {
            list(pm, out);
        } else if ("icons".equals(args[0]) && args.length >= 2) {
            File dir = new File(args[1]);
            dir.mkdirs();
            for (int i = 2; i < args.length; i++) {
                out.println(args[i] + "\t" + icon(pm, dir, args[i]));
            }
        } else {
            System.err.println("unknown command: " + args[0]);
            System.exit(2);
        }
        out.flush();
        System.exit(0);
    }

    private static void list(PackageManager pm, PrintStream out) {
        List<ApplicationInfo> apps = pm.getInstalledApplications(0);
        for (ApplicationInfo ai : apps) {
            if ((ai.flags & ApplicationInfo.FLAG_HAS_CODE) == 0) {
                continue;
            }
            boolean system = (ai.flags & (ApplicationInfo.FLAG_SYSTEM | ApplicationInfo.FLAG_UPDATED_SYSTEM_APP)) != 0;
            String label;
            try {
                label = String.valueOf(ai.loadLabel(pm));
            } catch (Throwable t) {
                label = ai.packageName;
            }
            label = label.replace('\t', ' ').replace('\r', ' ').replace('\n', ' ').trim();
            if (label.isEmpty()) {
                label = ai.packageName;
            }
            out.println(ai.packageName + "\t" + label + "\t" + (system ? 1 : 0) + "\t" + updated(pm, ai.packageName));
        }
    }

    private static long updated(PackageManager pm, String pkg) {
        try {
            return pm.getPackageInfo(pkg, 0).lastUpdateTime;
        } catch (Throwable t) {
            return 0;
        }
    }

    /** 返回图标 PNG 的 base64; 取不到返回 ""。 */
    private static String icon(PackageManager pm, File dir, String pkg) {
        try {
            long upd = pm.getPackageInfo(pkg, 0).lastUpdateTime;
            File f = new File(dir, pkg + ".png");
            byte[] png;
            if (f.isFile() && f.lastModified() == upd) {
                png = Files.readAllBytes(f.toPath());
            } else {
                Drawable d = pm.getApplicationIcon(pkg);
                Bitmap bmp = Bitmap.createBitmap(ICON_PX, ICON_PX, Bitmap.Config.ARGB_8888);
                Canvas c = new Canvas(bmp);
                d.setBounds(0, 0, ICON_PX, ICON_PX);
                d.draw(c);
                ByteArrayOutputStream bos = new ByteArrayOutputStream();
                bmp.compress(Bitmap.CompressFormat.PNG, 100, bos);
                png = bos.toByteArray();
                try (FileOutputStream fos = new FileOutputStream(f)) {
                    fos.write(png);
                }
                f.setLastModified(upd);
            }
            return Base64.encodeToString(png, Base64.NO_WRAP);
        } catch (Throwable t) {
            return "";
        }
    }
}
