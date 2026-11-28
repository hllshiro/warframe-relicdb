using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.IO.Compression;
using System.Net;
using System.Net.Sockets;
using System.Reflection;
using System.Text;
using System.Threading;

namespace Warframe.Desktop
{
    /// <summary>
    /// 内嵌本地服务：从 http://127.0.0.1:&lt;随机端口&gt;/ 同时提供
    ///   1. 静态文件 + SPA 回退（等价于 wiki/server/http.ts 的 serveStatic）
    ///   2. /api 只读接口（等价于 wiki/server/api/*.ts 的 GET 分支）
    ///
    /// 为什么不用 file:// 直接开 index.html：
    ///   1. 前端路由是 history 模式，file:// 下刷新 /relics/versions 会 404；
    ///   2. fetch('/api/...') 在 file:// 下没有 origin，跨源必挂。
    ///
    /// 为什么手写 TcpListener 而不用 HttpListener：
    ///   HttpListener 在 .NET Framework 里要调 HTTP.sys，构造函数本身就抛
    ///   PlatformNotSupportedException（受限宿主/部分环境直接不可用）。TcpListener 只依赖
    ///   普通 socket，稳得多，而且我们只需要「静态文件 + 几个只读接口」，不值得引入依赖。
    /// 端口 0 = 让系统分配空闲端口，服务和窗口同生命周期。
    /// </summary>
    internal sealed class LocalServer : IDisposable
    {
        private const int MaxHeaderBytes = 16 * 1024;
        private const int MaxHeaderLines = 100;

        private readonly string _root;
        private readonly string _dataDir;
        private readonly bool _serverMode;
        private readonly object _cacheLock = new object();
        private TcpListener _listener;
        private volatile bool _disposed;

        private string _relicsRaw;
        private long _relicsMtime;
        private long _relicsSize;

        public LocalServer(string webRoot, string dataDir)
            : this(webRoot, dataDir, false)
        {
        }

        /// <param name="serverMode">
        /// true = 烘入的是仓库根目录（没有 dist/ 构建产物）：
        ///   /assets/* → &lt;root&gt;/dist/assets/*，其余 → &lt;root&gt;/*，HTML 回退优先 &lt;root&gt;/index.html。
        /// false = 烘入的就是可发布的站点目录（完整模式）。
        /// </param>
        public LocalServer(string webRoot, string dataDir, bool serverMode)
        {
            _root = Path.GetFullPath(webRoot);
            _dataDir = string.IsNullOrEmpty(dataDir) ? null : Path.GetFullPath(dataDir);
            _serverMode = serverMode;

            // 直接绑 0 端口，并用同一个 listener 服务，避免「探测端口→再绑定」之间的抢占窗口
            var listener = new TcpListener(IPAddress.Loopback, 0);
            listener.Start();
            _listener = listener;
            Port = ((IPEndPoint)listener.LocalEndpoint).Port;
        }

        public int Port { get; private set; }

        public string BaseUrl { get { return "http://127.0.0.1:" + Port + "/"; } }

        public string Root { get { return _root; } }

        /// <summary>数据目录（data/，含 relics.json / versions.json），可能为 null</summary>
        public string DataDir { get { return _dataDir; } }

        public void Start()
        {
            var thread = new Thread(AcceptLoop)
            {
                IsBackground = true,
                Name = "warframe-http",
            };
            thread.Start();
        }

        public void Dispose()
        {
            _disposed = true;
            try
            {
                if (_listener != null) _listener.Stop();
            }
            catch (Exception)
            {
                // 停不掉也不影响退出
            }
        }

        // ── 接受连接 ─────────────────────────────────────────────────────────

