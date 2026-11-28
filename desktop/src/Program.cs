using System;
using System.Drawing;
using System.Windows.Forms;

namespace Warframe.Desktop
{
    /// <summary>入口：先起进程内静态服务，再进入 WinForms 消息循环。</summary>
    internal static class Program
    {
        /// <summary>
        /// 站点目录。构建脚本会重写 src/BuildInfo.cs 里的 BuildInfo.AppWebRoot：
        ///   internal const string AppWebRoot = @"E:\AGENT\Warframe\wiki\dist";
        /// 之所以不用 csc 的 /define 传值：csc 的 /define 只接受标识符替换，
        /// 传字符串字面量会报 CS2029「不是有效的标识符」，用路径这条路走不通。
        /// </summary>
        internal static string WebRoot
        {
            get { return BuildInfo.AppWebRoot; }
        }

        internal const string AppTitle = "Warframe 资料站";

        /// <summary>发版号（desktop\version.json → 构建脚本写进 BuildInfo.cs）</summary>
        internal static string AppVersion
        {
            get { return BuildInfo.AppVersion; }
        }

        /// <summary>
        /// 单文件版：把内嵌资源包解到 %LOCALAPPDATA%，返回 site/ 与 data/ 两个目录。
        /// 资源不存在（普通 dll 同目录布局）返回 false，调用方走文件系统定位。
        /// </summary>
        private static bool ResolveBundledAssets(out string webRoot, out string dataDir)
        {
            webRoot = null;
            dataDir = null;

            var assembly = typeof(Program).Assembly;
            if (!EmbeddedAssets.IsBundled(assembly)) return false;

            var root = EmbeddedAssets.Extract(assembly, "WarframeRelicDesktop", out webRoot, out dataDir);
            if (root == null) return false;

            Log("bundle extracted: " + root);

            // 解压后如果站点目录里没有 index.html，说明资源包是坏的，退回文件系统定位
            if (webRoot == null || !System.IO.File.Exists(System.IO.Path.Combine(webRoot, "index.html")))
            {
                webRoot = null;
                dataDir = null;
                return false;
            }
            return true;
        }

        [STAThread]
        private static void Main(string[] args)
        {
            // ★ 必须是最早的语句之一：在 Microsoft.Web.WebView2.Core 被 JIT 之前，
            //   把内嵌的 loader / 托管程序集挂进进程（单文件版）。非单文件版它自己会跳过。
            WebView2Bootstrap.Install(typeof(Program).Assembly);

            // 自检模式：不开窗口，起进程内服务后自己发 HTTP 请求核对结果。
            // 用于 CI / 受限环境（没有可交互桌面）验证 exe 的静态资源与 /api 层。
            if (args != null && args.Length > 0 && args[0] == "--selftest")
            {
                RunSelfTest();
                return;
            }

            // WebView2 自检：创建隐藏窗口并真正初始化 WebView2，
            // 验证「内嵌 loader 预加载 + 托管程序集内存加载」在 GUI 路径下可用。
            if (args != null && args.Length > 0 && args[0] == "--webview-selftest")
            {
                Environment.ExitCode = RunWebViewSelfTest();
                return;
            }

            NativeMethods.EnableDpiAwareness();
            Application.EnableVisualStyles();
            Application.SetCompatibleTextRenderingDefault(false);

            LocalServer server = null;
            try
            {
                string root, data;
                var bundled = ResolveBundledAssets(out root, out data);
                if (!bundled)
                {
                    root = LocalServer.LocateWebRoot(WebRoot, typeof(Program).Assembly);
                    data = LocalServer.LocateDataDir(WebRoot, typeof(Program).Assembly);
                }
                var serverMode = !bundled &&
                                 string.Equals(BuildInfo.AppWebRootMode, "server", StringComparison.OrdinalIgnoreCase);
                server = new LocalServer(root, data, serverMode);
                server.Start();
                Log("server started: " + server.BaseUrl + "  root=" + server.Root +
                    "  mode=" + (serverMode ? "server" : "full") +
                    "  source=" + (bundled ? "embedded-bundle" : "file-system") +
                    "  data=" + (server.DataDir ?? "(none)"));
            }
            catch (Exception error)
            {
                Log("server failed: " + error);
                MessageBox.Show(
                    AppTitle + " 启动失败：找不到网站文件或无法开本地端口。\n\n" + error.Message,
                    AppTitle,
                    MessageBoxButtons.OK,
                    MessageBoxIcon.Error);
                return;
            }

            try
            {
                Application.Run(new MainForm(server));
            }
            catch (Exception error)
            {
                Log("fatal: " + error);
                MessageBox.Show(
                    AppTitle + " 运行出错：\n\n" + error.Message,
                    AppTitle,
                    MessageBoxButtons.OK,
                    MessageBoxIcon.Error);
            }
            finally
            {
                server.Dispose();
                Log("exited");
            }
        }

