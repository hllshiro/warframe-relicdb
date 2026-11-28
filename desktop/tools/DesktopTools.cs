using System;
using System.Collections.Generic;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Drawing.Imaging;
using System.Drawing.Text;
using System.IO;
using System.Reflection;

namespace Warframe.Build
{
    /// <summary>
    /// 桌面版构建辅助（只在构建期用，不进 exe）：
    ///   1. gen-icon      ：生成多尺寸 .ico
    ///   2. make-shortcut ：在 exe 旁边生成带图标的 .lnk
    ///   3. set-version   ：读 PE 的 VS_VERSIONINFO，打印 FileVersion / ProductVersion / FileDescription
    /// 用 C# 而不是 PowerShell 的 COM 互操作，受限环境里更稳。编译命令见 desktop/build-desktop.ps1。
    /// </summary>
    internal static class Tools
    {
        private static readonly int[] IconSizes = { 16, 24, 32, 48, 64, 128, 256 };

        private static int Main(string[] args)
        {
            if (args.Length == 0)
            {
                Console.WriteLine("usage: desktop-tools gen-icon <out.ico> | make-shortcut <lnk> <exe> [icon] [desc] | set-version <exe>");
                return 2;
            }

            if (args[0] == "gen-icon") return GenIcon(args.Length > 1 ? args[1] : "warframe.ico");
            if (args[0] == "make-shortcut") return MakeShortcut(args);
            if (args[0] == "set-version") return PrintVersion(args);

            Console.Error.WriteLine("unknown command: " + args[0]);
            return 2;
        }

        // ── 图标 ─────────────────────────────────────────────────────────────

        private static int GenIcon(string outPath)
        {
            var pngs = new List<byte[]>();
            foreach (var size in IconSizes) pngs.Add(DrawPng(size));

            var full = Path.GetFullPath(outPath);
            var dir = Path.GetDirectoryName(full);
            if (!string.IsNullOrEmpty(dir)) Directory.CreateDirectory(dir);

            using (var stream = new FileStream(full, FileMode.Create, FileAccess.Write))
            using (var writer = new BinaryWriter(stream))
            {
                writer.Write((ushort)0);          // reserved
                writer.Write((ushort)1);          // type = icon
                writer.Write((ushort)pngs.Count); // 图像数量

                var offset = 6 + 16 * pngs.Count;
                for (var i = 0; i < pngs.Count; i++)
                {
                    var size = IconSizes[i];
                    var data = pngs[i];
                    writer.Write((byte)(size >= 256 ? 0 : size)); // 宽（0 表示 256）
                    writer.Write((byte)(size >= 256 ? 0 : size)); // 高
                    writer.Write((byte)0);   // 调色板
                    writer.Write((byte)0);   // reserved
                    writer.Write((ushort)1); // color planes
                    writer.Write((ushort)32);
                    writer.Write(data.Length);
                    writer.Write(offset);
                    offset += data.Length;
                }

                foreach (var item in pngs) writer.Write(item);
            }

            Console.WriteLine("icon → " + full + "  (" + IconSizes.Length + " sizes)");
            return 0;
        }

        /// <summary>深色渐变圆角块 + 金色 W（跟站点的暗色主题一致，不依赖外部素材）</summary>
        private static byte[] DrawPng(int size)
        {
            using (var bitmap = new Bitmap(size, size, PixelFormat.Format32bppArgb))
            using (var graphics = Graphics.FromImage(bitmap))
            {
                graphics.SmoothingMode = SmoothingMode.AntiAlias;
                graphics.TextRenderingHint = TextRenderingHint.AntiAliasGridFit;
                graphics.Clear(Color.Transparent);

                var pad = Math.Max(1f, size * 0.03f);
                var rect = new RectangleF(pad, pad, size - pad * 2, size - pad * 2);
                var radius = Math.Max(2f, size * 0.22f);

                using (var path = RoundedRect(rect, radius))
                {
                    using (var brush = new LinearGradientBrush(rect, Color.FromArgb(38, 42, 58), Color.FromArgb(18, 20, 28), 60f))
                    {
                        graphics.FillPath(brush, path);
                    }

                    if (size >= 32)
                    {
                        using (var pen = new Pen(Color.FromArgb(150, 226, 178, 88), Math.Max(1f, size * 0.028f)))
                        {
                            graphics.DrawPath(pen, path);
                        }
                    }
                }

                try
                {
                    using (var family = new FontFamily("Segoe UI"))
                    using (var font = new Font(family, size * 0.62f, FontStyle.Bold, GraphicsUnit.Pixel))
                    using (var layout = new StringFormat())
                    using (var brush = new SolidBrush(Color.FromArgb(242, 226, 178, 88)))
                    {
                        layout.Alignment = StringAlignment.Center;
                        layout.LineAlignment = StringAlignment.Center;
                        graphics.DrawString("W", font, brush, new RectangleF(0, size * 0.02f, size, size), layout);
                    }
                }
                catch (Exception)
                {
                    // 字体缺失时画个几何图形顶上，至少不是空图标
                    using (var brush = new SolidBrush(Color.FromArgb(242, 226, 178, 88)))
                    {
                        graphics.FillRectangle(brush, size * 0.25f, size * 0.25f, size * 0.5f, size * 0.5f);
                    }
                }

                using (var memory = new MemoryStream())
                {
                    bitmap.Save(memory, ImageFormat.Png);
                    return memory.ToArray();
                }
            }
        }