        private void AcceptLoop()
        {
            while (!_disposed)
            {
                TcpClient client;
                try
                {
                    client = _listener.AcceptTcpClient();
                }
                catch (Exception)
                {
                    if (_disposed) return;
                    Thread.Sleep(20);
                    continue;
                }

                ThreadPool.QueueUserWorkItem(delegate
                {
                    try
                    {
                        ServeClient(client);
                    }
                    catch (Exception)
                    {
                        // 客户端提前断开是常态（关窗口、切路由），不刷日志
                    }
                    finally
                    {
                        try { client.Close(); } catch (Exception) { }
                    }
                });
            }
        }

        private void ServeClient(TcpClient client)
        {
            client.ReceiveTimeout = 15000;
            client.SendTimeout = 15000;

            using (var stream = client.GetStream())
            {
                var head = ReadRequestHead(stream);
                if (head == null) return;

                var lines = head.Split(new[] { "\r\n" }, StringSplitOptions.None);
                if (lines.Length == 0 || lines[0].Length == 0)
                {
                    WriteText(stream, 400, "Bad Request", false, false);
                    return;
                }

                // 请求行： GET /path?query HTTP/1.1
                var parts = lines[0].Split(' ');
                if (parts.Length < 2)
                {
                    WriteText(stream, 400, "Bad Request", false, false);
                    return;
                }

                var method = parts[0].ToUpperInvariant();
                var rawTarget = parts[1];
                var headOnly = method == "HEAD";
                var wantsGzip = AcceptsGzip(lines);

                string pathname;
                string query;
                try
                {
                    SplitTarget(rawTarget, out pathname, out query);
                }
                catch (Exception)
                {
                    WriteText(stream, 400, "Bad Request", false, false);
                    return;
                }

                if (pathname.StartsWith("/api/", StringComparison.Ordinal))
                {
                    ServeApi(stream, method, pathname, headOnly, wantsGzip);
                    return;
                }

                if (method != "GET" && method != "HEAD")
                {
                    WriteText(stream, 405, "Method Not Allowed", false, false);
                    return;
                }

                ServeStatic(stream, pathname, headOnly, wantsGzip);
            }
        }

        // ── 请求解析 ─────────────────────────────────────────────────────────

        /// <summary>读到空行为止（只要请求头，不读 body：我们只有 GET/HEAD 与只读 API）</summary>
        private static string ReadRequestHead(Stream stream)
        {
            var buffer = new byte[MaxHeaderBytes];
            var used = 0;

            while (used < buffer.Length)
            {
                int read;
                try
                {
                    read = stream.Read(buffer, used, buffer.Length - used);
                }
                catch (IOException)
                {
                    return null; // 客户端提前断开
                }

                if (read <= 0) return null;
                used += read;

                var text = Encoding.ASCII.GetString(buffer, 0, used);
                var end = text.IndexOf("\r\n\r\n", StringComparison.Ordinal);
                if (end < 0) continue;

                var head = text.Substring(0, end);
                var lineCount = head.Split(new[] { "\r\n" }, StringSplitOptions.None).Length;
                if (lineCount > MaxHeaderLines) return null;
                return head;
            }

            return null;
        }

        private static bool AcceptsGzip(string[] headerLines)
        {
            for (var i = 1; i < headerLines.Length; i++)
            {
                var line = headerLines[i];
                if (line.StartsWith("Accept-Encoding:", StringComparison.OrdinalIgnoreCase) &&
                    line.IndexOf("gzip", StringComparison.OrdinalIgnoreCase) >= 0)
                {
                    return true;
                }
            }
            return false;
        }

        private static void SplitTarget(string target, out string pathname, out string query)
        {
            var raw = target;

            // 绝对形式 http://host/path（少见，但代理/工具可能这么发）
            if (raw.StartsWith("http://", StringComparison.OrdinalIgnoreCase) ||
                raw.StartsWith("https://", StringComparison.OrdinalIgnoreCase))
            {
                var uri = new Uri(raw);
                raw = uri.PathAndQuery;
            }

            var hash = raw.IndexOf('#');
            if (hash >= 0) raw = raw.Substring(0, hash);

            var q = raw.IndexOf('?');
            query = q >= 0 ? raw.Substring(q + 1) : string.Empty;
            pathname = Uri.UnescapeDataString(q >= 0 ? raw.Substring(0, q) : raw).Replace('\\', '/');
            if (pathname.Length == 0) pathname = "/";
        }

