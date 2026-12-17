using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Globalization;
using System.IO;
using System.Net;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace Aviary
{
    internal static class Api
    {
        public const string Base = "http://127.0.0.1:8123";
        private static readonly JavaScriptSerializer Json = new JavaScriptSerializer();

        public static string Get(string path)
        {
            var req = (HttpWebRequest)WebRequest.Create(Base + path);
            req.Proxy = null;
            req.Timeout = 4000;
            req.ReadWriteTimeout = 4000;
            using (var resp = (HttpWebResponse)req.GetResponse())
            using (var reader = new StreamReader(resp.GetResponseStream(), Encoding.UTF8))
            {
                return reader.ReadToEnd();
            }
        }

        public static Dictionary<string, object> GetDict(string path)
        {
            return Json.Deserialize<Dictionary<string, object>>(Get(path));
        }

        public static Dictionary<string, object> Post(string path, string body)
        {
            var req = (HttpWebRequest)WebRequest.Create(Base + path);
            req.Proxy = null;
            req.Method = "POST";
            req.ContentType = "application/json";
            req.Timeout = 15000;
            req.ReadWriteTimeout = 15000;
            var data = Encoding.UTF8.GetBytes(body ?? "{}");
            req.ContentLength = data.Length;
            using (var stream = req.GetRequestStream()) stream.Write(data, 0, data.Length);
            using (var resp = (HttpWebResponse)req.GetResponse())
            using (var reader = new StreamReader(resp.GetResponseStream(), Encoding.UTF8))
            {
                return Json.Deserialize<Dictionary<string, object>>(reader.ReadToEnd());
            }
        }

        public static List<Dictionary<string, object>> GetList(string path)
        {
            return Json.Deserialize<List<Dictionary<string, object>>>(Get(path));
        }

        public static bool Online()
        {
            try
            {
                var req = (HttpWebRequest)WebRequest.Create(Base + "/api/stats");
                req.Proxy = null;
                req.Timeout = 1200;
                req.ReadWriteTimeout = 1200;
                using (var resp = (HttpWebResponse)req.GetResponse())
                {
                    return resp.StatusCode == HttpStatusCode.OK;
                }
            }
            catch
            {
                return false;
            }
        }
    }

    internal static class Native
    {
        [DllImport("user32.dll")]
        public static extern bool RegisterHotKey(IntPtr hWnd, int id, uint fsModifiers, uint vk);

        [DllImport("user32.dll")]
        public static extern bool UnregisterHotKey(IntPtr hWnd, int id);

        [DllImport("dwmapi.dll")]
        public static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int value, int size);

        [DllImport("user32.dll")]
        public static extern bool SetProcessDpiAwarenessContext(IntPtr context);

        [DllImport("user32.dll")]
        public static extern bool SetForegroundWindow(IntPtr hWnd);

        [DllImport("user32.dll")]
        public static extern bool ReleaseCapture();

        [DllImport("user32.dll")]
        public static extern IntPtr SendMessage(IntPtr hWnd, int msg, int wParam, int lParam);

        [DllImport("user32.dll")]
        public static extern bool SetWindowPos(IntPtr hWnd, IntPtr after, int x, int y, int cx, int cy, uint flags);

        [DllImport("kernel32.dll", CharSet = CharSet.Unicode)]
        public static extern bool SetDllDirectory(string path);

        public static readonly IntPtr HWND_TOPMOST = new IntPtr(-1);
        public static readonly IntPtr HWND_NOTOPMOST = new IntPtr(-2);
        public const uint SWP_NOSIZE = 0x0001;
        public const uint SWP_NOMOVE = 0x0002;
        public const uint SWP_NOACTIVATE = 0x0010;

        public const int MOD_ALT = 0x1;
        public const int MOD_CONTROL = 0x2;
        public const int MOD_NOREPEAT = 0x4000;
    }

    internal sealed class CaptionButton : Button
    {
        public enum Glyph { Minimize, Maximize, Restore, Close }

        public Glyph Kind;
        private bool _hover;

        public CaptionButton()
        {
            FlatStyle = FlatStyle.Flat;
            FlatAppearance.BorderSize = 0;
            Text = "";
            TabStop = false;
            SetStyle(ControlStyles.UserPaint | ControlStyles.AllPaintingInWmPaint |
                     ControlStyles.OptimizedDoubleBuffer | ControlStyles.ResizeRedraw, true);
        }

        protected override void OnMouseEnter(EventArgs e)
        {
            _hover = true;
            Invalidate();
            base.OnMouseEnter(e);
        }

        protected override void OnMouseLeave(EventArgs e)
        {
            _hover = false;
            Invalidate();
            base.OnMouseLeave(e);
        }

        protected override void OnPaint(PaintEventArgs e)
        {
            var g = e.Graphics;
            g.SmoothingMode = SmoothingMode.AntiAlias;
            g.PixelOffsetMode = PixelOffsetMode.HighQuality;

            Color bg;
            if (Kind == Glyph.Close && _hover) bg = Color.FromArgb(196, 43, 28);
            else if (_hover) bg = Color.FromArgb(30, 36, 48);
            else bg = Color.FromArgb(16, 19, 25);
            using (var brush = new SolidBrush(bg)) g.FillRectangle(brush, ClientRectangle);

            var fg = _hover ? Color.White : Color.FromArgb(196, 202, 214);
            using (var pen = new Pen(fg, 1f))
            {
                pen.StartCap = LineCap.Round;
                pen.EndCap = LineCap.Round;
                int cx = Width / 2, cy = Height / 2;
                switch (Kind)
                {
                    case Glyph.Minimize:
                        g.DrawLine(pen, cx - 5, cy, cx + 5, cy);
                        break;
                    case Glyph.Maximize:
                        g.DrawRectangle(pen, cx - 4, cy - 4, 8, 8);
                        break;
                    case Glyph.Restore:
                        g.DrawRectangle(pen, cx - 4, cy - 2, 6, 6);
                        g.DrawLine(pen, cx - 2, cy - 5, cx + 4, cy - 5);
                        g.DrawLine(pen, cx + 4, cy - 5, cx + 4, cy + 1);
                        break;
                    case Glyph.Close:
                        g.DrawLine(pen, cx - 4, cy - 4, cx + 4, cy + 4);
                        g.DrawLine(pen, cx - 4, cy + 4, cx + 4, cy - 4);
                        break;
                }
            }
        }
    }

    internal sealed class MainForm : Form
    {
        private const string PanelUrl = "http://127.0.0.1:8123/panel";
        private static readonly string InstallRoot = FindInstallRoot();
        private static readonly string AgentExe = FindAgentExe();
        private const int WM_HOTKEY = 0x0312;
        private const int WM_NCLBUTTONDOWN = 0xA1;
        private const int WM_NCHITTEST = 0x0084;
        private const int HTCLIENT = 1;
        private const int HTCAPTION = 2;
        private const int HTLEFT = 10, HTRIGHT = 11, HTTOP = 12, HTTOPLEFT = 13;
        private const int HTTOPRIGHT = 14, HTBOTTOM = 15, HTBOTTOMLEFT = 16, HTBOTTOMRIGHT = 17;
        private const int RESIZE_BORDER = 6;

        private readonly string _dataDir;
        private readonly string _boundsFile;
        private readonly string _settingsFile;
        private readonly WebView2 _web;
        private readonly NotifyIcon _tray;
        private readonly Timer _timer;
        private CaptionButton _maxButton;
        private bool _ready;
        private bool _offline;
        private bool _reallyExit;
        private int _lastDeleted = -1;
        private int _lastEdited = -1;
        private bool _warnedOffline;
        private bool _startMinimized;
        private DateTime _nextUpdateCheck = DateTime.MinValue;
        private DateTime _backendStartedAt = DateTime.MinValue;
        private bool _phoenixRequested;

        public MainForm(bool forceMinimized)
        {
            _dataDir = Path.Combine(
                Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                "Aviary");
            Directory.CreateDirectory(_dataDir);
            _boundsFile = Path.Combine(_dataDir, "window.txt");
            var settingsDir = Path.Combine(InstallRoot, "data");
            Directory.CreateDirectory(settingsDir);
            _settingsFile = Path.Combine(settingsDir, "settings.json");
            _startMinimized = forceMinimized || ReadFlag("startMinimized", false);

            Text = "Aviary";
            FormBorderStyle = FormBorderStyle.None;
            AutoScaleMode = AutoScaleMode.None;
            StartPosition = FormStartPosition.Manual;
            MinimumSize = new Size(420, 560);
            Size = new Size(480, 840);
            BackColor = Color.FromArgb(12, 14, 18);
            DoubleBuffered = true;
            try { Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath); } catch { }

            RestoreWindowBounds();

            _web = new WebView2
            {
                Dock = DockStyle.Fill,
                DefaultBackgroundColor = Color.FromArgb(12, 14, 18),
                Visible = false
            };
            Controls.Add(_web);
            Controls.Add(CreateTitleBar());

            _tray = new NotifyIcon { Visible = true, Text = "Aviary" };
            try { _tray.Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath); }
            catch { _tray.Icon = SystemIcons.Application; }
            if (_tray.Icon == null) _tray.Icon = SystemIcons.Application;

            var menu = new ContextMenuStrip();
            menu.Items.Add("Open manager   (Ctrl+Alt+A)", null, delegate { ShowPanel(); });
            menu.Items.Add("Open log in browser", null, delegate { OpenExternal(Api.Base + "/panel#plugins/messageLogger"); });
            menu.Items.Add(new ToolStripSeparator());
            menu.Items.Add("Restart Phoenix through the proxy", null, delegate { RestartPhoenix(); });
            menu.Items.Add(new ToolStripSeparator());
            menu.Items.Add("Exit", null, delegate { _reallyExit = true; Close(); });
            _tray.ContextMenuStrip = menu;
            _tray.DoubleClick += delegate { ShowPanel(); };

            Load += async delegate { EnsureBackend(); await InitWebViewAsync(); };
            FormClosing += OnFormClosingHandler;

            _timer = new Timer { Interval = 4000 };
            _timer.Tick += delegate { Tick(); };
            _timer.Start();
        }

        // ---------- chrome ----------

        private Panel CreateTitleBar()
        {
            var bar = new Panel
            {
                Dock = DockStyle.Top,
                Height = 38,
                BackColor = Color.FromArgb(16, 19, 25)
            };
            bar.Paint += delegate (object s, PaintEventArgs e)
            {
                var g = e.Graphics;
                g.SmoothingMode = SmoothingMode.AntiAlias;

                var logoRect = new Rectangle(12, 11, 16, 16);
                bool logoDrawn = false;
                try
                {
                    using (var source = Icon.ExtractAssociatedIcon(Application.ExecutablePath))
                    using (var small = source == null ? null : new Icon(source, new Size(16, 16)))
                    {
                        if (small != null) { g.DrawIcon(small, logoRect); logoDrawn = true; }
                    }
                }
                catch { }
                if (!logoDrawn)
                {
                    using (var path = Rounded(logoRect, 5))
                    using (var brush = new LinearGradientBrush(
                        logoRect, Color.FromArgb(110, 140, 255), Color.FromArgb(160, 125, 255), 45f))
                    {
                        g.FillPath(brush, path);
                    }
                }
                using (var font = new Font("Segoe UI", 9.5f, FontStyle.Regular))
                {
                    TextRenderer.DrawText(g, "Aviary", font, new Point(36, 10),
                        Color.FromArgb(207, 213, 226));
                }
                using (var pen = new Pen(Color.FromArgb(27, 32, 43)))
                {
                    g.DrawLine(pen, 0, bar.Height - 1, bar.Width, bar.Height - 1);
                }
            };
            bar.MouseDown += delegate (object s, MouseEventArgs e)
            {
                if (e.Button != MouseButtons.Left) return;
                if (e.Clicks == 2) { ToggleMaximize(); return; }
                Native.ReleaseCapture();
                Native.SendMessage(Handle, WM_NCLBUTTONDOWN, HTCAPTION, 0);
            };

            var close = new CaptionButton { Kind = CaptionButton.Glyph.Close, Width = 46 };
            close.Click += delegate { _reallyExit = true; Close(); };
            var max = new CaptionButton { Kind = CaptionButton.Glyph.Maximize, Width = 46 };
            max.Click += delegate { ToggleMaximize(); };
            var min = new CaptionButton { Kind = CaptionButton.Glyph.Minimize, Width = 46 };
            min.Click += delegate { WindowState = FormWindowState.Minimized; };

            close.Dock = DockStyle.Right;
            max.Dock = DockStyle.Right;
            min.Dock = DockStyle.Right;
            bar.Controls.Add(min);
            bar.Controls.Add(max);
            bar.Controls.Add(close);
            _maxButton = max;
            return bar;
        }

        private static GraphicsPath Rounded(Rectangle r, int radius)
        {
            int d = radius * 2;
            var path = new GraphicsPath();
            path.AddArc(r.X, r.Y, d, d, 180, 90);
            path.AddArc(r.Right - d, r.Y, d, d, 270, 90);
            path.AddArc(r.Right - d, r.Bottom - d, d, d, 0, 90);
            path.AddArc(r.X, r.Bottom - d, d, d, 90, 90);
            path.CloseFigure();
            return path;
        }

        private void ToggleMaximize()
        {
            if (WindowState == FormWindowState.Maximized)
            {
                WindowState = FormWindowState.Normal;
            }
            else
            {
                MaximizedBounds = Screen.FromHandle(Handle).WorkingArea;
                WindowState = FormWindowState.Maximized;
            }
            if (_maxButton != null)
            {
                _maxButton.Kind = WindowState == FormWindowState.Maximized
                    ? CaptionButton.Glyph.Restore
                    : CaptionButton.Glyph.Maximize;
                _maxButton.Invalidate();
            }
        }

        protected override CreateParams CreateParams
        {
            get
            {
                var cp = base.CreateParams;
                cp.ClassStyle |= 0x20000; // CS_DROPSHADOW
                return cp;
            }
        }

        protected override void WndProc(ref Message m)
        {
            if (m.Msg == WM_NCHITTEST && WindowState == FormWindowState.Normal)
            {
                base.WndProc(ref m);
                if (m.Result.ToInt32() == HTCLIENT)
                {
                    int screenX = (short)(m.LParam.ToInt32() & 0xFFFF);
                    int screenY = (short)((m.LParam.ToInt32() >> 16) & 0xFFFF);
                    var p = PointToClient(new Point(screenX, screenY));
                    bool left = p.X <= RESIZE_BORDER;
                    bool right = p.X >= ClientSize.Width - RESIZE_BORDER;
                    bool top = p.Y <= RESIZE_BORDER;
                    bool bottom = p.Y >= ClientSize.Height - RESIZE_BORDER;
                    int hit = HTCLIENT;
                    if (top && left) hit = HTTOPLEFT;
                    else if (top && right) hit = HTTOPRIGHT;
                    else if (bottom && left) hit = HTBOTTOMLEFT;
                    else if (bottom && right) hit = HTBOTTOMRIGHT;
                    else if (left) hit = HTLEFT;
                    else if (right) hit = HTRIGHT;
                    else if (top) hit = HTTOP;
                    else if (bottom) hit = HTBOTTOM;
                    if (hit != HTCLIENT) m.Result = (IntPtr)hit;
                }
                return;
            }
            if (m.Msg == WM_HOTKEY && m.WParam.ToInt32() == 1)
            {
                if (Visible && WindowState != FormWindowState.Minimized) HidePanel();
                else ShowPanel();
            }
            base.WndProc(ref m);
        }

        protected override void OnShown(EventArgs e)
        {
            base.OnShown(e);
            MaximizedBounds = Screen.FromControl(this).WorkingArea;
            BringToFront();
            Native.SetWindowPos(Handle, Native.HWND_TOPMOST, 0, 0, 0, 0,
                Native.SWP_NOMOVE | Native.SWP_NOSIZE | Native.SWP_NOACTIVATE);
            Native.SetWindowPos(Handle, Native.HWND_NOTOPMOST, 0, 0, 0, 0,
                Native.SWP_NOMOVE | Native.SWP_NOSIZE | Native.SWP_NOACTIVATE);
            Activate();
            if (_startMinimized) Hide();
        }

        // ---------- web view ----------

        private async Task InitWebViewAsync()
        {
            try
            {
                var env = await CoreWebView2Environment.CreateAsync(
                    null, Path.Combine(_dataDir, "webview"), null);
                await _web.EnsureCoreWebView2Async(env);

                var core = _web.CoreWebView2;
                core.Settings.AreDevToolsEnabled = false;
                core.Settings.IsStatusBarEnabled = false;
                core.Settings.IsZoomControlEnabled = false;
                core.Settings.AreDefaultContextMenusEnabled = true;
                core.Settings.AreBrowserAcceleratorKeysEnabled = true;
                core.Settings.IsSwipeNavigationEnabled = false;
                core.NewWindowRequested += delegate (object s, CoreWebView2NewWindowRequestedEventArgs e)
                {
                    e.Handled = true;
                    OpenExternal(e.Uri);
                };
                _web.NavigationCompleted += delegate (object s, CoreWebView2NavigationCompletedEventArgs e)
                {
                    if (!e.IsSuccess)
                    {
                        _offline = true;
                        ShowOfflinePage();
                    }
                };

                _web.Visible = true;
                _ready = true;
                NavigatePanel();
            }
            catch (Exception ex)
            {
                MessageBox.Show(
                    "WebView2 could not start. Opening the manager in Edge.\r\n\r\n" + ex.Message,
                    "Aviary", MessageBoxButtons.OK, MessageBoxIcon.Warning);
                OpenExternal(PanelUrl);
                _reallyExit = true;
                Close();
            }
        }

        private void NavigatePanel()
        {
            if (!_ready) return;
            if (Api.Online())
            {
                _offline = false;
                _web.CoreWebView2.Navigate(PanelUrl);
            }
            else
            {
                _offline = true;
                ShowOfflinePage();
            }
        }

        private void ShowOfflinePage()
        {
            if (!_ready) return;
            const string html = @"<!doctype html><html lang='en'><head><meta charset='utf-8'>
<style>
body{margin:0;height:100vh;display:grid;place-items:center;background:#0c0e12;color:#8d95a6;
font:13.5px 'Segoe UI',system-ui,sans-serif}
.box{text-align:center;max-width:320px;padding:24px}
.spin{width:26px;height:26px;border-radius:50%;border:2px solid #2b3240;border-top-color:#7c9cff;
margin:0 auto 16px;animation:r 1s linear infinite}
@keyframes r{to{transform:rotate(360deg)}}
b{color:#e9ebf1;display:block;margin-bottom:6px;font-size:14px}
</style></head><body><div class='box'><div class='spin'></div>
<b>The proxy is not running</b>Starting it now — this window will connect automatically.
</div></body></html>";
            _web.CoreWebView2.NavigateToString(html);
        }

        // ---------- polling ----------

        private static string FindInstallRoot()
        {
            var baseDir = AppDomain.CurrentDomain.BaseDirectory;
            if (Directory.Exists(Path.Combine(baseDir, "core"))) return baseDir;
            var dir = new DirectoryInfo(baseDir);
            for (int i = 0; i < 3 && dir != null; i++)
            {
                if (Directory.Exists(Path.Combine(dir.FullName, "plugins"))) return dir.FullName;
                dir = dir.Parent;
            }
            return baseDir;
        }

        private static string FindAgentExe()
        {
            var candidates = new[]
            {
                Path.Combine(InstallRoot, "core", "aviary-agent.exe"),
                Path.Combine(InstallRoot, "aviary-agent.exe"),
            };
            foreach (var path in candidates)
            {
                if (File.Exists(path)) return path;
            }
            return candidates[0];
        }

        private void EnsureBackend(bool force = false)
        {
            if (!force && PortOpen(8123)) return;
            if (!File.Exists(AgentExe)) return;
            if (!force && DateTime.UtcNow - _backendStartedAt < TimeSpan.FromSeconds(20)) return;
            _backendStartedAt = DateTime.UtcNow;
            try
            {
                var psi = new ProcessStartInfo(AgentExe)
                {
                    UseShellExecute = false,
                    CreateNoWindow = true,
                    WindowStyle = ProcessWindowStyle.Hidden,
                    WorkingDirectory = InstallRoot
                };
                Process.Start(psi);
            }
            catch { }
        }

        private static bool PortOpen(int port)
        {
            try
            {
                using (var client = new System.Net.Sockets.TcpClient())
                {
                    return client.ConnectAsync("127.0.0.1", port).Wait(300) && client.Connected;
                }
            }
            catch { return false; }
        }

        private static Dictionary<string, object> ReadSettingsFile(string path)
        {
            try
            {
                if (!File.Exists(path)) return new Dictionary<string, object>();
                return new JavaScriptSerializer()
                    .Deserialize<Dictionary<string, object>>(File.ReadAllText(path, Encoding.UTF8))
                    ?? new Dictionary<string, object>();
            }
            catch
            {
                return new Dictionary<string, object>();
            }
        }

        private static bool ReadFlag(Dictionary<string, object> values, string key, bool fallback)
        {
            object raw;
            if (values != null && values.TryGetValue(key, out raw) && raw is bool) return (bool)raw;
            return fallback;
        }

        private bool ReadFlag(string key, bool fallback)
        {
            return ReadFlag(ReadSettingsFile(_settingsFile), key, fallback);
        }

        private static string Cut(string text, int max)
        {
            if (string.IsNullOrEmpty(text)) return "(no text)";
            text = text.Replace("\r", " ").Replace("\n", " ").Trim();
            return text.Length > max ? text.Substring(0, max) + "…" : text;
        }

        private void Tick()
        {
            EnsureBackend();
            if (_offline && Api.Online())
            {
                NavigatePanel();
                return;
            }
            if (!_phoenixRequested && Api.Online())
            {
                _phoenixRequested = true;
                Task.Run(delegate
                {
                    try
                    {
                        var result = Api.Post("/api/phoenix/start", "{}");
                        object ok;
                        if (result.TryGetValue("ok", out ok) && !Convert.ToBoolean(ok))
                        {
                            object error;
                            string text = result.TryGetValue("error", out error)
                                ? Convert.ToString(error) : "Phoenix could not be started.";
                            Balloon("Aviary", text, ToolTipIcon.Warning);
                        }
                    }
                    catch { }
                });
            }
            PollActivity();
        }

        private void PollActivity()
        {
            if (!Api.Online())
            {
                if (!_warnedOffline)
                {
                    _warnedOffline = true;
                    Balloon("Aviary", "The proxy is not running. Reopen Aviary to restart it.", ToolTipIcon.Warning);
                }
                return;
            }
            _warnedOffline = false;

            if (DateTime.UtcNow >= _nextUpdateCheck)
            {
                _nextUpdateCheck = DateTime.UtcNow.AddHours(6);
                Task.Run(delegate
                {
                    try
                    {
                        var info = Api.GetDict("/api/update");
                        object raw, latest;
                        if (!info.TryGetValue("available", out raw) || !Convert.ToBoolean(raw)
                            || !info.TryGetValue("latest", out latest))
                            return;
                        string version = Convert.ToString(latest);
                        var updatePrefs = ReadSettingsFile(_settingsFile);
                        if (ReadFlag(updatePrefs, "autoUpdate", false))
                        {
                            Api.Post("/api/update/install", "{}");
                            Balloon("Installing update",
                                "Version " + version + " is downloading. The app will restart.",
                                ToolTipIcon.Info);
                        }
                        else
                        {
                            Balloon("Update available",
                                "Version " + version + " is available in Settings.", ToolTipIcon.Info);
                        }
                    }
                    catch { }
                });
            }

            var prefs = ReadSettingsFile(_settingsFile);
            bool notes = ReadFlag(prefs, "notifications", true);
            bool delNotes = notes && ReadFlag(prefs, "notifyDeletes", true);
            bool editNotes = notes && ReadFlag(prefs, "notifyEdits", true);

            Task.Run(delegate
            {
                try
                {
                    var stats = Api.GetDict("/api/stats");
                    object raw;
                    int deleted = stats.TryGetValue("deleted", out raw)
                        ? Convert.ToInt32(raw, CultureInfo.InvariantCulture) : 0;
                    int edited = stats.TryGetValue("edited", out raw)
                        ? Convert.ToInt32(raw, CultureInfo.InvariantCulture) : 0;

                    if (delNotes && _lastDeleted >= 0 && deleted > _lastDeleted)
                    {
                        var rows = Api.GetList("/api/messages?kind=deleted&limit=1");
                        if (rows.Count > 0)
                        {
                            object a, c;
                            string author = rows[0].TryGetValue("author_name", out a) ? Convert.ToString(a) : "someone";
                            string text = rows[0].TryGetValue("content", out c) ? Convert.ToString(c) : "";
                            Balloon("Message deleted", author + ": " + Cut(text, 90), ToolTipIcon.Info);
                        }
                    }
                    _lastDeleted = deleted;

                    if (editNotes && _lastEdited >= 0 && edited > _lastEdited)
                    {
                        var rows = Api.GetList("/api/edits?limit=1");
                        if (rows.Count > 0)
                        {
                            object a, o, n;
                            string author = rows[0].TryGetValue("author_name", out a) ? Convert.ToString(a) : "someone";
                            string before = rows[0].TryGetValue("old_content", out o) ? Convert.ToString(o) : "";
                            string after = rows[0].TryGetValue("new_content", out n) ? Convert.ToString(n) : "";
                            Balloon("Message edited",
                                author + ": " + Cut(before, 60) + " → " + Cut(after, 60), ToolTipIcon.Info);
                        }
                    }
                    _lastEdited = edited;

                    try
                    {
                        var notices = Api.GetList("/api/notices");
                        if (notes)
                        {
                            foreach (var notice in notices)
                            {
                                object text;
                                string msg = notice.TryGetValue("text", out text) ? Convert.ToString(text) : "";
                                if (!string.IsNullOrEmpty(msg)) Balloon("Aviary", msg, ToolTipIcon.Info);
                            }
                        }
                    }
                    catch { }
                }
                catch { }
            });
        }

        private void Balloon(string title, string text, ToolTipIcon icon)
        {
            try
            {
                BeginInvoke((MethodInvoker)delegate
                {
                    _tray.ShowBalloonTip(4000, title, text, icon);
                });
            }
            catch { }
        }

        // ---------- actions ----------

        private void OpenExternal(string url)
        {
            try
            {
                Uri uri;
                if (!Uri.TryCreate(url, UriKind.Absolute, out uri)) return;
                if (uri.Scheme != Uri.UriSchemeHttp && uri.Scheme != Uri.UriSchemeHttps) return;
                Process.Start(new ProcessStartInfo(uri.AbsoluteUri) { UseShellExecute = true });
            }
            catch { }
        }

        private void RestartPhoenix()
        {
            try
            {
                var result = Api.Post("/api/phoenix/restart", "{}");
                object ok, error;
                if (result.TryGetValue("ok", out ok) && !Convert.ToBoolean(ok))
                {
                    string text = result.TryGetValue("error", out error)
                        ? Convert.ToString(error) : "Phoenix could not be restarted.";
                    MessageBox.Show(text, "Aviary", MessageBoxButtons.OK, MessageBoxIcon.Warning);
                }
            }
            catch (Exception ex)
            {
                MessageBox.Show(ex.Message, "Aviary");
            }
        }

        private void ShowPanel()
        {
            if (WindowState == FormWindowState.Minimized) WindowState = FormWindowState.Normal;
            Show();
            Native.SetWindowPos(Handle, Native.HWND_TOPMOST, 0, 0, 0, 0,
                Native.SWP_NOMOVE | Native.SWP_NOSIZE | Native.SWP_NOACTIVATE);
            Native.SetWindowPos(Handle, Native.HWND_NOTOPMOST, 0, 0, 0, 0,
                Native.SWP_NOMOVE | Native.SWP_NOSIZE | Native.SWP_NOACTIVATE);
            Activate();
            Native.SetForegroundWindow(Handle);
        }

        protected override void OnHandleCreated(EventArgs e)
        {
            base.OnHandleCreated(e);
            int round = 2; // DWMWCP_ROUND
            try { Native.DwmSetWindowAttribute(Handle, 33, ref round, 4); } catch { }
            Native.RegisterHotKey(Handle, 1, Native.MOD_CONTROL | Native.MOD_ALT | Native.MOD_NOREPEAT, 0x41);
        }

        protected override void OnHandleDestroyed(EventArgs e)
        {
            try { Native.UnregisterHotKey(Handle, 1); } catch { }
            base.OnHandleDestroyed(e);
        }

        private void HidePanel()
        {
            SaveBounds();
            Hide();
        }

        private void OnFormClosingHandler(object sender, FormClosingEventArgs e)
        {
            SaveBounds();
            if (!_reallyExit && e.CloseReason == CloseReason.UserClosing)
            {
                e.Cancel = true;
                Hide();
                Balloon("Aviary", "Minimized to tray. Ctrl+Alt+A to open.", ToolTipIcon.None);
            }
            else
            {
                _timer.Stop();
                _tray.Visible = false;
                _tray.Dispose();
            }
        }

        // ---------- geometry ----------

        private void RestoreWindowBounds()
        {
            try
            {
                if (!File.Exists(_boundsFile)) { PlaceDefault(); return; }
                var parts = File.ReadAllText(_boundsFile).Split(',');
                if (parts.Length != 4) { PlaceDefault(); return; }
                int x = int.Parse(parts[0], CultureInfo.InvariantCulture);
                int y = int.Parse(parts[1], CultureInfo.InvariantCulture);
                int w = int.Parse(parts[2], CultureInfo.InvariantCulture);
                int h = int.Parse(parts[3], CultureInfo.InvariantCulture);
                var rect = new Rectangle(x, y, w, h);
                if (w < 420 || h < 560 || !OnAnyScreen(rect)) { PlaceDefault(); return; }
                Bounds = rect;
            }
            catch { PlaceDefault(); }
        }

        private void PlaceDefault()
        {
            var wa = Screen.PrimaryScreen.WorkingArea;
            int h = Math.Min(840, wa.Height - 80);
            int w = 480;
            Bounds = new Rectangle(wa.Right - w - 28, wa.Top + 40, w, h);
        }

        private static bool OnAnyScreen(Rectangle rect)
        {
            foreach (var s in Screen.AllScreens)
            {
                if (s.WorkingArea.IntersectsWith(rect)) return true;
            }
            return false;
        }

        private void SaveBounds()
        {
            try
            {
                var b = WindowState == FormWindowState.Normal ? Bounds : RestoreBounds;
                File.WriteAllText(_boundsFile, b.X + "," + b.Y + "," + b.Width + "," + b.Height);
            }
            catch { }
        }
    }

    internal static class Program
    {
        [STAThread]
        private static void Main(string[] args)
        {
            LoadCoreAssemblies();
            try { Native.SetProcessDpiAwarenessContext(new IntPtr(-4)); } catch { }

            bool created;
            using (var mutex = new System.Threading.Mutex(true, "Aviary.Manager.1", out created))
            {
                if (!created) return;
                Application.EnableVisualStyles();
                Application.SetCompatibleTextRenderingDefault(false);
                using (var form = new MainForm(HasArg(args, "--minimized")))
                {
                    Application.Run(form);
                }
            }
        }

        private static bool HasArg(string[] args, string name)
        {
            foreach (var arg in args)
            {
                if (string.Equals(arg, name, StringComparison.OrdinalIgnoreCase)) return true;
            }
            return false;
        }

        private static void LoadCoreAssemblies()
        {
            var core = Path.Combine(AppDomain.CurrentDomain.BaseDirectory, "core");
            if (!Directory.Exists(core)) return;
            Native.SetDllDirectory(core);
            AppDomain.CurrentDomain.AssemblyResolve += delegate(object sender, ResolveEventArgs args)
            {
                string name = new AssemblyName(args.Name).Name + ".dll";
                string path = Path.Combine(core, name);
                return File.Exists(path) ? Assembly.LoadFrom(path) : null;
            };
        }
    }
}
