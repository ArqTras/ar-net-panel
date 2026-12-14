using System.Drawing;
using System.Globalization;
using System.IO.Pipes;
using System.Text;
using System.Text.Json;
using System.Windows.Forms;
using ArNet.Agent;

namespace ArNet.AgentTray;

internal static class Program
{
    private const string PipeName = "ArNetAgentTray";
    /// <summary>Per-user mutex so schtasks /Run + service restart cannot stack duplicate NotifyIcons.</summary>
    private const string InstanceMutexName = @"Local\ArNetAgentTray-single";
    private static readonly string MutePath = Path.Combine(
        Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
        "ArNet", "AgentTray", "mute-until.txt");

    [STAThread]
    private static void Main()
    {
        // Initialize culture from system UI language
        var culture = CultureInfo.CurrentUICulture;
        if (culture.TwoLetterISOLanguageName.Equals("pl", StringComparison.OrdinalIgnoreCase))
        {
            Thread.CurrentThread.CurrentUICulture = new CultureInfo("pl-PL");
            Thread.CurrentThread.CurrentCulture = new CultureInfo("pl-PL");
        }
        else
        {
            Thread.CurrentThread.CurrentUICulture = new CultureInfo("en-US");
            Thread.CurrentThread.CurrentCulture = new CultureInfo("en-US");
        }
        
        using var mutex = new Mutex(initiallyOwned: true, InstanceMutexName, out var createdNew);
        if (!createdNew)
            return; // already running in this user session — exit quietly
        try
        {
            ApplicationConfiguration.Initialize();
            Application.Run(new TrayApp());
        }
        finally
        {
            try { mutex.ReleaseMutex(); } catch { /* ignore */ }
        }
    }

    private sealed class TrayApp : ApplicationContext
    {
        private readonly NotifyIcon _icon;
        private readonly System.Windows.Forms.Timer _poll;
        private string _status = "";
        private string _version = "";
        private string _notice = "";
        private bool _showNotice = true;
        private bool _allowMute;
        private bool _showBlockToasts = true;
        private bool _showRemoteBalloon = true;
        private string _lastMessage = "";
        private bool _noticeShown;

        public TrayApp()
        {
            _status = Resources.Tray_Connecting_Status;
            _notice = Resources.Tray_Notice_Default;
            
            _icon = new NotifyIcon
            {
                Text = Resources.Tray_Tooltip,
                Visible = true,
                Icon = LoadIcon(),
                ContextMenuStrip = BuildMenu(),
            };
            _icon.DoubleClick += (_, _) => ShowStatus();

            _poll = new System.Windows.Forms.Timer { Interval = 2000 };
            _poll.Tick += async (_, _) => await PollAsync();
            _poll.Start();

            _ = PollAsync();
            MaybeShowMonitoringNotice();
        }

        private ContextMenuStrip BuildMenu()
        {
            var menu = new ContextMenuStrip();
            menu.Items.Add(Resources.Tray_Menu_Status, null, (_, _) => ShowStatus());
            menu.Items.Add(Resources.Tray_Menu_LastMessage, null, (_, _) =>
            {
                var t = string.IsNullOrWhiteSpace(_lastMessage) ? Resources.Tray_LastMessage_None : _lastMessage;
                MessageBox.Show(t, Resources.Tray_HelpDesk_Balloon_Title, MessageBoxButtons.OK, MessageBoxIcon.Information);
            });
            menu.Items.Add(Resources.Tray_Menu_About, null, (_, _) =>
            {
                MessageBox.Show(
                    string.Format(Resources.Tray_About_Message, _version.Length > 0 ? _version : "?"),
                    Resources.Tray_About_Title, MessageBoxButtons.OK, MessageBoxIcon.Information);
            });
            menu.Items.Add(new ToolStripSeparator());
            menu.Items.Add(Resources.Tray_Menu_MuteUntilTomorrow, null, (_, _) =>
            {
                if (!_allowMute)
                {
                    MessageBox.Show(Resources.Toast_MuteDisabledByPolicy, Resources.Tray_Tooltip,
                        MessageBoxButtons.OK, MessageBoxIcon.Warning);
                    return;
                }
                try
                {
                    Directory.CreateDirectory(Path.GetDirectoryName(MutePath)!);
                    File.WriteAllText(MutePath, DateTime.UtcNow.Date.AddDays(1).ToString("o"));
                    Balloon(Resources.Toast_MutedUntilTomorrow);
                }
                catch { /* ignore */ }
            });
            return menu;
        }

        private void MaybeShowMonitoringNotice()
        {
            if (_noticeShown || !_showNotice) return;
            if (IsMuted()) return;
            _noticeShown = true;
            Balloon(_notice, Resources.Tray_Notice_Balloon_Title);
        }

        private static bool IsMuted()
        {
            try
            {
                if (!File.Exists(MutePath)) return false;
                var until = DateTime.Parse(File.ReadAllText(MutePath).Trim(), null,
                    System.Globalization.DateTimeStyles.RoundtripKind);
                return DateTime.UtcNow < until;
            }
            catch { return false; }
        }

        private void Balloon(string text, string title = "")
        {
            try
            {
                _icon.BalloonTipTitle = string.IsNullOrWhiteSpace(title) ? Resources.Toast_Agent : title;
                _icon.BalloonTipText = text.Length > 250 ? text[..250] + "…" : text;
                _icon.BalloonTipIcon = ToolTipIcon.Info;
                _icon.ShowBalloonTip(8000);
            }
            catch { /* ignore */ }
        }

        private void ShowStatus()
        {
            MessageBox.Show(_status + (_version.Length > 0 ? "\n" + string.Format(Resources.Tray_About_Message, _version) : ""),
                Resources.Tray_Status_Title, MessageBoxButtons.OK, MessageBoxIcon.Information);
        }

