using System.Globalization;

namespace Catdog.TrackerSimulator;

internal static class Program
{
    public const string TokenEnvironmentVariable = "CATDOG_SIM_TOKEN";

    [STAThread]
    private static int Main(string[] args)
    {
        if (args.Length > 0)
        {
            return RunHeadlessAsync(args).GetAwaiter().GetResult();
        }

        ApplicationConfiguration.Initialize();
        Application.Run(new SimulatorForm());
        return 0;
    }

    private static async Task<int> RunHeadlessAsync(string[] args)
    {
        Console.OutputEncoding = System.Text.Encoding.UTF8;
        var deviceId = "";
        var serverUrl = TrackerConnection.DefaultServerUrl;
        var duration = Timeout.InfiniteTimeSpan;

        try
        {
            if (args[0] != "--headless" || args.Length % 2 == 0)
            {
                throw new ArgumentException("命令行用法：--headless --device-id <设备序列号或 ID> [--url <Go 地址>] [--seconds <运行秒数>]");
            }

            for (var i = 1; i < args.Length; i += 2)
            {
                var value = args[i + 1];
                switch (args[i])
                {
                    case "--device-id":
                        deviceId = value;
                        break;
                    case "--url":
                        serverUrl = value;
                        break;
                    case "--seconds" when int.TryParse(value, NumberStyles.None, CultureInfo.InvariantCulture, out var seconds)
                                          && seconds is > 0 and <= 86400:
                        duration = TimeSpan.FromSeconds(seconds);
                        break;
                    default:
                        throw new ArgumentException("命令行参数无效。请检查 --device-id、--url 和 --seconds。");
                }
            }

            var token = Environment.GetEnvironmentVariable(TokenEnvironmentVariable) ?? "";
            var connection = TrackerConnection.Create(serverUrl, deviceId, token);
            using var source = new CancellationTokenSource(duration);
            ConsoleCancelEventHandler cancel = (_, e) =>
            {
                e.Cancel = true;
                source.Cancel();
            };
            Console.CancelKeyPress += cancel;
            try
            {
                var reason = await new TrackerClient().RunAsync(connection,
                    () => Console.WriteLine("connected"),
                    report => Console.WriteLine(FormattableString.Invariant(
                        $"report {report.RecordedAt:O} {report.Mode} {report.Latitude:F6} {report.Longitude:F6}")),
                    Console.WriteLine,
                    () => Console.WriteLine("sound"),
                    source.Token);
                Console.WriteLine($"stopped {reason}");
                return reason == TrackerStopReason.Disconnected ? 1 : 0;
            }
            finally
            {
                Console.CancelKeyPress -= cancel;
            }
        }
        catch (Exception ex)
        {
            Console.Error.WriteLine($"模拟器停止：{ex.Message}");
            return 1;
        }
    }
}