        private static GraphicsPath RoundedRect(RectangleF rect, float radius)
        {
            var path = new GraphicsPath();
            var d = radius * 2f;
            path.AddArc(rect.X, rect.Y, d, d, 180f, 90f);
            path.AddArc(rect.Right - d, rect.Y, d, d, 270f, 90f);
            path.AddArc(rect.Right - d, rect.Bottom - d, d, d, 0f, 90f);
            path.AddArc(rect.X, rect.Bottom - d, d, d, 90f, 90f);
            path.CloseFigure();
            return path;
        }

        // ── 快捷方式 ─────────────────────────────────────────────────────────

        private static int MakeShortcut(string[] args)
        {
            if (args.Length < 3)
            {
                Console.Error.WriteLine("usage: desktop-tools make-shortcut <lnkPath> <targetExe> [iconPath] [description]");
                return 2;
            }

            var lnkPath = Path.GetFullPath(args[1]);
            var target = Path.GetFullPath(args[2]);
            var icon = args.Length > 3 && args[3].Length > 0 ? Path.GetFullPath(args[3]) : target;
            var description = args.Length > 4 && args[4].Length > 0 ? args[4] : "Warframe 资料站（桌面版）";

            var shellType = Type.GetTypeFromProgID("WScript.Shell");
            if (shellType == null)
            {
                Console.Error.WriteLine("找不到 WScript.Shell，无法创建快捷方式");
                return 1;
            }

            var shell = Activator.CreateInstance(shellType);
            var shortcut = shellType.InvokeMember("CreateShortcut", BindingFlags.InvokeMethod, null, shell, new object[] { lnkPath });
            var shortcutType = shortcut.GetType();

            shortcutType.InvokeMember("TargetPath", BindingFlags.SetProperty, null, shortcut, new object[] { target });
            shortcutType.InvokeMember("WorkingDirectory", BindingFlags.SetProperty, null, shortcut, new object[] { Path.GetDirectoryName(target) ?? "." });
            shortcutType.InvokeMember("IconLocation", BindingFlags.SetProperty, null, shortcut, new object[] { icon + ",0" });
            shortcutType.InvokeMember("Description", BindingFlags.SetProperty, null, shortcut, new object[] { description });
            shortcutType.InvokeMember("Save", BindingFlags.InvokeMethod, null, shortcut, null);

            Console.WriteLine("shortcut → " + lnkPath);
            return 0;
        }
        // ── 读版本信息 ───────────────────────────────────────────────────────

        /// <summary>
        /// 把 PE 里的 VS_VERSIONINFO 读出来打印。
        /// 用 FileVersionInfo 而不是 PowerShell 的 (Get-Item).VersionInfo —— 后者的
        /// ProductVersion / FileDescription 在部分环境里返回空。
        /// </summary>
        private static int PrintVersion(string[] args)
        {
            if (args.Length < 2)
            {
                Console.Error.WriteLine("usage: desktop-tools set-version <exe>");
                return 2;
            }

            var path = Path.GetFullPath(args[1]);
            if (!File.Exists(path))
            {
                Console.Error.WriteLine("找不到文件: " + path);
                return 1;
            }

            var info = System.Diagnostics.FileVersionInfo.GetVersionInfo(path);
            Console.WriteLine("FileVersion     = " + info.FileVersion);
            Console.WriteLine("ProductVersion  = " + info.ProductVersion);
            Console.WriteLine("FileDescription = " + info.FileDescription);
            Console.WriteLine("ProductName     = " + info.ProductName);
            Console.WriteLine("OriginalFilename= " + info.OriginalFilename);
            return 0;
        }
    }
}