        // ── 静态文件（等价 server/http.ts serveStatic） ───────────────────────

        private void ServeStatic(Stream stream, string pathname, bool headOnly, bool wantsGzip)
        {
            var relative = pathname.TrimStart('/');
            if (relative.Length == 0 || pathname.EndsWith("/", StringComparison.Ordinal))
            {
                relative += "index.html";
            }

            var file = ResolveFile(relative);

            // server 模式（没有 dist/，烘入的是仓库根目录）：前端资源在 dist/assets，
            // 其余（index.html、可能的静态文件）在仓库根。对齐 node 版 bin/serve.mjs 的规则。
            if (file == null && _serverMode && relative.StartsWith("assets/", StringComparison.Ordinal))
            {
                file = ResolveFile("dist/" + relative);
            }

            if (file != null)
            {
                var type = MimeFor(file);

                // 带 hash 的构建产物可以长缓存，其余走协商（与 node 端一致）
                var cacheControl = pathname.IndexOf("/assets/", StringComparison.Ordinal) >= 0
                    ? "public, max-age=31536000, immutable"
                    : "no-cache";

                if (wantsGzip && IsCompressible(type))
                {
                    var raw = File.ReadAllBytes(file);
                    if (raw.Length > 2048)
                    {
                        var gz = Gzip(raw);
                        WriteBytes(stream, 200, type, gz, headOnly, true, cacheControl, true);
                        return;
                    }
                }

                WriteFile(stream, file, type, cacheControl, headOnly);
                return;
            }

            // 静态资源 404 就别退回 index.html
            if (Path.GetExtension(relative).Length > 0)
            {
                WriteText(stream, 404, "Not Found", headOnly, false);
                return;
            }

            var index = Path.Combine(_root, "index.html");
            if (File.Exists(index))
            {
                WriteFile(stream, index, "text/html; charset=utf-8", "no-cache", headOnly);
                return;
            }

            if (_serverMode)
            {
                var distIndex = Path.Combine(_root, "dist", "index.html");
                if (File.Exists(distIndex))
                {
                    WriteFile(stream, distIndex, "text/html; charset=utf-8", "no-cache", headOnly);
                    return;
                }
            }

            WriteText(stream, 404, "还没有构建前端（缺少 index.html / dist/index.html）。", headOnly, false);
        }

        /// <summary>把相对路径解析成真实文件，并挡住 ../ 穿越</summary>
        private string ResolveFile(string relative)
        {
            string full;
            try
            {
                full = Path.GetFullPath(Path.Combine(_root, relative.Replace('/', Path.DirectorySeparatorChar)));
            }
            catch (Exception)
            {
                return null;
            }

            if (!full.StartsWith(_root + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase)) return null;
            if (Directory.Exists(full)) return null;
            return File.Exists(full) ? full : null;
        }

        // ── /api（等价 server/index.ts 的只读分支） ──────────────────────────

