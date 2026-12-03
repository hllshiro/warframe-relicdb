using System;
using System.Drawing;
using System.IO;
using System.Reflection;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace Warframe.Desktop
{
    /// <summary>
    /// WebView2 外壳：起一个本地静态服务，把站点的 dist/ 用 WebView2 显示出来。
    /// 额外提供菜单栏、刷新/后退快捷键、外部链接交给系统浏览器。
    /// </summary>
    internal sealed class MainForm : Form
    {
        private const string AppTitle = "Warframe 资料站";

        private readonly LocalServer _server;
        private readonly WebView2 _web;
        private readonly MenuStrip _menu;
        private readonly string _homeUrl;
        private readonly Icon _ownIcon;
        private bool _webViewReady;

        /// <summary>WebView2 初始化完成（供 --webview-selftest 判断）</summary>
        internal bool IsWebViewReady { get { return _webViewReady; } }

        /// <summary>WebView2 初始化成功</summary>
        internal event EventHandler WebViewReady;

        /// <summary>WebView2 初始化失败</summary>
        internal event EventHandler<Exception> WebViewFailed;

        public MainForm(LocalServer server)
        {
            _server = server;
            _homeUrl = server.BaseUrl;

            NativeMethods.EnableDpiAwareness();

            SuspendLayout();
            Text = AppTitle + " " + BuildInfo.AppVersion;
            StartPosition = FormStartPosition.CenterScreen;
            MinimumSize = new Size(880, 560);
            ClientSize = new Size(1440, 900);
            BackColor = Color.FromArgb(18, 20, 28);
            AutoScaleMode = AutoScaleMode.Dpi;

            _ownIcon = LoadIconSafely();
            if (_ownIcon != null) Icon = _ownIcon;

            _menu = BuildMenu();
            Controls.Add(_menu);

            _web = new WebView2();
            _web.Dock = DockStyle.Fill;
            _web.DefaultBackgroundColor = Color.FromArgb(18, 20, 28);
            Controls.Add(_web);
            _web.BringToFront();

            KeysPreview.Install(this);

            Load += OnLoad;
            FormClosed += OnClosed;
            ResumeLayout(false);
            PerformLayout();
        }

        private Icon LoadIconSafely()
        {
            try
            {
                return NativeMethods.LoadAppIcon();
            }
            catch (Exception)
            {
                return NativeMethods.FallbackIcon();
            }
        }

        private MenuStrip BuildMenu()
        {
            var menu = new MenuStrip();
            menu.Dock = DockStyle.Top;

            var file = new ToolStripMenuItem("文件(&F)");
            file.DropDownItems.Add(new ToolStripMenuItem("刷新(&R)", null, delegate { ReloadPage(); }));
            file.DropDownItems.Add(new ToolStripSeparator());
            file.DropDownItems.Add(new ToolStripMenuItem("退出(&X)", null, delegate { Close(); }));

            var nav = new ToolStripMenuItem("导航(&G)");
            nav.DropDownItems.Add(new ToolStripMenuItem("回到首页(&H)", null, delegate { NavigateSafe(_homeUrl); }));
            nav.DropDownItems.Add(new ToolStripMenuItem("后退(&B)", null, delegate { GoBack(); }));
            nav.DropDownItems.Add(new ToolStripMenuItem("前进(&F)", null, delegate { GoForward(); }));

            var view = new ToolStripMenuItem("视图(&V)");
            view.DropDownItems.Add(new ToolStripMenuItem("放大(&I)", null, delegate { ChangeZoom(0.1); }));
            view.DropDownItems.Add(new ToolStripMenuItem("缩小(&O)", null, delegate { ChangeZoom(-0.1); }));
            view.DropDownItems.Add(new ToolStripMenuItem("原始大小(&T)", null, delegate { SetZoom(1.0); }));
            view.DropDownItems.Add(new ToolStripSeparator());
            view.DropDownItems.Add(new ToolStripMenuItem("开发者工具(&D)", null, delegate { OpenDevTools(); }));
            view.DropDownItems.Add(new ToolStripMenuItem("全屏(&U)", null, delegate { ToggleFullscreen(); }));

            var help = new ToolStripMenuItem("帮助(&H)");
            help.DropDownItems.Add(new ToolStripMenuItem("关于(&A)", null, delegate { ShowAbout(); }));

            menu.Items.Add(file);
            menu.Items.Add(nav);
            menu.Items.Add(view);
            menu.Items.Add(help);
            return menu;
        }

        /// <summary>菜单与快捷键共用的动作入口（KeysPreview 从消息泵里调这里）</summary>
        internal void HandleShortcut(string action)
        {
            switch (action)
            {
                case "back": GoBack(); break;
                case "forward": GoForward(); break;
                case "home": NavigateSafe(_homeUrl); break;
                case "reload": ReloadPage(); break;
                case "fullscreen": ToggleFullscreen(); break;
                case "devtools": OpenDevTools(); break;
                case "zoom-in": ChangeZoom(0.1); break;
                case "zoom-out": ChangeZoom(-0.1); break;
                case "zoom-reset": SetZoom(1.0); break;
            }
        }

        private async void OnLoad(object sender, EventArgs e)
        {
            try
            {
                var userData = ResolveUserDataFolder();
                Directory.CreateDirectory(userData);

                // 换过位置的旧数据目录：提示用户，别让人以为记录丢了
                try
                {
                    var orphan = FindOrphanUserDataFolder(userData);
                    if (orphan != null)
                    {
                        Program.Log("note: 另一处 userDataFolder（旧版本遗留）里有记录，未自动合并: " + orphan);
                        Program.Log("note: 需要迁移就在旧版本里用「已拥有」面板导出 JSON，再到本版本导入。");
                    }
                }
                catch (Exception)
                {
                    // 只是提示，失败无所谓
                }

                Program.Log("webview2 userDataFolder: " + userData);

                var options = new CoreWebView2EnvironmentOptions("--disable-features=msWebOOUI,msPdfOOUI");
                var env = await CoreWebView2Environment.CreateAsync(null, userData, options);
                await _web.EnsureCoreWebView2Async(env);

                var core = _web.CoreWebView2;
                core.Settings.AreDefaultContextMenusEnabled = true;
                core.Settings.IsStatusBarEnabled = false;
                core.Settings.AreDevToolsEnabled = true;
                core.Settings.IsZoomControlEnabled = true;
                core.Settings.AreBrowserAcceleratorKeysEnabled = true;

                core.NewWindowRequested += OnNewWindowRequested;
                core.DownloadStarting += OnDownloadStarting;

                // 新建窗口 / 页面加载后，标题会回到我们自己带的版本号，避免被网页标题覆盖
                if (Icon == null) core.DocumentTitleChanged += delegate { Text = AppTitle + " " + BuildInfo.AppVersion; };

                TryDarkTitleBar();
                core.Navigate(_homeUrl);

                _webViewReady = true;
                var readyHandler = WebViewReady;
                if (readyHandler != null) readyHandler(this, EventArgs.Empty);
            }
            catch (Exception error)
            {
                var failedHandler = WebViewFailed;
                if (failedHandler != null) failedHandler(this, error);
                ShowFatal(error);
            }
        }

        private void TryDarkTitleBar()
        {
            try
            {
                NativeMethods.UseImmersiveDarkMode(Handle, true);
                NativeMethods.SetWindowTheme(Handle, "DarkMode_Explorer", null);
            }
            catch (Exception)
            {
                // 老系统没有深色标题栏，不重要
            }
        }

        /// <summary>
        /// WebView2 的数据目录（缓存 / cookie / IndexedDB / GPU shader）。
        ///
        /// **必须和 EmbeddedAssets 用同一个根**：已拥有记录存在 IndexedDB 里，
        /// IndexedDB 就在这个目录下。两边曾经各自探测「哪里能写」，
        /// 探测结果一旦不一致（换成别的 exe、可写性变了），
        /// 数据目录就会漂走，用户看到的就是「新 exe 读不到旧记录」。
        /// 现在统一由 EmbeddedAssets.UserDataRoot() 给出固定根，
        /// 目录已经能建出来就认为可用；真不可写时 WebView2 自己会报错，
        /// Program.Log 里能看到具体原因，不会再静默换地方。
        /// </summary>
        private static string ResolveUserDataFolder()
        {
            var appName = "WarframeRelicDesktop";
            return Path.Combine(EmbeddedAssets.UserDataRoot(), appName);
        }

        /// <summary>
        /// 找出「另一处」userDataFolder（旧版本遗留）。
        /// 只用于写日志提示，不做自动搬运 —— 搬 IndexedDB 目录风险远大于收益，
        /// 真要迁数据请在界面「已拥有」面板里导出 / 导入 JSON。
        /// </summary>
        private static string FindOrphanUserDataFolder(string current)
        {
            var candidates = new System.Collections.Generic.List<string>(2);
            var appName = "WarframeRelicDesktop";

            var temp = Path.GetTempPath();
            if (!string.IsNullOrEmpty(temp)) candidates.Add(Path.Combine(temp, appName));

            try
            {
                var exeDir = Path.GetDirectoryName(typeof(MainForm).Assembly.Location);
                if (!string.IsNullOrEmpty(exeDir)) candidates.Add(Path.Combine(exeDir, appName + ".userdata"));
            }
            catch (Exception)
            {
                // 忽略
            }

            foreach (var candidate in candidates)
            {
                if (string.Equals(candidate, current, StringComparison.OrdinalIgnoreCase)) continue;
                // 有 EBWebView 才算真的被用过
                if (Directory.Exists(Path.Combine(candidate, "EBWebView"))) return candidate;
            }

            return null;
        }

        private void OnNewWindowRequested(object sender, CoreWebView2NewWindowRequestedEventArgs e)
        {
            // 站内的 target=_blank 也留在壳里；站外链接交给系统默认浏览器
            var uri = e.Uri ?? string.Empty;
            if (uri.StartsWith(_homeUrl, StringComparison.OrdinalIgnoreCase))
            {
                e.Handled = true;
                NavigateSafe(uri);
                return;
            }

            e.Handled = true;
            OpenExternal(uri);
        }

        private void OnDownloadStarting(object sender, CoreWebView2DownloadStartingEventArgs e)
        {
            try
            {
                var downloads = Path.Combine(
                    Environment.GetFolderPath(Environment.SpecialFolder.UserProfile),
                    "Downloads");
                Directory.CreateDirectory(downloads);
                var name = Path.GetFileName(e.ResultFilePath);
                if (string.IsNullOrEmpty(name)) name = "download.bin";
                e.ResultFilePath = Path.Combine(downloads, name);
            }
            catch (Exception)
            {
                // 保底交给 WebView2 自己的默认路径
            }
        }

        private void OpenExternal(string uri)
        {
            if (string.IsNullOrEmpty(uri)) return;
            try
            {
                System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo(uri)
                {
                    UseShellExecute = true,
                });
            }
            catch (Exception)
            {
                // 没装浏览器也没办法
            }
        }

        private void NavigateSafe(string uri)
        {
            try
            {
                if (_web.CoreWebView2 != null) _web.CoreWebView2.Navigate(uri);
            }
            catch (Exception)
            {
                // 还没初始化完就算了
            }
        }

        private void ReloadPage()
        {
            try
            {
                // C# 5（.NET Framework 4.x 自带 csc）：不能用 ?. / ??，老老实实判空
                var core = _web.CoreWebView2;
                if (core != null) core.Reload();
                else NavigateSafe(_homeUrl);
            }
            catch (Exception)
            {
                NavigateSafe(_homeUrl);
            }
        }

        private void GoBack()
        {
            try
            {
                // 导航状态直接挂在 CoreWebView2 上：CanGoBack / CanGoForward / GoBack() / GoForward()
                var core = _web.CoreWebView2;
                if (core != null && core.CanGoBack) core.GoBack();
            }
            catch (Exception)
            {
                // 忽略
            }
        }

        private void GoForward()
        {
            try
            {
                var core = _web.CoreWebView2;
                if (core != null && core.CanGoForward) core.GoForward();
            }
            catch (Exception)
            {
                // 忽略
            }
        }

        private void OpenDevTools()
        {
            try
            {
                var core = _web.CoreWebView2;
                if (core != null) core.OpenDevToolsWindow();
            }
            catch (Exception)
            {
                // 未初始化
            }
        }

        // 缩放状态自己记：ZoomFactor 在 WebView2 控件上是属性，
        // CoreWebView2（Core 库里）没有这个属性，别读 core.ZoomFactor。
        private double _zoom = 1.0;

        private void SetZoom(double factor)
        {
            try
            {
                var core = _web.CoreWebView2;
                if (core == null) return;
                _zoom = Math.Max(0.5, Math.Min(3.0, factor));
                core.Settings.AreDefaultContextMenusEnabled = true;
                _web.ZoomFactor = _zoom;
            }
            catch (Exception)
            {
                // 忽略
            }
        }

        private void ChangeZoom(double delta)
        {
            SetZoom(_zoom + delta);
        }

        private bool _fullscreen;
        private FormBorderStyle _styleBeforeFullscreen = FormBorderStyle.Sizable;
        private Rectangle _boundsBeforeFullscreen;

        private void ToggleFullscreen()
        {
            if (!_fullscreen)
            {
                _boundsBeforeFullscreen = Bounds;
                _styleBeforeFullscreen = FormBorderStyle;
                FormBorderStyle = FormBorderStyle.None;
                WindowState = FormWindowState.Maximized;
                _fullscreen = true;
            }
            else
            {
                WindowState = FormWindowState.Normal;
                FormBorderStyle = _styleBeforeFullscreen;
                Bounds = _boundsBeforeFullscreen;
                _fullscreen = false;
            }
        }

        private void ShowAbout()
        {
            var text =
                AppTitle + "  v" + BuildInfo.AppVersion + Environment.NewLine + Environment.NewLine +
                "本地服务： " + _server.BaseUrl + Environment.NewLine +
                "站点目录： " + _server.Root + Environment.NewLine +
                "数据目录： " + (_server.DataDir ?? "（未找到 data/relics.json，页面会提示加载失败）") + Environment.NewLine + Environment.NewLine +
                "快捷键： F5 刷新 / F11 全屏 / F12 开发者工具 / Alt+← 后退 / Ctrl+± 缩放";
            MessageBox.Show(this, text, "关于", MessageBoxButtons.OK, MessageBoxIcon.Information);
        }

        private void ShowFatal(Exception error)
        {
            // 必须留痕：GUI 版没有控制台，只画个 Label 等于把根因咽掉
            Program.Log("webview2 fatal: " + error.GetType().FullName + ": " + error.Message);
            Program.Log("stack: " + error.StackTrace);

            _web.Visible = false;
            var hint = error is WebView2RuntimeNotFoundException
                ? "这台机器没有安装 WebView2 运行时。\n请安装 Microsoft Edge WebView2 Runtime 后重试。"
                : "界面初始化失败：\n" + error.Message;

            var label = new Label();
            label.Dock = DockStyle.Fill;
            label.TextAlign = ContentAlignment.MiddleCenter;
            label.ForeColor = Color.FromArgb(230, 232, 240);
            label.Font = new Font("Microsoft YaHei UI", 11f);
            label.Text = hint + "\n\n本地服务： " + _server.BaseUrl;
            Controls.Add(label);
            label.BringToFront();
        }

        private void OnClosed(object sender, FormClosedEventArgs e)
        {
            try
            {
                _server.Dispose();
            }
            catch (Exception)
            {
                // 退出流程里不用管
            }

            if (_ownIcon != null) _ownIcon.Dispose();
        }
    }
}