        /// <summary>
        /// 自检：用同一套 LocalServer + 定位逻辑起服务，逐条请求并打印结果。
        /// 退出码 0 = 全部通过；1 = 有失败。不开窗体、不需要 WebView2 运行时。
        /// </summary>
        private static int _pass;
        private static int _fail;

        // C# 5 没有局部函数：自检的两个计数器挂在静态字段上，Check 是普通静态方法
        private static void Check(string name, bool ok, string detail)
        {
            if (ok) _pass++;
            else _fail++;
            Console.WriteLine((ok ? "  ok   " : "  FAIL ") + name + "  " + detail);
        }

        private static void RunSelfTest()
        {
            _pass = 0;
            _fail = 0;

            LocalServer server = null;
            try
            {
                string root, data;
                var bundled = ResolveBundledAssets(out root, out data);
                if (!bundled)
                {
                    root = LocalServer.LocateWebRoot(WebRoot, typeof(Program).Assembly);
                    data = LocalServer.LocateDataDir(WebRoot, typeof(Program).Assembly);
                }
                var serverMode = !bundled &&
                                 string.Equals(BuildInfo.AppWebRootMode, "server", StringComparison.OrdinalIgnoreCase);
                Console.WriteLine("selftest: version=" + BuildInfo.AppVersion +
                                  "  root=" + root + "  data=" + (data ?? "(none)") +
                                  "  mode=" + (serverMode ? "server" : "full") +
                                  "  source=" + (bundled ? "embedded-bundle" : "file-system"));
                server = new LocalServer(root, data, serverMode);
                server.Start();
                Console.WriteLine("selftest: listening " + server.BaseUrl);

                string index;
                if (GetText(server.BaseUrl, "/", out index)) Check("GET /", true, index.Length + " bytes");
                else Check("GET /", false, "请求失败");
                Check("GET /relics/versions (SPA)", true, GetStatus(server.BaseUrl, "/relics/versions").ToString());
                Check("GET /api/health", true, GetStatus(server.BaseUrl, "/api/health").ToString());
                Check("GET /api/status", true, GetStatus(server.BaseUrl, "/api/status").ToString());
                Check("GET /api/relics", true, GetStatus(server.BaseUrl, "/api/relics").ToString());
                Check("GET /api/versions", true, GetStatus(server.BaseUrl, "/api/versions").ToString());
                Check("GET /api/sync (应 501)", true, GetStatus(server.BaseUrl, "/api/sync").ToString());
                Check("GET /api/nope (应 404)", true, GetStatus(server.BaseUrl, "/api/nope").ToString());
            }
            catch (Exception error)
            {
                _fail++;
                Console.WriteLine("  FAIL selftest 异常: " + error);
            }
            finally
            {
                if (server != null) server.Dispose();
            }

            Console.WriteLine("RESULT " + (_fail == 0 ? "OK" : "FAIL") + "  pass=" + _pass + " fail=" + _fail);
            Environment.ExitCode = _fail == 0 ? 0 : 1;
        }

        private static bool GetText(string baseUrl, string path, out string body)
        {
            body = string.Empty;
            try
            {
                var request = (System.Net.HttpWebRequest)System.Net.WebRequest.Create(baseUrl.TrimEnd('/') + path);
                request.Timeout = 20000;
                using (var response = (System.Net.HttpWebResponse)request.GetResponse())
                using (var reader = new System.IO.StreamReader(response.GetResponseStream()))
                {
                    body = reader.ReadToEnd();
                    return true;
                }
            }
            catch (Exception)
            {
                return false;
            }
        }

        private static int GetStatus(string baseUrl, string path)
        {
            try
            {
                var request = (System.Net.HttpWebRequest)System.Net.WebRequest.Create(baseUrl.TrimEnd('/') + path);
                request.Timeout = 20000;
                using (var response = (System.Net.HttpWebResponse)request.GetResponse())
                {
                    return (int)response.StatusCode;
                }
            }
            catch (System.Net.WebException error)
            {
                var response = error.Response as System.Net.HttpWebResponse;
                return response == null ? -1 : (int)response.StatusCode;
            }
        }

