using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Text.RegularExpressions;
using System.Web;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace OghAuthHost;

/// <summary>
/// Ephemeral isolated WebView2 OAuth helper implementing OpenGameHUB's auth-browser-security.md:
/// - Disposable AuthProfile/{guid} deleted in finally
/// - Strict HTTPS + DNS-label right-to-left host allowlist
/// - No ExecuteScriptAsync, no AddHostObjectToScript, no DevTools/downloads/new-windows
/// - Capped 1 MiB response body reads, JSON-only stdout, exits immediately on completion (0 MB resident)
/// </summary>
internal static class Program
{
    private const int MaxResponseBytes = 1024 * 1024; // 1 MiB cap

    private static readonly JsonSerializerOptions JsonOptions = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.CamelCase,
        DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull
    };

    private static readonly Dictionary<string, string[]> Allowlists = new(StringComparer.OrdinalIgnoreCase)
    {
        ["xbox"] = ["login.live.com", "login.microsoftonline.com", "account.live.com", "signup.live.com"],
        ["epic"] = ["legendary.gl", "epicgames.com", "unrealengine.com"],
        ["steam"] = ["steamcommunity.com", "steampowered.com"],
        ["battlenet"] = ["battle.net", "blizzard.com"]
    };

    private static readonly Regex SteamIdRegex = new(@"g_steamID\s*=\s*""(\d{17})""", RegexOptions.Compiled);
    private static readonly Regex SteamKeyRegex = new(@"Key:\s*([0-9a-fA-F]{32})", RegexOptions.Compiled);

    [STAThread]
    public static int Main(string[] args)
    {
        Console.OutputEncoding = Encoding.UTF8;
        var parsed = ParseArgs(args);
        if (!parsed.TryGetValue("provider", out var provider)
            || !parsed.TryGetValue("url", out var startUrl)
            || !Allowlists.TryGetValue(provider, out var allowedHosts))
        {
            WriteResult(new AuthResult { Ok = false, Error = "Usage: ogh-auth --provider <xbox|epic|steam|battlenet> --url <https://...> [--state <csrf>]" });
            return 2;
        }

        if (!IsAllowedHttpsUrl(startUrl, allowedHosts))
        {
            WriteResult(new AuthResult { Ok = false, Error = "Start URL violates provider HTTPS allowlist" });
            return 2;
        }

        parsed.TryGetValue("state", out var expectedState);
        parsed.TryGetValue("title", out var windowTitle);
        windowTitle ??= $"Sign in — {provider}";

        var profileDir = Path.Combine(
            Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
            "OpenGameHUB",
            "AuthProfile",
            Guid.NewGuid().ToString("N"));

        AuthResult? finalResult = null;

        try
        {
            Directory.CreateDirectory(profileDir);
            ApplicationConfiguration.Initialize();

            using var form = new Form
            {
                Text = windowTitle,
                Width = 520,
                Height = 720,
                StartPosition = FormStartPosition.CenterScreen
            };

            using var webView = new WebView2 { Dock = DockStyle.Fill };
            form.Controls.Add(webView);

            string? capturedSteamId = null;
            string? capturedSteamKey = null;

            form.Shown += async (_, _) =>
            {
                try
                {
                    var env = await CoreWebView2Environment.CreateAsync(null, profileDir);
                    await webView.EnsureCoreWebView2Async(env);

                    var core = webView.CoreWebView2;
                    core.Settings.AreDevToolsEnabled = false;
                    core.Settings.AreDefaultContextMenusEnabled = false;
                    core.Settings.AreBrowserAcceleratorKeysEnabled = false;
                    core.Settings.IsStatusBarEnabled = false;
                    core.Settings.IsZoomControlEnabled = false;
                    core.Settings.IsBuiltInErrorPageEnabled = false;

                    core.NewWindowRequested += (_, e) => e.Handled = true;
                    core.DownloadStarting += (_, e) => e.Cancel = true;

                    core.NavigationStarting += (_, e) =>
                    {
                        if (!IsAllowedHttpsUrl(e.Uri, allowedHosts))
                        {
                            e.Cancel = true;
                            return;
                        }

                        if (provider.Equals("xbox", StringComparison.OrdinalIgnoreCase)
                            && TryExtractXboxCode(e.Uri, expectedState, out var code))
                        {
                            e.Cancel = true;
                            finalResult = new AuthResult { Ok = true, Code = code };
                            form.Close();
                        }
                    };

                    core.WebResourceResponseReceived += async (_, e) =>
                    {
                        try
                        {
                            var uri = e.Request.Uri;
                            if (!IsAllowedHttpsUrl(uri, allowedHosts))
                                return;

                            if (provider.Equals("epic", StringComparison.OrdinalIgnoreCase)
                                && PathMatches(uri, "/id/api/redirect"))
                            {
                                var body = await ReadCappedBodyAsync(e.Response);
                                if (body is not null && TryExtractEpicCode(body, out var code))
                                {
                                    finalResult = new AuthResult { Ok = true, Code = code };
                                    form.BeginInvoke(form.Close);
                                }
                            }
                            else if (provider.Equals("steam", StringComparison.OrdinalIgnoreCase))
                            {
                                var body = await ReadCappedBodyAsync(e.Response);
                                if (body is null)
                                    return;

                                var idMatch = SteamIdRegex.Match(body);
                                if (idMatch.Success)
                                    capturedSteamId = idMatch.Groups[1].Value;

                                if (PathMatches(uri, "/dev/apikey"))
                                {
                                    var keyMatch = SteamKeyRegex.Match(body);
                                    if (keyMatch.Success)
                                        capturedSteamKey = keyMatch.Groups[1].Value;
                                }

                                if (!string.IsNullOrEmpty(capturedSteamId) && !string.IsNullOrEmpty(capturedSteamKey))
                                {
                                    finalResult = new AuthResult
                                    {
                                        Ok = true,
                                        SteamId = capturedSteamId,
                                        SteamApiKey = capturedSteamKey
                                    };
                                    form.BeginInvoke(form.Close);
                                }
                            }
                        }
                        catch
                        {
                            // Ignore unreadable sub-resource responses
                        }
                    };

                    core.Navigate(startUrl);
                }
                catch (Exception ex)
                {
                    finalResult = new AuthResult { Ok = false, Error = ex.Message };
                    form.Close();
                }
            };

            Application.Run(form);
            webView.Dispose();
        }
        catch (Exception ex)
        {
            finalResult = new AuthResult { Ok = false, Error = ex.Message };
        }
        finally
        {
            TryDeleteDirectory(profileDir);
        }

        finalResult ??= new AuthResult { Ok = false, Cancelled = true, Error = "Sign-in cancelled" };
        WriteResult(finalResult);
        return finalResult.Ok ? 0 : 1;
    }

    private static async Task<string?> ReadCappedBodyAsync(CoreWebView2WebResourceResponseView response)
    {
        try
        {
            using var stream = await response.GetContentAsync();
            if (stream is null)
                return null;

            using var ms = new MemoryStream();
            var buf = new byte[16384];
            var total = 0;
            while (total < MaxResponseBytes)
            {
                var n = await stream.ReadAsync(buf.AsMemory(0, Math.Min(buf.Length, MaxResponseBytes - total)));
                if (n <= 0)
                    break;
                ms.Write(buf, 0, n);
                total += n;
            }
            return Encoding.UTF8.GetString(ms.ToArray());
        }
        catch
        {
            return null;
        }
    }

    private static bool TryExtractXboxCode(string rawUrl, string? expectedState, out string code)
    {
        code = string.Empty;
        if (!Uri.TryCreate(rawUrl, UriKind.Absolute, out var uri))
            return false;
        if (!uri.Host.Equals("login.live.com", StringComparison.OrdinalIgnoreCase)
            || !PathMatches(rawUrl, "/oauth20_desktop.srf"))
            return false;

        var q = HttpUtility.ParseQueryString(uri.Query);
        if (!string.IsNullOrEmpty(expectedState) && q["state"] != expectedState)
            return false;

        code = (q["code"] ?? string.Empty).Trim();
        return code.Length > 0;
    }

    private static bool TryExtractEpicCode(string body, out string code)
    {
        code = string.Empty;
        try
        {
            using var doc = JsonDocument.Parse(body);
            if (doc.RootElement.TryGetProperty("authorizationCode", out var el)
                && el.ValueKind == JsonValueKind.String)
            {
                code = (el.GetString() ?? string.Empty).Trim();
                return code.Length > 0;
            }
        }
        catch { }
        return false;
    }

    private static bool IsAllowedHttpsUrl(string rawUrl, string[] allowedHosts)
    {
        if (!Uri.TryCreate(rawUrl, UriKind.Absolute, out var uri))
            return false;
        if (!uri.Scheme.Equals("https", StringComparison.OrdinalIgnoreCase))
            return false;

        var hostLabels = uri.Host.TrimEnd('.').Split('.');
        foreach (var entry in allowedHosts)
        {
            var allowLabels = entry.TrimEnd('.').Split('.');
            if (hostLabels.Length < allowLabels.Length)
                continue;
            var match = true;
            for (var i = 1; i <= allowLabels.Length; i++)
            {
                if (!hostLabels[^i].Equals(allowLabels[^i], StringComparison.OrdinalIgnoreCase))
                {
                    match = false;
                    break;
                }
            }
            if (match)
                return true;
        }
        return false;
    }

    private static bool PathMatches(string rawUrl, string expectedPath)
    {
        if (!Uri.TryCreate(rawUrl, UriKind.Absolute, out var uri))
            return false;
        var actual = uri.AbsolutePath.Split('/', StringSplitOptions.RemoveEmptyEntries);
        var expected = expectedPath.Split('/', StringSplitOptions.RemoveEmptyEntries);
        if (actual.Length != expected.Length)
            return false;
        for (var i = 0; i < expected.Length; i++)
        {
            if (!actual[i].Equals(expected[i], StringComparison.OrdinalIgnoreCase))
                return false;
        }
        return true;
    }

    private static void TryDeleteDirectory(string path)
    {
        for (var attempt = 0; attempt < 5; attempt++)
        {
            try
            {
                if (Directory.Exists(path))
                    Directory.Delete(path, recursive: true);
                return;
            }
            catch
            {
                Thread.Sleep(150);
            }
        }
    }

    private static Dictionary<string, string> ParseArgs(string[] args)
    {
        var map = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        for (var i = 0; i < args.Length - 1; i++)
        {
            if (args[i].StartsWith("--", StringComparison.Ordinal))
            {
                map[args[i][2..]] = args[i + 1];
                i++;
            }
        }
        return map;
    }

    private static void WriteResult(AuthResult r) =>
        Console.WriteLine(JsonSerializer.Serialize(r, JsonOptions));

    private sealed class AuthResult
    {
        public bool Ok { get; init; }
        public bool Cancelled { get; init; }
        public string? Error { get; init; }
        public string? Code { get; init; }
        public string? SteamId { get; init; }
        public string? SteamApiKey { get; init; }
    }
}
