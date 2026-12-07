using System.Drawing;
using System.Net.WebSockets;

namespace Catdog.TrackerSimulator;

internal sealed class SimulatorForm : Form
{
    private static readonly Color Canvas = Color.FromArgb(245, 239, 233);
    private static readonly Color Surface = Color.FromArgb(255, 252, 249);
    private static readonly Color Field = Color.FromArgb(250, 245, 240);
    private static readonly Color Border = Color.FromArgb(230, 214, 202);
    private static readonly Color Ink = Color.FromArgb(49, 35, 29);
    private static readonly Color Muted = Color.FromArgb(116, 89, 75);
    private static readonly Color Accent = Color.FromArgb(164, 64, 36);
    private static readonly Color AccentSoft = Color.FromArgb(246, 229, 218);
    private static readonly Color Online = Color.FromArgb(41, 99, 69);
    private static readonly Color OnlineSoft = Color.FromArgb(226, 240, 230);

    private readonly TextBox _serverUrl = Input(TrackerConnection.DefaultServerUrl);
    private readonly TextBox _deviceId = Input();
    private readonly TextBox _token = Input(Environment.GetEnvironmentVariable(Program.TokenEnvironmentVariable) ?? "", secret: true);
    private readonly Button _powerOn = ActionButton("开机");
    private readonly Button _powerOff = ActionButton("关机");
    private readonly Label _status = new()
    {
        AutoSize = true,
        Anchor = AnchorStyles.Right,
        Margin = new Padding(8, 0, 8, 0),
        Padding = new Padding(12, 7, 12, 7),
        UseMnemonic = false,
        AccessibleName = "连接状态",
    };
    private readonly Label _mode = Value("—");
    private readonly Label _position = Value("—");
    private readonly Label _reportedAt = Value("—");
    private readonly Label _battery = Value("—");
    private readonly Label _signal = Value("—");
    private readonly TrackerBuzzer _buzzer = new();
    private readonly TextBox _history = new()
    {
        Dock = DockStyle.Fill,
        BackColor = Field,
        BorderStyle = BorderStyle.None,
        ForeColor = Ink,
        Margin = Padding.Empty,
        Multiline = true,
        ReadOnly = true,
        ScrollBars = ScrollBars.Vertical,
        WordWrap = true,
    };
    private CancellationTokenSource? _running;
    private bool _closing;

    public SimulatorForm()
    {
        SuspendLayout();
        Text = "CATDOG 定位器模拟器 · 四档定位";
        Font = new Font("Microsoft YaHei UI", 10F);
        ForeColor = Ink;
        BackColor = Canvas;
        AutoScaleDimensions = new SizeF(96F, 96F);
        AutoScaleMode = AutoScaleMode.Dpi;
        StartPosition = FormStartPosition.CenterScreen;
        ClientSize = new Size(900, 570);
        MinimumSize = new Size(680, 450);

        var layout = Stack();
        layout.Padding = new Padding(24, 12, 24, 22);
        AddRow(layout, Header(), SizeType.Absolute, 62);
        AddRow(layout, Body(), SizeType.Percent, 100);
        Controls.Add(layout);

        SetStatus("已关机");
        SetInputsEnabled(true);
        _powerOn.Click += async (_, _) => await PowerOnAsync();
        _powerOff.Click += (_, _) => _running?.Cancel();
        FormClosing += (_, _) =>
        {
            _closing = true;
            _running?.Cancel();
            _buzzer.Stop();
        };
        Disposed += (_, _) => _buzzer.Dispose();
        Log("在小程序「管理设备」中查看序列号，也可输入设备 ID。填写令牌后点击「开机」。");
        ResumeLayout(true);
    }

    protected override void OnLoad(EventArgs e)
    {
        var workArea = Screen.FromControl(this).WorkingArea;
        MinimumSize = new Size(Math.Min(MinimumSize.Width, workArea.Width), Math.Min(MinimumSize.Height, workArea.Height));
        Size = new Size(Math.Min(Width, workArea.Width), Math.Min(Height, workArea.Height));
        Location = new Point(Math.Clamp(Left, workArea.Left, workArea.Right - Width),
            Math.Clamp(Top, workArea.Top, workArea.Bottom - Height));
        base.OnLoad(e);
    }

