using System.Net;
using System.Text;

namespace Catdog.TrackerSimulator;

internal sealed record TrackerConnection(Uri Endpoint, string Token)
{
    public const string DefaultServerUrl = "http://127.0.0.1:8080";

    public static TrackerConnection Create(string serverUrl, string deviceId, string token)
    {
        if (!Uri.TryCreate(serverUrl.Trim(), UriKind.Absolute, out var server) ||
            server.Scheme is not ("http" or "https" or "ws" or "wss") ||
            !(server.Host.Equals("localhost", StringComparison.OrdinalIgnoreCase) ||
              (IPAddress.TryParse(server.DnsSafeHost, out var address) && IPAddress.IsLoopback(address))) ||
            server.AbsolutePath != "/" || server.Query.Length != 0 ||
            server.Fragment.Length != 0 || server.UserInfo.Length != 0)
        {
            throw new ArgumentException("请输入本机 Go 服务地址，例如 http://127.0.0.1:8080。");
        }

        deviceId = deviceId.Trim();
        if (deviceId is "" or "." or ".." || deviceId.EnumerateRunes().Count() > 64 ||
            deviceId.EnumerateRunes().Any(Rune.IsControl))
        {
            throw new ArgumentException("请输入本地测试定位器的设备序列号或设备 ID。");
        }

        token = token.Trim();
        if (token.Length == 0 || token.Any(char.IsWhiteSpace))
        {
            throw new ArgumentException("请输入与 Go 服务配置一致的模拟器令牌。");
        }

        var endpoint = new UriBuilder(server)
        {
            Scheme = server.Scheme is "https" or "wss" ? "wss" : "ws",
            Path = $"/v1/dev/trackers/{Uri.EscapeDataString(deviceId)}/connect",
            Query = "modeProtocol=2",
        };
        return new TrackerConnection(endpoint.Uri, token);
    }
}
