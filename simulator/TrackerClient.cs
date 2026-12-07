using System.Net.WebSockets;
using System.Text.Json;

namespace Catdog.TrackerSimulator;

internal enum TrackerStopReason { LocalShutdown, RemoteShutdown, Disconnected }

internal sealed class TrackerClient(TimeProvider? timeProvider = null)
{
    private const int BatteryPct = 80;
    private const int SignalBars = 4;
    private const int MessageLimit = 8192;
    private const string EmergencyMode = "emergency";

    private static readonly JsonSerializerOptions JsonOptions = new(JsonSerializerDefaults.Web);
    private static readonly TimeSpan EmergencyDuration = TimeSpan.FromMinutes(5);
    private readonly TimeProvider _clock = timeProvider ?? TimeProvider.System;

    private static readonly (double Latitude, double Longitude)[] Route =
    [
        (30.65046, 104.07344), (30.65064, 104.07363), (30.65088, 104.07385),
        (30.65109, 104.07364), (30.65091, 104.07339), (30.65060, 104.07322),
    ];

    public static int ModeSeconds(string? mode) => mode switch
    {
        "normal" => 600,
        "power-saving" => 1800,
        "search" => 120,
        EmergencyMode => 10,
        _ => 0,
    };

    public static string ModeLabel(string mode) => mode switch
    {
        "power-saving" => "省电模式",
        "search" => "极速模式",
        EmergencyMode => "紧急模式",
        _ => "日常模式",
    };

    public static string ModeIntervalLabel(string mode)
    {
        var seconds = ModeSeconds(mode);
        return seconds < 60 ? $"{seconds} 秒" : $"{seconds / 60} 分钟";
    }