    private async Task PowerOnAsync()
    {
        if (_running is not null)
        {
            return;
        }

        TrackerConnection connection;
        try
        {
            connection = TrackerConnection.Create(_serverUrl.Text, _deviceId.Text, _token.Text);
        }
        catch (ArgumentException ex)
        {
            MessageBox.Show(this, ex.Message, "检查连接设置", MessageBoxButtons.OK, MessageBoxIcon.Information);
            return;
        }

        using var source = new CancellationTokenSource();
        _running = source;
        SetInputsEnabled(false);
        SetStatus("正在连接…");
        Log($"正在连接设备 {_deviceId.Text.Trim()}。");

        try
        {
            var reason = await new TrackerClient().RunAsync(connection,
                () =>
                {
                    if (!_closing)
                    {
                        SetStatus("已连接", connected: true);
                        Log("已连接 Go 服务，开始上报定位。");
                    }
                }, OnReport, Log, _buzzer.Play, source.Token);
            if (!_closing)
            {
                SetStatus(reason switch
                {
                    TrackerStopReason.RemoteShutdown => "已远程关机",
                    TrackerStopReason.Disconnected => "连接已断开",
                    _ => "已关机",
                });
                Log($"{_status.Text}。点击「开机」可重新连接。");
            }
        }
        catch (Exception ex)
        {
            if (!_closing)
            {
                SetStatus("连接已停止");
                var message = ex switch
                {
                    OperationCanceledException => "连接超时，请确认 Go 服务已启动。",
                    WebSocketException => $"通信失败，请检查 Go 服务地址、设备序列号和令牌。{ex.Message}",
                    _ => ex.Message,
                };
                Log(message);
            }
        }
        finally
        {
            _running = null;
            if (!_closing)
            {
                _buzzer.Stop();
                SetInputsEnabled(true);
            }
        }
    }

    private void OnReport(TrackerReport report)
    {
        if (_closing)
        {
            return;
        }

        _mode.Text = $"{TrackerClient.ModeLabel(report.Mode)}  ·  {TrackerClient.ModeIntervalLabel(report.Mode)}/次";
        _position.Text = FormattableString.Invariant($"{report.Latitude:F6}, {report.Longitude:F6}");
        _reportedAt.Text = $"{report.RecordedAt.ToLocalTime():yyyy-MM-dd HH:mm:ss}";
        _battery.Text = $"{report.BatteryPct}%";
        _signal.Text = $"{report.SignalBars} 格";
        Log($"已上报 {_position.Text}。");
    }

    private void SetStatus(string text, bool connected = false)
    {
        _status.Text = text;
        _status.ForeColor = connected ? Online : Muted;
        _status.BackColor = connected ? OnlineSoft : AccentSoft;
    }

    private void SetInputsEnabled(bool enabled)
    {
        var nextAction = enabled ? _powerOn : _powerOff;
        var moveFocus = enabled ? _powerOff.Focused
            : _powerOn.Focused || _serverUrl.Focused || _deviceId.Focused || _token.Focused;
        nextAction.Enabled = true;
        if (moveFocus)
        {
            nextAction.Select();
        }

        _serverUrl.Enabled = enabled;
        _deviceId.Enabled = enabled;
        _token.Enabled = enabled;
        _powerOn.Enabled = enabled;
        _powerOff.Enabled = !enabled;
        _powerOn.BackColor = enabled ? Accent : AccentSoft;
        _powerOn.ForeColor = enabled ? Color.White : Muted;
        _powerOff.BackColor = enabled ? Surface : AccentSoft;
        _powerOff.ForeColor = enabled ? Muted : Accent;
    }

    private void Log(string message)
    {
        if (_closing)
        {
            return;
        }

        if (_history.TextLength > 30_000)
        {
            var end = _history.Text.IndexOf('\n', 10_000);
            _history.Text = _history.Text[(end + 1)..];
        }

        _history.AppendText($"{DateTime.Now:HH:mm:ss}  {message}{Environment.NewLine}");
    }