        private void ServeApi(Stream stream, string method, string pathname, bool headOnly, bool wantsGzip)
        {
            if (method == "OPTIONS")
            {
                WriteText(stream, 204, string.Empty, true, false);
                return;
            }

            if (method != "GET" && method != "HEAD")
            {
                WriteJSON(stream, 405, "{\"ok\":false,\"error\":\"只支持 GET / HEAD\"}", headOnly, wantsGzip);
                return;
            }

            switch (pathname)
            {
                case "/api/health":
                    WriteJSON(stream, 200,
                        "{\"ok\":true,\"uptimeSec\":" + (int)((DateTime.UtcNow - _startedUtc).TotalSeconds) +
                        ",\"node\":\"desktop\",\"app\":\"WarframeRelicDesktop\",\"version\":\"" +
                        JsonString(BuildInfo.AppVersion) + "\"}", headOnly, wantsGzip);
                    return;

                case "/api/status":
                    WriteJSON(stream, 200, BuildStatus(), headOnly, wantsGzip);
                    return;

                case "/api/relics":
                {
                    string raw;
                    try
                    {
                        raw = GetRelicsRaw();
                    }
                    catch (Exception error)
                    {
                        WriteJSON(stream, 500, "{\"ok\":false,\"error\":" + JsonString(error.Message) + "}", headOnly, wantsGzip);
                        return;
                    }

                    if (raw == null)
                    {
                        WriteJSON(stream, 503,
                            "{\"ok\":false,\"error\":" +
                            JsonString("桌面版找不到数据文件：" + RelicsPath() + "。请把 data 目录放在站点目录旁边，或重新运行 build-desktop.ps1。") +
                            "}", headOnly, wantsGzip);
                        return;
                    }

                    WriteJSON(stream, 200, raw, headOnly, wantsGzip);
                    return;
                }

                case "/api/versions":
                {
                    var path = Path.Combine(_dataDir ?? string.Empty, "versions.json");
                    if (_dataDir == null || !File.Exists(path))
                    {
                        WriteJSON(stream, 404, "{\"ok\":false,\"error\":\"没有 data/versions.json\"}", headOnly, wantsGzip);
                        return;
                    }
                    WriteJSON(stream, 200, File.ReadAllText(path, Encoding.UTF8), headOnly, wantsGzip);
                    return;
                }

                case "/api/sync":
                    WriteJSON(stream, 501,
                        "{\"ok\":false,\"error\":" +
                        JsonString("桌面版是离线的静态壳，不能在线同步数据。请在有 Node.js 的环境里用 `node scripts/sync-relics.ts` 更新 data/relics.json 后重新构建。") +
                        ",\"relics\":0,\"items\":0,\"logs\":[]}", headOnly, wantsGzip);
                    return;

                default:
                    WriteJSON(stream, 404,
                        "{\"ok\":false,\"error\":" + JsonString("未知接口 " + method + " " + pathname) + "}",
                        headOnly, wantsGzip);
                    return;
            }
        }

        private readonly DateTime _startedUtc = DateTime.UtcNow;

        private string RelicsPath()
        {
            return _dataDir == null ? "data/relics.json（未找到）" : Path.Combine(_dataDir, "relics.json");
        }

        /// <summary>读 data/relics.json，按 mtime+size 缓存原文（对齐 server/store.ts）</summary>
        private string GetRelicsRaw()
        {
            if (_dataDir == null) return null;
            var path = Path.Combine(_dataDir, "relics.json");
            var info = new FileInfo(path);
            if (!info.Exists) return null;

            var mtime = info.LastWriteTimeUtc.Ticks;
            lock (_cacheLock)
            {
                if (_relicsRaw != null && _relicsMtime == mtime && _relicsSize == info.Length) return _relicsRaw;
                var raw = File.ReadAllText(path, Encoding.UTF8);
                _relicsRaw = raw;
                _relicsMtime = mtime;
                _relicsSize = info.Length;
                return raw;
            }
        }

