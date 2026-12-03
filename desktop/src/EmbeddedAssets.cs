using System;
using System.Collections.Generic;
using System.IO;
using System.IO.Compression;
using System.Reflection;

namespace Warframe.Desktop
{
    /// <summary>
    /// 单文件资源包：构建脚本把 dist/ 与 data/ 打成 zip 塞进 exe 的托管资源，
    /// 运行时解压到 %LOCALAPPDATA%\WarframeRelicDesktop\bundle-&lt;内容指纹&gt;\，
    /// 再由 LocalServer 当成普通站点目录/数据目录去服务。
    ///
    /// 为什么落地到磁盘而不是纯内存：
    ///   LocalServer 现在按路径服务文件（ResolveFile / FileInfo），落地后零改动即可复用；
    ///   而 WebView2 对 127.0.0.1 的 http 服务发请求，与文件是否来自内存无关。
    ///   用内容指纹做目录名：exe 换了内容就换目录，旧目录自然失效，不用手工清理。
    /// </summary>
    internal static class EmbeddedAssets
    {
        /// <summary>托管资源名（构建脚本 -resource: 时指定）</summary>
        internal const string ResourceName = "warframe.bundle.zip";

        /// <summary>包内站点文件前缀</summary>
        internal const string WebPrefix = "site/";

        /// <summary>包内数据文件前缀</summary>
        internal const string DataPrefix = "data/";

        /// <summary>整份资源包是否被打进了 exe</summary>
        internal static bool IsBundled(Assembly assembly)
        {
            return (assembly ?? typeof(EmbeddedAssets).Assembly).GetManifestResourceInfo(ResourceName) != null;
        }

        /// <summary>
        /// 把内嵌资源解到磁盘（已存在则直接复用），返回解压出的根目录。
        /// 目录布局：&lt;root&gt;/site/（=wiki/dist）、&lt;root&gt;/data/（=wiki/data）。
        /// 候选根目录按顺序试：%LOCALAPPDATA% → %TEMP% → exe 同级。
        /// （受限账户 / 漫游配置 / 只读容器里 %LOCALAPPDATA% 可能不可写，不能只押一处。）
        /// </summary>
        internal static string Extract(Assembly assembly, string appName, out string webRoot, out string dataDir)
        {
            var assemblyToUse = assembly ?? typeof(EmbeddedAssets).Assembly;
            var stream = assemblyToUse.GetManifestResourceStream(ResourceName);
            if (stream == null)
            {
                webRoot = null;
                dataDir = null;
                return null;
            }

            var fingerprint = Fingerprint(stream);
            Exception lastError = null;

            foreach (var baseDir in BaseDirectories(appName))
            {
                try
                {
                    var target = Path.Combine(baseDir, "bundle-" + fingerprint);

                    // 解压完整性标志：zip 里没有空目录概念，用一个标记文件表示「这次解压跑完了」
                    var stamp = Path.Combine(target, ".complete");
                    if (!File.Exists(stamp))
                    {
                        ExtractZip(stream, target);
                        Directory.CreateDirectory(target);
                        File.WriteAllText(stamp, DateTime.UtcNow.ToString("o"));
                    }

                    webRoot = Path.Combine(target, "site");
                    dataDir = Path.Combine(target, "data");
                    return target;
                }
                catch (Exception error)
                {
                    // 这个位置不可写就换下一个；全都不行才把最后一个异常抛给调用方
                    lastError = error;
                }
            }

            if (lastError != null) throw lastError;
            webRoot = null;
            dataDir = null;
            return null;
        }

        /// <summary>可写候选目录，按优先级从高到低</summary>
        internal static System.Collections.Generic.IEnumerable<string> BaseDirectories(string appName)
        {
            var list = new System.Collections.Generic.List<string>(4);
            list.Add(Path.Combine(UserDataRoot(), appName));

            var temp = Path.GetTempPath();
            if (!string.IsNullOrEmpty(temp)) list.Add(Path.Combine(temp, appName));

            try
            {
                var exeDir = Path.GetDirectoryName(typeof(EmbeddedAssets).Assembly.Location);
                if (!string.IsNullOrEmpty(exeDir)) list.Add(Path.Combine(exeDir, appName + "-data"));
            }
            catch (Exception)
            {
                // Assembly.Location 在某些托管环境下会抛，忽略
            }

            return list;
        }

        /// <summary>用资源内容的 SHA-256 前 16 位做目录指纹（内容一变就换目录）</summary>
        private static string Fingerprint(Stream stream)
        {
            stream.Position = 0;
            using (var sha = System.Security.Cryptography.SHA256.Create())
            {
                var hash = sha.ComputeHash(stream);
                stream.Position = 0;
                var builder = new System.Text.StringBuilder(16);
                for (var i = 0; i < 8; i++) builder.Append(hash[i].ToString("x2"));
                return builder.ToString();
            }
        }

        /// <summary>
        /// 解压 zip 到 target，挡住 ../ 穿越（只允许包内的相对路径）。
        /// 不能直接用 ZipFile.ExtractToDirectory：那是 .NET 4.5 才有的，且不防穿越。
        /// </summary>
        private static void ExtractZip(Stream stream, string target)
        {
            stream.Position = 0;
            using (var archive = new ZipArchive(stream, ZipArchiveMode.Read, true))
            {
                foreach (var entry in archive.Entries)
                {
                    var relative = entry.FullName.Replace('\\', '/');
                    if (relative.Length == 0 || relative.EndsWith("/", StringComparison.Ordinal)) continue;
                    if (relative.IndexOf("..", StringComparison.Ordinal) >= 0) continue;

                    var destination = Path.GetFullPath(
                        Path.Combine(target, relative.Replace('/', Path.DirectorySeparatorChar)));
                    var root = Path.GetFullPath(target) + Path.DirectorySeparatorChar;
                    if (!destination.StartsWith(root, StringComparison.OrdinalIgnoreCase)) continue;

                    var dir = Path.GetDirectoryName(destination);
                    if (!string.IsNullOrEmpty(dir)) Directory.CreateDirectory(dir);

                    using (var source = entry.Open())
                    using (var file = File.Create(destination))
                    {
                        var buffer = new byte[64 * 1024];
                        int read;
                        while ((read = source.Read(buffer, 0, buffer.Length)) > 0)
                        {
                            file.Write(buffer, 0, read);
                        }
                    }
                }
            }
        }

        /// <summary>
        /// 本程序数据的唯一根目录。
        ///
        /// 这里必须是一个**固定**路径，不能跟着「哪里能写」漂：
        /// WebView2 的 IndexedDB（已拥有记录就存在里面）挂在 userDataFolder 下，
        /// 而 userDataFolder 就是 &lt;这个根&gt;\EBWebView。早先
        /// EmbeddedAssets 与 MainForm 各自独立挑目录，一旦两边的可写性判断不同
        /// （比如先跑的是什么、杀软有没有拦），数据目录就会漂到别处，
        /// 表现出来就是「换了个 exe 版本，记录没了」。
        /// 现在两边都从这里取，保证无论怎么回退都指向同一处。
        /// </summary>
        internal static string UserDataRoot()
        {
            var local = Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData);
            if (!string.IsNullOrEmpty(local)) return local;

            // 理论上 LocalApplicationData 不会为空；真为空才退 %TEMP%
            return Path.GetTempPath();
        }
    }
}
