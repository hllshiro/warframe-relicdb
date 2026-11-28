using System;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;

namespace Warframe.Desktop
{
    /// <summary>
    /// 单文件分发支持：让 WebView2 的两个托管程序集和原生 WebView2Loader.dll
    /// 都不必和 exe 放在一起。
    ///
    /// 托管程序集（Microsoft.Web.WebView2.Core.dll / .WinForms.dll）：
    ///   打进 exe 资源，用 AppDomain.AssemblyResolve + Assembly.Load(bytes) 纯内存加载。
    ///
    /// 原生 WebView2Loader.dll：
    ///   .NET Framework 不能从内存 P/Invoke 原生 dll，必须落一个临时文件。
    ///   但关键技巧是：**先把它 LoadLibrary 进进程**，之后 SDK 托管代码里那句
    ///   P/Invoke("WebView2Loader.dll") 会直接命中已加载的模块，不再去 exe 目录找。
    ///   于是 loader 只在 %TEMP% 里短暂存在，exe 旁边干干净净 —— 真正的单文件。
    ///   （实测：不预加载时托管 API 抛 DllNotFoundException；预加载后正常初始化。见 §14 文档）
    ///
    /// 必须在 Main 的第一句、Core 程序集被 JIT 之前调用 Install。
    /// </summary>
    internal static class WebView2Bootstrap
    {
        private const int LOAD_WITH_ALTERED_SEARCH_PATH = 0x00000008;

        [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
        private static extern IntPtr LoadLibraryEx(string fileName, IntPtr file, int flags);

        private const string LoaderResourceName = "webview2loader.dll";
        private const string LoaderFileName = "WebView2Loader.dll";

        private static IntPtr _loaderModule = IntPtr.Zero;
        private static string _loaderTempDirectory;
        private static bool _installed;

        /// <summary>单文件版是否已把 loader 加载进进程</summary>
        internal static bool IsActive { get { return _loaderModule != IntPtr.Zero; } }

        /// <summary>
        /// 在 Main 第一句调用。资源不存在（普通 dll 同目录布局）就什么都不做。
        /// </summary>
        internal static void Install(Assembly assembly)
        {
            if (_installed) return;
            _installed = true;

            var host = assembly ?? typeof(WebView2Bootstrap).Assembly;
            if (host.GetManifestResourceInfo(LoaderResourceName) == null) return;

            AppDomain.CurrentDomain.AssemblyResolve += OnAssemblyResolve;
            _loaderModule = PreloadNativeLoader(host);
        }

        private static Assembly OnAssemblyResolve(object sender, ResolveEventArgs args)
        {
            var name = new AssemblyName(args.Name).Name;
            if (name == null) return null;
            if (!name.StartsWith("Microsoft.Web.WebView2", StringComparison.OrdinalIgnoreCase)) return null;

            var host = typeof(WebView2Bootstrap).Assembly;
            using (var stream = host.GetManifestResourceStream(name + ".dll"))
            {
                if (stream == null) return null;
                var bytes = new byte[stream.Length];
                var offset = 0;
                while (offset < bytes.Length)
                {
                    var read = stream.Read(bytes, offset, bytes.Length - offset);
                    if (read <= 0) break;
                    offset += read;
                }
                return Assembly.Load(bytes);
            }
        }

        private static IntPtr PreloadNativeLoader(Assembly host)
        {
            var dir = Path.Combine(
                Path.GetTempPath(),
                "WarframeRelicDesktop",
                "native-" + System.Diagnostics.Process.GetCurrentProcess().Id);
            Directory.CreateDirectory(dir);
            _loaderTempDirectory = dir;

            var path = Path.Combine(dir, LoaderFileName);
            using (var stream = host.GetManifestResourceStream(LoaderResourceName))
            {
                if (stream == null) return IntPtr.Zero;
                using (var file = File.Create(path))
                {
                    var buffer = new byte[64 * 1024];
                    int read;
                    while ((read = stream.Read(buffer, 0, buffer.Length)) > 0)
                    {
                        file.Write(buffer, 0, read);
                    }
                }
            }

            AppDomain.CurrentDomain.ProcessExit += delegate { Cleanup(); };
            return LoadLibraryEx(path, IntPtr.Zero, LOAD_WITH_ALTERED_SEARCH_PATH);
        }

        private static void Cleanup()
        {
            try
            {
                // 模块已在本进程加载，不 FreeLibrary —— 让进程退出时由系统回收，
                // 只清掉临时文件所在目录（文件可能被占用，删不掉就留着，无害）。
                if (!string.IsNullOrEmpty(_loaderTempDirectory) && Directory.Exists(_loaderTempDirectory))
                {
                    Directory.Delete(_loaderTempDirectory, true);
                }
            }
            catch (Exception)
            {
                // 忽略：临时目录残留不影响下次运行（每次用新的 pid 目录）
            }
        }
    }
}