    private TableLayoutPanel Header()
    {
        var header = Stack();
        header.ColumnCount = 4;
        header.RowCount = 1;
        header.ColumnStyles.Add(new ColumnStyle(SizeType.AutoSize));
        header.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 106));
        header.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 106));
        header.RowStyles.Add(new RowStyle(SizeType.Percent, 100));

        var title = Caption("定位器模拟器");
        title.Font = new Font(Font.FontFamily, 21F, FontStyle.Bold);
        title.ForeColor = Ink;
        header.Controls.Add(title, 0, 0);
        header.Controls.Add(_status, 1, 0);
        header.Controls.Add(_powerOn, 2, 0);
        header.Controls.Add(_powerOff, 3, 0);
        return header;
    }

    private Panel Body()
    {
        var cards = new TableLayoutPanel
        {
            ColumnCount = 3,
            RowCount = 1,
            Dock = DockStyle.Fill,
            Margin = Padding.Empty,
        };
        cards.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 51));
        cards.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 16));
        cards.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 49));
        cards.RowStyles.Add(new RowStyle(SizeType.Percent, 100));
        cards.Controls.Add(ConnectionCard(), 0, 0);
        cards.Controls.Add(TelemetryCard(), 2, 0);

        var log = Card("运行记录");
        var logSurface = new Panel
        {
            BackColor = Field,
            Dock = DockStyle.Fill,
            Margin = Padding.Empty,
            Padding = new Padding(10, 7, 10, 7),
        };
        _history.AccessibleName = "运行记录";
        logSurface.Controls.Add(_history);
        AddRow(log, logSurface, SizeType.Percent, 100);

        var body = Stack();
        AddRow(body, cards, SizeType.Absolute, 258);
        log.Margin = new Padding(0, 16, 0, 0);
        AddRow(body, log, SizeType.Percent, 100);

        var scroll = new Panel { AutoScroll = true, Dock = DockStyle.Fill, Margin = new Padding(0, 8, 0, 0) };
        void SetScrollSize() => scroll.AutoScrollMinSize = new Size(0, scroll.LogicalToDeviceUnits(404));
        scroll.HandleCreated += (_, _) => SetScrollSize();
        scroll.DpiChangedAfterParent += (_, _) => SetScrollSize();
        scroll.Controls.Add(body);
        return scroll;
    }

    private TableLayoutPanel ConnectionCard()
    {
        var card = Card("连接设置");
        _deviceId.PlaceholderText = "小程序「管理设备」里的序列号";
        _token.PlaceholderText = "粘贴本机 Go 服务的模拟器令牌";
        AddInput(card, "Go 服务地址", _serverUrl);
        AddInput(card, "设备序列号", _deviceId);
        AddInput(card, "模拟器令牌", _token);
        card.RowCount++;
        card.RowStyles.Add(new RowStyle(SizeType.Percent, 100));
        return card;
    }

    private TableLayoutPanel TelemetryCard()
    {
        var card = Card("定位数据");
        AddRow(card, Metric("模式与频率", _mode), SizeType.Absolute, 45);
        AddRow(card, Metric("最近坐标 · WGS-84", _position), SizeType.Absolute, 45);
        AddRow(card, Metric("最近上报时间", _reportedAt), SizeType.Absolute, 45);
        var measurements = new TableLayoutPanel
        {
            ColumnCount = 2,
            RowCount = 1,
            Dock = DockStyle.Fill,
            Margin = Padding.Empty,
        };
        measurements.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 50));
        measurements.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 50));
        measurements.RowStyles.Add(new RowStyle(SizeType.Percent, 100));
        measurements.Controls.Add(Metric("电量", _battery), 0, 0);
        measurements.Controls.Add(Metric("信号", _signal), 1, 0);
        AddRow(card, measurements, SizeType.Percent, 100);
        return card;
    }

    private TableLayoutPanel Card(string title)
    {
        var card = Stack();
        card.BackColor = Surface;
        card.Padding = new Padding(18, 13, 18, 13);
        PaintBorder(card);
        var heading = Caption(title);
        heading.Font = new Font(Font.FontFamily, 13F, FontStyle.Bold);
        heading.ForeColor = Ink;
        AddRow(card, heading, SizeType.Absolute, 32);
        return card;
    }

    private static void AddInput(TableLayoutPanel card, string caption, TextBox field)
    {
        AddRow(card, Caption(caption), SizeType.Absolute, 22);
        field.AccessibleName = caption;
        var frame = Stack();
        frame.Padding = new Padding(11, 0, 11, 0);
        frame.Margin = new Padding(0, 0, 0, 7);
        frame.BackColor = Field;
        PaintBorder(frame, field);
        field.Enter += (_, _) => frame.Invalidate();
        field.Leave += (_, _) => frame.Invalidate();
        AddRow(frame, field, SizeType.Percent, 100);
        AddRow(card, frame, SizeType.Absolute, 41);
    }

    private static void PaintBorder(Control control, TextBox? field = null)
    {
        control.Paint += (_, e) =>
        {
            using var pen = new Pen(field?.Focused == true ? Accent : Border);
            e.Graphics.DrawRectangle(pen, 0, 0, control.ClientSize.Width - 1, control.ClientSize.Height - 1);
        };
    }

    private static TableLayoutPanel Metric(string caption, Label value)
    {
        var metric = Stack();
        value.AccessibleName = caption;
        AddRow(metric, Caption(caption), SizeType.Absolute, 20);
        AddRow(metric, value, SizeType.Percent, 100);
        return metric;
    }

    private static TextBox Input(string text = "", bool secret = false) => new()
    {
        Anchor = AnchorStyles.Left | AnchorStyles.Right,
        BackColor = Field,
        BorderStyle = BorderStyle.None,
        ForeColor = Ink,
        Margin = Padding.Empty,
        Text = text,
        UseSystemPasswordChar = secret,
    };

    private static Label Caption(string text) => new()
    {
        Text = text,
        AutoSize = true,
        Anchor = AnchorStyles.Left,
        Margin = Padding.Empty,
        ForeColor = Muted,
        UseMnemonic = false,
    };

    private static Label Value(string text) => new()
    {
        Text = text,
        AutoEllipsis = true,
        Dock = DockStyle.Fill,
        Margin = Padding.Empty,
        ForeColor = Ink,
        UseMnemonic = false,
    };

    private static Button ActionButton(string text)
    {
        var button = new Button
        {
            Text = text,
            Dock = DockStyle.Fill,
            Margin = new Padding(8, 10, 0, 10),
            FlatStyle = FlatStyle.Flat,
            UseVisualStyleBackColor = false,
        };
        button.FlatAppearance.BorderSize = 0;
        return button;
    }

    private static TableLayoutPanel Stack()
    {
        var table = new TableLayoutPanel
        {
            ColumnCount = 1,
            Dock = DockStyle.Fill,
            Margin = Padding.Empty,
        };
        table.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
        return table;
    }

    private static void AddRow(TableLayoutPanel table, Control control, SizeType type, float size)
    {
        var row = table.RowCount++;
        table.RowStyles.Add(new RowStyle(type, size));
        table.Controls.Add(control, 0, row);
    }
}