    public async Task<TrackerStopReason> RunAsync(
        TrackerConnection connection,
        Action onConnected,
        Action<TrackerReport> onReport,
        Action<string> log,
        Action playSound,
        CancellationToken cancellationToken)
    {
        using var socket = new ClientWebSocket();
        socket.Options.Proxy = null;
        socket.Options.KeepAliveInterval = TimeSpan.FromSeconds(25);
        socket.Options.KeepAliveTimeout = TimeSpan.FromSeconds(15);
        socket.Options.SetRequestHeader("Authorization", $"Bearer {connection.Token}");

        try
        {
            using (var connectTimeout = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken))
            {
                connectTimeout.CancelAfter(TimeSpan.FromSeconds(8));
                await socket.ConnectAsync(connection.Endpoint, connectTimeout.Token);
            }

            onConnected();
            var mode = "normal";
            var restoreMode = mode;
            long? emergencyStartedAt = null;
            var reportIntervalStartedAt = _clock.GetTimestamp();
            var point = 0;

            async Task ReportAsync(bool advance)
            {
                if (advance)
                {
                    point = (point + 1) % Route.Length;
                }

                var (latitude, longitude) = Route[point];
                var report = new TrackerReport("report", "WGS84", latitude, longitude,
                    DateTime.UtcNow, BatteryPct, SignalBars, mode);
                await SendAsync(socket, report, cancellationToken);
                onReport(report);
            }

            await ReportAsync(advance: false);
            Task<TrackerCommand?> read = ReceiveAsync(socket, cancellationToken);

            while (!cancellationToken.IsCancellationRequested)
            {
                var now = _clock.GetTimestamp();
                var untilExpiry = emergencyStartedAt is { } startedAt
                    ? EmergencyDuration - _clock.GetElapsedTime(startedAt, now)
                    : TimeSpan.MaxValue;
                if (untilExpiry <= TimeSpan.Zero)
                {
                    mode = restoreMode;
                    emergencyStartedAt = null;
                    reportIntervalStartedAt = now;
                    log($"紧急模式已满 5 分钟，已恢复{ModeLabel(mode)}，每 {ModeIntervalLabel(mode)}上报。");
                    await ReportAsync(advance: false);
                    continue;
                }

                var untilReport = TimeSpan.FromSeconds(ModeSeconds(mode)) - _clock.GetElapsedTime(reportIntervalStartedAt, now);
                if (untilReport <= TimeSpan.Zero)
                {
                    reportIntervalStartedAt = now;
                    await ReportAsync(advance: true);
                    continue;
                }

                using var wait = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
                var wakeAfter = untilReport < untilExpiry ? untilReport : untilExpiry;
                var scheduled = Task.Delay(wakeAfter, _clock, wait.Token);
                if (await Task.WhenAny(read, scheduled) == scheduled)
                {
                    continue;
                }
                wait.Cancel();

                // Apply an expired emergency window before a command received at the same time.
                if (emergencyStartedAt is { } windowStart && _clock.GetElapsedTime(windowStart) >= EmergencyDuration)
                {
                    continue;
                }

                var command = await read;
                if (command is null)
                {
                    await CloseOutputAsync(socket);
                    return TrackerStopReason.Disconnected;
                }

                if (command is { Type: "command", CommandId: { Length: > 0 } id })
                {
                    var ok = true;
                    switch (command.Action)
                    {
                        case "sound":
                            try
                            {
                                playSound();
                                log("收到声音寻宠指令，已触发提示音。");
                            }
                            catch (Exception ex)
                            {
                                ok = false;
                                log($"提示音执行失败。{ex.Message}");
                            }
                            break;
                        case "set-mode" when command.Mode is { } requestedMode && ModeSeconds(requestedMode) > 0:
                            if (requestedMode != mode)
                            {
                                reportIntervalStartedAt = _clock.GetTimestamp();
                                emergencyStartedAt = null;
                                if (requestedMode == EmergencyMode)
                                {
                                    restoreMode = mode;
                                    emergencyStartedAt = reportIntervalStartedAt;
                                }
                                mode = requestedMode;
                                var limit = mode == EmergencyMode ? "，持续 5 分钟" : "";
                                log($"切换为{ModeLabel(mode)}，每 {ModeIntervalLabel(mode)}上报{limit}。");
                                await ReportAsync(advance: false);
                            }
                            break;
                        case "shutdown":
                            log("收到远程关机指令，正在停止定位上报。");
                            try
                            {
                                await SendAsync(socket, new TrackerAck("ack", id, true), cancellationToken);
                                log($"已发送关机回执（{id}）。");
                                await CloseOutputAsync(socket);
                            }
                            catch (Exception ex) when (ex is WebSocketException or OperationCanceledException)
                            {
                                log("关机回执发送失败，定位器仍会关机。");
                            }
                            return TrackerStopReason.RemoteShutdown;
                        default:
                            ok = false;
                            log("收到无法执行的指令。");
                            break;
                    }

                    await SendAsync(socket, new TrackerAck("ack", id, ok), cancellationToken);
                    log($"已发送{(ok ? "成功" : "失败")}回执（{id}）。");
                }

                read = ReceiveAsync(socket, cancellationToken);
            }

            return TrackerStopReason.LocalShutdown;
        }
        catch (OperationCanceledException) when (cancellationToken.IsCancellationRequested)
        {
            return TrackerStopReason.LocalShutdown;
        }
    }

    private static ValueTask SendAsync<T>(ClientWebSocket socket, T message, CancellationToken cancellationToken)
    {
        var bytes = JsonSerializer.SerializeToUtf8Bytes(message, JsonOptions);
        return socket.SendAsync(bytes.AsMemory(), WebSocketMessageType.Text, true, cancellationToken);
    }

    private static async Task<TrackerCommand?> ReceiveAsync(ClientWebSocket socket, CancellationToken cancellationToken)
    {
        var buffer = new byte[MessageLimit];
        var length = 0;
        while (length < buffer.Length)
        {
            var frame = await socket.ReceiveAsync(buffer.AsMemory(length), cancellationToken);
            if (frame.MessageType == WebSocketMessageType.Close)
            {
                return null;
            }

            if (frame.MessageType != WebSocketMessageType.Text)
            {
                throw new InvalidDataException("Go 服务返回了非文本消息。");
            }

            length += frame.Count;
            if (frame.EndOfMessage)
            {
                return JsonSerializer.Deserialize<TrackerCommand>(buffer.AsSpan(0, length), JsonOptions)
                    ?? throw new InvalidDataException("Go 服务返回了空消息。");
            }
        }

        throw new InvalidDataException("Go 服务消息超过大小限制。");
    }

    private static async Task CloseOutputAsync(ClientWebSocket socket)
    {
        using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(1));
        await socket.CloseOutputAsync(WebSocketCloseStatus.NormalClosure, "Powered off", timeout.Token);
    }
}

internal sealed record TrackerReport(string Type, string CoordinateSystem, double Latitude, double Longitude,
    DateTime RecordedAt, int BatteryPct, int SignalBars, string Mode);

internal sealed record TrackerCommand(string? Type, string? CommandId, string? Action, string? Mode);

internal sealed record TrackerAck(string Type, string CommandId, bool Ok);