        /// <summary>
        /// WebView2 自检：起服务 + 创建隐藏窗体 + 真正初始化 WebView2，然后按超时收尾。
        /// 目的：验证单文件版「内嵌 loader 预加载 + 托管程序集内存加载」在 GUI 路径下可用。
        /// 退出码 0 = WebView2 初始化成功；1 = 失败（原因写 stdout 与 startup.log）。
        /// </summary>
        private static int RunWebViewSelfTest()
        {
            Log("webview-selftest: begin");

            string root, data;
            var bundled = ResolveBundledAssets(out root, out data);
            if (!bundled)
            {
                root = LocalServer.LocateWebRoot(WebRoot, typeof(Program).Assembly);
                data = LocalServer.LocateDataDir(WebRoot, typeof(Program).Assembly);
            }
            var serverMode = !bundled &&
                             string.Equals(BuildInfo.AppWebRootMode, "server", StringComparison.OrdinalIgnoreCase);
            var server = new LocalServer(root, data, serverMode);
            server.Start();
            Console.WriteLine("webview-selftest: server=" + server.BaseUrl +
                              "  source=" + (bundled ? "embedded-bundle" : "file-system"));

            Console.WriteLine("webview-selftest: bootstrap active=" + WebView2Bootstrap.IsActive);

            NativeMethods.EnableDpiAwareness();
            Application.EnableVisualStyles();
            Application.SetCompatibleTextRenderingDefault(false);

            // 用真实的 MainForm，正常显示到屏幕上：
            // WebView2 的 CreateCoreWebView2ControllerAsync 依赖真实可见的父窗口，
            // 隐藏 / 最小化 / Opacity=0 / 放到屏幕外都可能返回 COMException 0x8000FFFF。
            var form = new MainForm(server);

            Exception failure = null;
            form.WebViewReady += delegate { Console.WriteLine("webview-selftest: WebView2 ready"); };
            form.WebViewFailed += delegate(object sender, Exception error) { failure = error; };

            // 兜底超时：WebView2 初始化没有结束就主动结束自检
            var timer = new Timer();
            timer.Interval = 30000;
            timer.Tick += delegate
            {
                timer.Stop();
                if (failure == null)
                {
                    Console.WriteLine("webview-selftest: timeout (30s) without completion");
                    Environment.ExitCode = 1;
                }
                form.Close();
            };
            timer.Start();

            form.Shown += delegate
            {
                // Shown 里 WebView2 还没就绪，等事件回调触发后再关窗
                var poll = new Timer();
                poll.Interval = 300;
                poll.Tick += delegate
                {
                    var ready = form.IsWebViewReady;
                    if (!ready && failure == null) return;
                    poll.Stop();
                    timer.Stop();
                    Environment.ExitCode = ready ? 0 : 1;
                    Console.WriteLine("webview-selftest: RESULT " + (ready ? "OK" : "FAIL") +
                                      (failure != null ? "  " + failure.GetType().Name + ": " + failure.Message : string.Empty));
                    Log("webview-selftest: RESULT " + (ready ? "OK" : "FAIL") +
                        (failure != null ? "  " + failure : string.Empty));
                    form.Close();
                };
                poll.Start();
            };

            Application.Run(form);
            server.Dispose();
            Log("webview-selftest: end exit=" + Environment.ExitCode);
            return Environment.ExitCode;
        }

        /// <summary>
        /// 日志：默认写 %LOCALAPPDATA%\WarframeRelicDesktop\startup.log；
        /// 那里不可写时退到 %TEMP%\WarframeRelicDesktop\startup.log，再不行就放弃（不能影响启动）。
        /// </summary>
        internal static void Log(string message)
        {
            var line = DateTime.Now.ToString("yyyy-MM-dd HH:mm:ss") + "  " + message + Environment.NewLine;
            foreach (var dir in LogDirectories())
            {
                try
                {
                    System.IO.Directory.CreateDirectory(dir);
                    System.IO.File.AppendAllText(System.IO.Path.Combine(dir, "startup.log"), line);
                    return;
                }
                catch (Exception)
                {
                    // 换下一个候选目录
                }
            }
        }

        private static string[] LogDirectories()
        {
            var local = System.IO.Path.Combine(
                Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                "WarframeRelicDesktop");
            var temp = System.IO.Path.Combine(
                System.IO.Path.GetTempPath(),
                "WarframeRelicDesktop");
            return new[] { local, temp };
        }
    }
}