        /// <summary>拼 /api/status：文件存在性 + 体积 + 年龄 + stats（从 relics.json 里抠）</summary>
        private string BuildStatus()
        {
            var builder = new StringBuilder();
            builder.Append("{\"ok\":true,\"exists\":");

            if (_dataDir == null)
            {
                builder.Append("false,\"path\":\"\",\"bytes\":0,\"mtime\":null,\"ageSec\":null,\"stats\":null}");
                return builder.ToString();
            }

            var path = Path.Combine(_dataDir, "relics.json");
            var info = new FileInfo(path);
            if (!info.Exists)
            {
                builder.Append("false,\"path\":").Append(JsonString(path));
                builder.Append(",\"bytes\":0,\"mtime\":null,\"ageSec\":null,\"stats\":null}");
                return builder.ToString();
            }

            var age = (long)Math.Round((DateTime.UtcNow - info.LastWriteTimeUtc).TotalSeconds);
            builder.Append("true,\"path\":").Append(JsonString(path));
            builder.Append(",\"bytes\":").Append(info.Length);
            builder.Append(",\"mtime\":").Append(JsonString(info.LastWriteTimeUtc.ToString("yyyy-MM-ddTHH:mm:ss.fffZ")));
            builder.Append(",\"ageSec\":").Append(age);
            builder.Append(",\"stats\":");

            var raw = GetRelicsRaw();
            var stats = raw == null ? null : ExtractStats(raw);
            builder.Append(stats ?? "null");
            builder.Append('}');
            return builder.ToString();
        }

        /// <summary>
        /// 从 relics.json 原文里取出顶层 stats 对象（不引入 JSON 解析器，按括号配平 + 字符串感知扫描）。
        /// 找不到或格式不对就返回 null，前端本来也容错。
        /// </summary>
        private static string ExtractStats(string json)
        {
            var key = json.IndexOf("\"stats\"", StringComparison.Ordinal);
            if (key < 0) return null;

            var colon = json.IndexOf(':', key + 7);
            if (colon < 0) return null;

            var start = colon + 1;
            while (start < json.Length && char.IsWhiteSpace(json[start])) start++;
            if (start >= json.Length || json[start] != '{') return null;

            var depth = 0;
            var inString = false;
            var escaped = false;
            for (var i = start; i < json.Length; i++)
            {
                var c = json[i];
                if (inString)
                {
                    if (escaped) escaped = false;
                    else if (c == '\\') escaped = true;
                    else if (c == '"') inString = false;
                    continue;
                }

                if (c == '"') { inString = true; continue; }
                if (c == '{') depth++;
                else if (c == '}')
                {
                    depth--;
                    if (depth == 0) return json.Substring(start, i - start + 1);
                }
            }
            return null;
        }

        // ── 响应写出 ─────────────────────────────────────────────────────────

        private static void WriteJSON(Stream stream, int status, string json, bool headOnly, bool wantsGzip)
        {
            var raw = Encoding.UTF8.GetBytes(json);
            if (wantsGzip && raw.Length > 1024)
            {
                WriteBytes(stream, status, "application/json; charset=utf-8", Gzip(raw), headOnly, true, "no-store", true);
                return;
            }
            WriteBytes(stream, status, "application/json; charset=utf-8", raw, headOnly, false, "no-store", true);
        }

        private static void WriteFile(Stream stream, string file, string type, string cacheControl, bool headOnly)
        {
            var info = new FileInfo(file);
            var header = new StringBuilder();
            header.Append("HTTP/1.1 200 OK\r\n");
            header.Append("Content-Type: ").Append(type).Append("\r\n");
            header.Append("Content-Length: ").Append(info.Length).Append("\r\n");
            header.Append("Cache-Control: ").Append(cacheControl).Append("\r\n");
            header.Append("Connection: keep-alive\r\n");
            header.Append("\r\n");

            var head = Encoding.ASCII.GetBytes(header.ToString());
            stream.Write(head, 0, head.Length);
            if (headOnly) return;

            using (var source = new FileStream(file, FileMode.Open, FileAccess.Read, FileShare.Read))
            {
                var buffer = new byte[64 * 1024];
                int read;
                while ((read = source.Read(buffer, 0, buffer.Length)) > 0)
                {
                    stream.Write(buffer, 0, read);
                }
            }
        }

