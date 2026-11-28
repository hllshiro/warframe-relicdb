using System;
using System.Drawing;
using System.Drawing.Text;
using System.Runtime.InteropServices;

namespace Warframe.Desktop
{
    /// <summary>Windows DLL 导入与资源辅助（DPI、暗色标题栏、图标）。</summary>
    internal static class NativeMethods
    {
        [DllImport("user32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
        internal static extern bool DestroyIcon(IntPtr hIcon);

        [DllImport("uxtheme.dll", CharSet = CharSet.Unicode)]
        internal static extern int SetWindowTheme(IntPtr hwnd, string appName, string idList);

        [DllImport("dwmapi.dll")]
        internal static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int value, int size);

        [DllImport("user32.dll")]
        private static extern bool SetProcessDPIAware();

        [DllImport("user32.dll")]
        private static extern bool SetProcessDpiAwarenessContext(IntPtr value);

        /// <summary>每显示器 DPI 感知（Win10 1703+），失败退回旧 API</summary>
        internal static void EnableDpiAwareness()
        {
            try
            {
                // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
                if (SetProcessDpiAwarenessContext(new IntPtr(-4))) return;
            }
            catch (Exception)
            {
                // 老系统没有这个入口，往下走
            }

            try
            {
                SetProcessDPIAware();
            }
            catch (Exception)
            {
                // 系统缩放时字会糊一点，能接受
            }
        }

        /// <summary>让标题栏跟随深色模式（Win10 1809+ / Win11）</summary>
        internal static void UseImmersiveDarkMode(IntPtr hwnd, bool dark)
        {
            var value = dark ? 1 : 0;
            try
            {
                // 20 = DWMWA_USE_IMMERSIVE_DARK_MODE（Win11 与新版 Win10）
                if (DwmSetWindowAttribute(hwnd, 20, ref value, 4) == 0) return;
                // 19 = 旧 Win10 预览版用的编号
                DwmSetWindowAttribute(hwnd, 19, ref value, 4);
            }
            catch (Exception)
            {
                // 不支持的平台就算了
            }
        }

        /// <summary>加载 exe 内嵌图标（构建时用 /win32icon 打进去的那个）</summary>
        internal static Icon LoadAppIcon()
        {
            try
            {
                var stream = typeof(NativeMethods).Assembly.GetManifestResourceStream("warframe.ico");
                if (stream != null) return new Icon(stream);
            }
            catch (Exception)
            {
                // 继续用下一个方案
            }

            try
            {
                var entry = System.Reflection.Assembly.GetEntryAssembly();
                if (entry != null && !string.IsNullOrEmpty(entry.Location))
                {
                    var icon = Icon.ExtractAssociatedIcon(entry.Location);
                    if (icon != null) return icon;
                }
            }
            catch (Exception)
            {
                // 继续
            }

            return FallbackIcon();
        }

        /// <summary>运行时画一个兜底图标（构建脚本没生成 .ico 时用）</summary>
        internal static Icon FallbackIcon()
        {
            try
            {
                using (var bitmap = new Bitmap(64, 64))
                using (var graphics = Graphics.FromImage(bitmap))
                {
                    graphics.Clear(Color.FromArgb(24, 26, 34));
                    graphics.TextRenderingHint = TextRenderingHint.AntiAliasGridFit;
                    using (var brush = new SolidBrush(Color.FromArgb(226, 178, 88)))
                    using (var font = new Font("Segoe UI", 34f, FontStyle.Bold, GraphicsUnit.Pixel))
                    {
                        graphics.DrawString("W", font, brush, new PointF(14f, 10f));
                    }

                    var handle = bitmap.GetHicon();
                    try
                    {
                        return (Icon)Icon.FromHandle(handle).Clone();
                    }
                    finally
                    {
                        DestroyIcon(handle);
                    }
                }
            }
            catch (Exception)
            {
                return null;
            }
        }
    }
}