        private async Task PollAsync()
        {
            try
            {
                using var client = new NamedPipeClientStream(".", PipeName, PipeDirection.InOut,
                    PipeOptions.Asynchronous);
                using var cts = new CancellationTokenSource(TimeSpan.FromSeconds(1.5));
                await client.ConnectAsync(cts.Token).ConfigureAwait(true);
                var req = Encoding.UTF8.GetBytes("{\"op\":\"poll\"}\n");
                await client.WriteAsync(req).ConfigureAwait(true);
                using var reader = new StreamReader(client, Encoding.UTF8, leaveOpen: true);
                var line = await reader.ReadLineAsync().ConfigureAwait(true);
                if (string.IsNullOrWhiteSpace(line)) return;
                using var doc = JsonDocument.Parse(line);
                var root = doc.RootElement;
                if (root.TryGetProperty("version", out var v)) _version = v.GetString() ?? "";
                if (root.TryGetProperty("status", out var st)) _status = st.GetString() ?? _status;
                if (root.TryGetProperty("notice", out var n) && n.ValueKind == JsonValueKind.String)
                {
                    var t = n.GetString() ?? "";
                    if (t.Length > 0) _notice = t;
                }
                var showTray = true;
                if (root.TryGetProperty("show_tray", out var showTrayEl))
                    showTray = showTrayEl.ValueKind != JsonValueKind.False;
                if (root.TryGetProperty("show_notice", out var sn)) _showNotice = sn.ValueKind != JsonValueKind.False;
                if (root.TryGetProperty("allow_mute", out var am)) _allowMute = am.ValueKind == JsonValueKind.True;
                if (root.TryGetProperty("show_block_toasts", out var sb)) _showBlockToasts = sb.ValueKind != JsonValueKind.False;
                if (root.TryGetProperty("show_remote_balloon", out var rb)) _showRemoteBalloon = rb.ValueKind != JsonValueKind.False;
                _icon.Visible = showTray;
                _icon.Text = Resources.Tray_Tooltip + (_version.Length > 0 ? " " + _version : "");
                MaybeShowMonitoringNotice();

                if (root.TryGetProperty("events", out var ev) && ev.ValueKind == JsonValueKind.Array)
                {
                    foreach (var e in ev.EnumerateArray())
                    {
                        var kind = e.TryGetProperty("kind", out var k) ? k.GetString() ?? "" : "";
                        var text = e.TryGetProperty("text", out var tx) ? tx.GetString() ?? "" : "";
                        if (text.Length == 0) continue;
                        _lastMessage = text;
                        if (kind is "block_app" or "dataguard" or "file_ext")
                        {
                            if (_showBlockToasts && !IsMuted()) Balloon(text, Resources.Tray_Block_Balloon_Title);
                        }
                        else if (kind is "remote_start" or "remote_end")
                        {
                            if (_showRemoteBalloon && !IsMuted()) Balloon(text, Resources.Tray_Remote_Balloon_Title);
                        }
                        else if (kind is "hd_message")
                        {
                            var requireAck = e.TryGetProperty("require_ack", out var ra) && ra.ValueKind == JsonValueKind.True;
                            var id = e.TryGetProperty("id", out var idEl) ? idEl.GetString() ?? "" : "";
                            if (requireAck)
                            {
                                var r = MessageBox.Show(text + "\n\n" + Resources.Tray_HelpDesk_Ack_Message,
                                    Resources.Tray_HelpDesk_Balloon_Title, MessageBoxButtons.OK, MessageBoxIcon.Information);
                                if (r == DialogResult.OK && id.Length > 0)
                                    await SendAckAsync(id).ConfigureAwait(true);
                            }
                            else if (!IsMuted()) Balloon(text, Resources.Tray_HelpDesk_Balloon_Title);
                        }
                        else if (kind is "balloon")
                        {
                            var balloonTitle = e.TryGetProperty("title", out var bt)
                                ? bt.GetString() ?? Resources.Toast_Agent
                                : Resources.Toast_Agent;
                            if (!IsMuted()) Balloon(text, balloonTitle);
                        }
                        else if (!IsMuted()) Balloon(text);
                    }
                }
            }
            catch
            {
                _status = Resources.Tray_AgentUnavailable_Status;
            }
        }

        /// <summary>HelpDesk broadcast ack — windows_account is the interactive session user (not Session 0 service).</summary>
        private static async Task SendAckAsync(string id)
        {
            try
            {
                using var client = new NamedPipeClientStream(".", PipeName, PipeDirection.InOut,
                    PipeOptions.Asynchronous);
                await client.ConnectAsync(1500).ConfigureAwait(true);
                var payload = Encoding.UTF8.GetBytes(
                    JsonSerializer.Serialize(new { op = "ack", id, windows_account = Environment.UserName }) + "\n");
                await client.WriteAsync(payload).ConfigureAwait(true);
            }
            catch { /* ignore */ }
        }

        private static Icon LoadIcon()
        {
            try
            {
                var dir = AppContext.BaseDirectory;
                foreach (var name in new[] { "arnet-agent.ico", Path.Combine("assets", "arnet-agent.ico") })
                {
                    var p = Path.Combine(dir, name);
                    if (File.Exists(p)) return new Icon(p);
                }
            }
            catch { /* ignore */ }
            return SystemIcons.Shield;
        }

        protected override void Dispose(bool disposing)
        {
            if (disposing)
            {
                _poll.Stop();
                _poll.Dispose();
                _icon.Visible = false;
                _icon.Dispose();
            }
            base.Dispose(disposing);
        }
    }
}