        private static void WriteBytes(
            Stream stream,
            int status,
            string contentType,
            byte[] body,
            bool headOnly,
            bool gzip,
            string cacheControl,
            bool noSniff)
        {
            var header = new StringBuilder();
            header.Append("HTTP/1.1 ").Append(status).Append(' ').Append(ReasonFor(status)).Append("\r\n");
            header.Append("Content-Type: ").Append(contentType).Append("\r\n");
            header.Append("Content-Length: ").Append(body.Length).Append("\r\n");
            header.Append("Cache-Control: ").Append(cacheControl).Append("\r\n");
            if (noSniff) header.Append("X-Content-Type-Options: nosniff\r\n");
            if (gzip)
            {
                header.Append("Content-Encoding: gzip\r\n");
                header.Append("Vary: Accept-Encoding\r\n");
            }
            header.Append("Connection: keep-alive\r\n");
            header.Append("\r\n");

            var head = Encoding.ASCII.GetBytes(header.ToString());
            stream.Write(head, 0, head.Length);
            if (!headOnly) stream.Write(body, 0, body.Length);
        }

        private static void WriteText(Stream stream, int status, string text, bool headOnly, bool noSniff)
        {
            var body = Encoding.UTF8.GetBytes(text);
            var header = new StringBuilder();
            header.Append("HTTP/1.1 ").Append(status).Append(' ').Append(ReasonFor(status)).Append("\r\n");
            header.Append("Content-Type: text/plain; charset=utf-8\r\n");
            header.Append("Content-Length: ").Append(body.Length).Append("\r\n");
            header.Append("Connection: close\r\n");
            header.Append("\r\n");

            var head = Encoding.ASCII.GetBytes(header.ToString());
            stream.Write(head, 0, head.Length);
            if (!headOnly) stream.Write(body, 0, body.Length);
        }

        private static string ReasonFor(int status)
        {
            switch (status)
            {
                case 200: return "OK";
                case 204: return "No Content";
                case 400: return "Bad Request";
                case 404: return "Not Found";
                case 405: return "Method Not Allowed";
                case 500: return "Internal Server Error";
                case 501: return "Not Implemented";
                case 503: return "Service Unavailable";
                default: return "Internal Server Error";
            }
        }

        internal static byte[] Gzip(byte[] raw)
        {
            using (var output = new MemoryStream())
            {
                using (var gz = new GZipStream(output, CompressionMode.Compress, true))
                {
                    gz.Write(raw, 0, raw.Length);
                }
                return output.ToArray();
            }
        }

        /// <summary>最小 JSON 字符串转义（只用于我们自己拼的错误消息与路径）</summary>
        internal static string JsonString(string value)
        {
            if (value == null) return "null";
            var builder = new StringBuilder(value.Length + 2);
            builder.Append('"');
            foreach (var c in value)
            {
                switch (c)
                {
                    case '"': builder.Append("\\\""); break;
                    case '\\': builder.Append("\\\\"); break;
                    case '\n': builder.Append("\\n"); break;
                    case '\r': builder.Append("\\r"); break;
                    case '\t': builder.Append("\\t"); break;
                    default:
                        if (c < ' ') builder.Append("\\u").Append(((int)c).ToString("x4"));
                        else builder.Append(c);
                        break;
                }
            }
            builder.Append('"');
            return builder.ToString();
        }

        // ── 工具 ─────────────────────────────────────────────────────────────

        private static bool IsCompressible(string type)
        {
            return type.StartsWith("text/", StringComparison.OrdinalIgnoreCase)
                || type.StartsWith("application/json", StringComparison.OrdinalIgnoreCase)
                || type.StartsWith("application/javascript", StringComparison.OrdinalIgnoreCase)
                || type.StartsWith("image/svg", StringComparison.OrdinalIgnoreCase);
        }

        internal static string MimeFor(string file)
        {
            switch (Path.GetExtension(file).ToLowerInvariant())
            {
                case ".html": return "text/html; charset=utf-8";
                case ".js":
                case ".mjs":
                case ".cjs": return "text/javascript; charset=utf-8";
                case ".css": return "text/css; charset=utf-8";
                case ".json": return "application/json; charset=utf-8";
                case ".map": return "application/json; charset=utf-8";
                case ".svg": return "image/svg+xml";
                case ".png": return "image/png";
                case ".jpg":
                case ".jpeg": return "image/jpeg";
                case ".gif": return "image/gif";
                case ".webp": return "image/webp";
                case ".ico": return "image/x-icon";
                case ".woff": return "font/woff";
                case ".woff2": return "font/woff2";
                case ".ttf": return "font/ttf";
                case ".otf": return "font/otf";
                case ".txt": return "text/plain; charset=utf-8";
                case ".wasm": return "application/wasm";
                default: return "application/octet-stream";
            }
        }

        /// <summary>定位内嵌的 dist/。优先用构建注入的绝对路径，其次认 exe 边上、再往上几层。</summary>
        public static string LocateWebRoot(string injected, Assembly assembly)
        {
            if (!string.IsNullOrEmpty(injected) && Directory.Exists(injected) && File.Exists(Path.Combine(injected, "index.html")))
                return injected;

            var baseDir = assembly == null ? null : Path.GetDirectoryName(assembly.Location);
            if (string.IsNullOrEmpty(baseDir)) baseDir = Environment.CurrentDirectory;

            for (var depth = 0; depth < 4; depth++)
            {
                var dir = baseDir;
                for (var i = 0; i < depth; i++) dir = Path.GetDirectoryName(dir);
                if (string.IsNullOrEmpty(dir)) break;

                var candidate = Path.Combine(dir, "dist");
                if (File.Exists(Path.Combine(candidate, "index.html"))) return candidate;

                var exeNear = Path.Combine(dir, "index.html");
                if (File.Exists(exeNear)) return dir;
            }

            throw new DirectoryNotFoundException(
                "找不到网站文件（dist/index.html）。请把 exe 放在 wiki 目录下，或重新运行 build-desktop.ps1");
        }

        /// <summary>
        /// 定位数据目录 data/（含 relics.json、versions.json）。
        ///   1. 站点目录的上一级（wiki/dist → wiki/data，node 版的默认布局）
        ///   2. 站点目录自己（有人把 data 一起拷进 dist）
        ///   3. exe 边上 / 上一层的 data
        /// 找不到就返回 null，前端会显示「加载失败」而不是白屏。
        /// </summary>
        public static string LocateDataDir(string webRoot, Assembly assembly)
        {
            var candidates = new List<string>();
            if (!string.IsNullOrEmpty(webRoot))
            {
                // 站点目录的上一级（wiki/dist → wiki/data，node 版的默认布局）、站点目录自己
                var parent = Path.GetDirectoryName(webRoot.TrimEnd(
                    Path.DirectorySeparatorChar, Path.AltDirectorySeparatorChar));
                if (!string.IsNullOrEmpty(parent)) candidates.Add(Path.Combine(parent, "data"));
                candidates.Add(Path.Combine(webRoot, "data"));
            }

            var baseDir = assembly == null ? null : Path.GetDirectoryName(assembly.Location);
            if (!string.IsNullOrEmpty(baseDir))
            {
                candidates.Add(Path.Combine(baseDir, "data"));
                var parent = Path.GetDirectoryName(baseDir);
                if (!string.IsNullOrEmpty(parent)) candidates.Add(Path.Combine(parent, "data"));
            }

            foreach (var dir in candidates)
            {
                if (!string.IsNullOrEmpty(dir) && File.Exists(Path.Combine(dir, "relics.json"))) return dir;
            }
            return null;
        }

        public void Log()
        {
            foreach (var line in new[] { "base=" + BaseUrl, "root=" + _root, "data=" + (_dataDir ?? "(none)") })
                Debug.Print(line);
        }
    }
}
