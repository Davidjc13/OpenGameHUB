using System.Management;
using System.Reflection;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using GameFinder.Common;
using GameFinder.StoreHandlers.EADesktop;
using GameFinder.StoreHandlers.EADesktop.Crypto;
using GameFinder.StoreHandlers.EADesktop.Crypto.Windows;
using GameFinder.StoreHandlers.Xbox;
using GameLib;
using GameLib.Core;
using GameLibGame = GameLib.Core.IGame;
using GameLib.Plugin.Steam.Model;
using NexusMods.Paths;
using OneOf;

namespace OghCSharpBridge;

internal static class Program
{
    private static readonly JsonSerializerOptions JsonOptions = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.CamelCase,
        DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull
    };

    public static int Main(string[] args)
    {
        Console.OutputEncoding = Encoding.UTF8;

        if (args.Length == 0)
        {
            WriteJson(new BridgeResponse { Ok = false, Error = "Usage: ogh-bridge <scan-installed|scan-xbox|ea-decrypt <path>>" });
            return 2;
        }

        try
        {
            return args[0].ToLowerInvariant() switch
            {
                "scan-installed" => RunScanInstalled(),
                "scan-xbox" => RunScanXbox(),
                "ea-decrypt" => RunEaDecrypt(args.Length > 1 ? args[1] : string.Empty),
                _ => Fail($"Unknown command: {args[0]}")
            };
        }
        catch (Exception ex)
        {
            WriteJson(new BridgeResponse { Ok = false, Error = ex.Message });
            return 1;
        }
    }

    private static int Fail(string error)
    {
        WriteJson(new BridgeResponse { Ok = false, Error = error });
        return 2;
    }

    private static void WriteJson<T>(T value)
    {
        Console.WriteLine(JsonSerializer.Serialize(value, JsonOptions));
    }

    // ------------------------------------------------------------------
    // scan-installed (GameLib.NET)
    // ------------------------------------------------------------------
    private static int RunScanInstalled()
    {
        var manager = new LauncherManager(new LauncherOptions
        {
            QueryOnlineData = false,
            LoadLocalCatalogData = true,
            SearchExecutables = true
        });

        manager.Refresh(CancellationToken.None);

        var games = new List<GameDto>();
        foreach (var launcher in manager.GetLaunchers())
        {
            if (!launcher.IsInstalled)
                continue;

            var platform = MapPlatform(launcher.Name);
            foreach (var game in launcher.Games)
            {
                var mapped = MapGame(platform, launcher, game);
                if (mapped is not null && !IsExcluded(mapped))
                    games.Add(mapped);
            }
        }

        var filtered = games
            .Where(g => !IsEpicWrapperForNativeLauncher(g, games))
            .ToList();

        WriteJson(new BridgeResponse { Ok = true, Games = filtered });
        return 0;
    }

    private static GameDto? MapGame(int platform, ILauncher launcher, GameLibGame game)
    {
        if (string.IsNullOrWhiteSpace(game.Name))
            return null;

        try
        {
            var executable = ResolveExecutable(game);
            var launchSpec = BuildLaunchSpec(platform, launcher, game, executable);
            var isInstalled = !string.IsNullOrWhiteSpace(game.InstallDir) && Directory.Exists(game.InstallDir);

            return new GameDto
            {
                Id = BuildStableId(platform, game),
                Platform = platform,
                PlatformGameId = game.Id ?? string.Empty,
                Title = game.Name,
                IsInstalled = isInstalled,
                InstallPath = isInstalled ? game.InstallDir : null,
                LaunchKind = launchSpec.Kind,
                LaunchValue = launchSpec.Value
            };
        }
        catch
        {
            return null;
        }
    }

    private static string BuildStableId(int platform, GameLibGame game)
    {
        var platformSlug = PlatformSlug(platform);
        var normalizedPath = NormalizeInstallPath(game.InstallDir);
        if (!string.IsNullOrEmpty(normalizedPath))
        {
            var slug = Convert.ToHexString(SHA256.HashData(Encoding.UTF8.GetBytes(normalizedPath)))[..16]
                .ToLowerInvariant();
            return $"{platformSlug}:path:{slug}";
        }

        if (!string.IsNullOrWhiteSpace(game.Id))
            return $"{platformSlug}:{game.Id}";

        var titleSlug = string.Concat(game.Name.Where(char.IsLetterOrDigit)).ToLowerInvariant();
        return $"{platformSlug}:title:{titleSlug}";
    }

    private static string? NormalizeInstallPath(string? path)
    {
        if (string.IsNullOrWhiteSpace(path) || !Directory.Exists(path))
            return null;

        try
        {
            return Path.GetFullPath(path)
                .TrimEnd(Path.DirectorySeparatorChar, Path.AltDirectorySeparatorChar)
                .ToLowerInvariant();
        }
        catch
        {
            return path.ToLowerInvariant();
        }
    }

    private static (string Kind, string Value) BuildLaunchSpec(
        int platform,
        ILauncher launcher,
        GameLibGame game,
        string? executable)
    {
        if (platform == PlatformSteam && game is SteamGame steamGame && !string.IsNullOrWhiteSpace(steamGame.Id))
        {
            var steamExe = ResolveLauncherExecutable(launcher, "steam.exe");
            if (steamExe is not null)
                return ("launcher-args", $"{steamExe}|-applaunch {steamGame.Id}");
        }

        if (platform == PlatformEa && !string.IsNullOrWhiteSpace(game.LaunchString))
        {
            var ls = game.LaunchString.Trim();
            if (ls.Contains("://", StringComparison.Ordinal))
                return ("protocol", ls);

            var eaLauncher = ResolveLauncherExecutable(launcher, "EADesktop.exe")
                ?? ResolveLauncherExecutable(launcher, "EALauncher.exe");
            if (eaLauncher is not null)
                return ("launcher-args", $"{eaLauncher}|{ls}");
        }

        if (!string.IsNullOrWhiteSpace(game.LaunchString))
        {
            var ls = game.LaunchString.Trim();
            if (ls.Contains("://", StringComparison.Ordinal))
                return ("protocol", ls);

            if (ls.StartsWith('-') || ls.StartsWith("--", StringComparison.Ordinal))
            {
                var launcherExe = ResolveLauncherExecutable(launcher);
                if (launcherExe is not null)
                    return ("launcher-args", $"{launcherExe}|{ls}");
            }

            var launchExe = ls.Split(' ')[0];
            if (File.Exists(launchExe))
                return ("executable", ls);
        }

        if (!string.IsNullOrWhiteSpace(executable))
            return ("executable", executable);

        if (!string.IsNullOrWhiteSpace(game.Executable) && File.Exists(game.Executable))
            return ("executable", game.Executable);

        throw new InvalidOperationException($"Cannot determine launch for {game.Name}");
    }

    private static string? ResolveExecutable(GameLibGame game)
    {
        if (!string.IsNullOrWhiteSpace(game.Executable) && File.Exists(game.Executable))
            return game.Executable;

        foreach (var exe in game.Executables)
        {
            if (File.Exists(exe) && !IsUtilityExecutable(exe))
                return exe;
        }

        if (string.IsNullOrWhiteSpace(game.InstallDir) || !Directory.Exists(game.InstallDir))
            return null;

        return Directory
            .GetFiles(game.InstallDir, "*.exe", SearchOption.TopDirectoryOnly)
            .Where(path => !IsUtilityExecutable(path))
            .OrderByDescending(path => new FileInfo(path).Length)
            .FirstOrDefault();
    }

    private static string? ResolveLauncherExecutable(ILauncher launcher, string? preferredName = null)
    {
        if (!string.IsNullOrWhiteSpace(launcher.Executable) && File.Exists(launcher.Executable))
            return launcher.Executable;

        if (!string.IsNullOrWhiteSpace(preferredName) && !string.IsNullOrWhiteSpace(launcher.InstallDir))
        {
            var candidate = Path.Combine(launcher.InstallDir, preferredName);
            if (File.Exists(candidate))
                return candidate;
        }

        return null;
    }

    private static bool IsUtilityExecutable(string path)
    {
        var name = Path.GetFileName(path).ToLowerInvariant();
        return name.Contains("unins", StringComparison.Ordinal)
               || name.Contains("install", StringComparison.Ordinal)
               || name.Contains("redist", StringComparison.Ordinal)
               || name.Contains("crash", StringComparison.Ordinal)
               || name.Contains("setup", StringComparison.Ordinal)
               || name.Contains("autorun", StringComparison.Ordinal)
               || name.Contains("uplayinstaller", StringComparison.Ordinal)
               || name.Contains("createdump", StringComparison.Ordinal)
               || name.Contains("dotnet", StringComparison.Ordinal)
               || name is "unitycrashhandler64.exe" or "unitycrashhandler32.exe";
    }

    private static bool IsExcluded(GameDto g)
    {
        if (g.Platform == PlatformRiot)
        {
            if (!string.IsNullOrWhiteSpace(g.PlatformGameId) && g.PlatformGameId.Contains('.', StringComparison.Ordinal))
                return true;
            if (g.Title.Contains(".live", StringComparison.OrdinalIgnoreCase)
                || g.Title.Contains(".pbe", StringComparison.OrdinalIgnoreCase)
                || g.Title.Contains(".game_patch", StringComparison.OrdinalIgnoreCase))
                return true;
        }

        if (g.Platform == PlatformSteam && g.PlatformGameId == "228980")
            return true;

        if (g.Title.Contains("steamworks common", StringComparison.OrdinalIgnoreCase)
            || g.Title.Contains("steamworks redistribut", StringComparison.OrdinalIgnoreCase)
            || g.Title.Contains("provisioning", StringComparison.OrdinalIgnoreCase)
            || g.Title.Contains("redistributable", StringComparison.OrdinalIgnoreCase))
            return true;

        return !string.IsNullOrWhiteSpace(g.InstallPath)
               && g.InstallPath.Contains("steamworks shared", StringComparison.OrdinalIgnoreCase);
    }

    private static bool IsEpicWrapperForNativeLauncher(GameDto game, List<GameDto> all)
    {
        if (game.Platform != PlatformEpic)
            return false;

        var titleKey = NormalizeTitle(game.Title).ToLowerInvariant();
        return all.Any(other =>
            other.Platform is PlatformRiot or PlatformUbisoft or PlatformEa or PlatformBattleNet or PlatformRockstar
            && NormalizeTitle(other.Title).ToLowerInvariant() == titleKey);
    }

    private static string NormalizeTitle(string title)
    {
        var normalized = title.Trim();
        foreach (var suffix in new[]
                 {
                     "™", "®", "©",
                     " - Steam", " (Steam)",
                     " - PC", " (PC)",
                     " - Windows", " (Windows)",
                     " Game Preview", " - Game Preview"
                 })
            normalized = normalized.Replace(suffix, string.Empty, StringComparison.OrdinalIgnoreCase);
        return normalized.Trim();
    }

    // ------------------------------------------------------------------
    // scan-xbox (GameFinder.StoreHandlers.Xbox)
    // ------------------------------------------------------------------
    private static int RunScanXbox()
    {
        var handler = new XboxHandler(FileSystem.Shared);
        var entries = new List<XboxGameDto>();

        foreach (var result in handler.FindAllGames())
        {
            if (!result.TryGetGame(out var xboxGame))
                continue;

            entries.Add(new XboxGameDto
            {
                Id = xboxGame.Id.Value,
                DisplayName = xboxGame.DisplayName,
                Path = xboxGame.Path.ToString()
            });
        }

        WriteJson(new BridgeResponse { Ok = true, XboxGames = entries });
        return 0;
    }

    // ------------------------------------------------------------------
    // ea-decrypt (GameFinder.StoreHandlers.EADesktop + WMI)
    // ------------------------------------------------------------------
    private static int RunEaDecrypt(string installInfoPath)
    {
        if (string.IsNullOrWhiteSpace(installInfoPath) || !File.Exists(installInfoPath))
        {
            WriteJson(new BridgeResponse { Ok = false, Error = "InstallInfo file not found" });
            return 1;
        }

        var method = typeof(EADesktopHandler).GetMethod(
            "DecryptInstallInfoFile",
            BindingFlags.NonPublic | BindingFlags.Static);

        if (method is null)
        {
            WriteJson(new BridgeResponse { Ok = false, Error = "DecryptInstallInfoFile method unavailable" });
            return 1;
        }

        var installInfoFile = FileSystem.Shared.FromUnsanitizedFullPath(installInfoPath);
        var baseProvider = new HardwareInfoProvider();
        var providers = new List<IHardwareInfoProvider> { baseProvider };

        string? defaultGpu = null;
        try { defaultGpu = baseProvider.GetVideoControllerDeviceId(); } catch { }

        foreach (var gpuId in GetVideoControllerDeviceIds())
        {
            if (string.Equals(gpuId, defaultGpu, StringComparison.OrdinalIgnoreCase))
                continue;
            providers.Add(new OverrideGpuProvider(baseProvider, gpuId));
        }

        foreach (var provider in providers)
        {
            try
            {
                var result = (OneOf<string, ErrorMessage>)method.Invoke(
                    null,
                    [FileSystem.Shared, installInfoFile, provider])!;

                if (result.TryPickT0(out var plaintext, out _)
                    && plaintext.Contains("installInfos", StringComparison.Ordinal))
                {
                    WriteJson(new BridgeResponse { Ok = true, Plaintext = plaintext });
                    return 0;
                }
            }
            catch
            {
                // try next GPU candidate
            }
        }

        WriteJson(new BridgeResponse { Ok = false, Error = "Unable to decrypt EA InstallInfo" });
        return 1;
    }

    private static List<string> GetVideoControllerDeviceIds()
    {
        try
        {
            using var searcher = new ManagementObjectSearcher("SELECT PNPDeviceId FROM Win32_VideoController");
            using var results = searcher.Get();
            return results
                .Cast<ManagementBaseObject>()
                .Select(o => o["PNPDeviceId"] as string)
                .Where(s => !string.IsNullOrWhiteSpace(s))
                .Cast<string>()
                .Distinct(StringComparer.OrdinalIgnoreCase)
                .ToList();
        }
        catch
        {
            return [];
        }
    }

    // Platform enum values must stay identical to OpenGameHUB.Domain.Enums.Platform
    private const int PlatformUnknown = 0;
    private const int PlatformSteam = 1;
    private const int PlatformEpic = 2;
    private const int PlatformGog = 3;
    private const int PlatformUbisoft = 4;
    private const int PlatformEa = 5;
    private const int PlatformBattleNet = 6;
    private const int PlatformRockstar = 7;
    private const int PlatformRiot = 8;
    private const int PlatformGamePass = 9;

    private static int MapPlatform(string launcherName) => launcherName.ToLowerInvariant() switch
    {
        "steam" => PlatformSteam,
        "epic games" or "epic" => PlatformEpic,
        "gog galaxy 2.0" or "gog galaxy" or "gog" => PlatformGog,
        "ubisoft connect" or "ubisoft" => PlatformUbisoft,
        "origin" or "ea app" or "ea" => PlatformEa,
        "battle.net" or "battlenet" => PlatformBattleNet,
        "rockstar" => PlatformRockstar,
        "riot games" or "riot" => PlatformRiot,
        _ => PlatformUnknown
    };

    private static string PlatformSlug(int platform) => platform switch
    {
        PlatformSteam => "steam",
        PlatformEpic => "epic",
        PlatformGog => "gog",
        PlatformUbisoft => "ubisoft",
        PlatformEa => "ea",
        PlatformBattleNet => "battlenet",
        PlatformRockstar => "rockstar",
        PlatformRiot => "riot",
        PlatformGamePass => "gamepass",
        _ => "unknown"
    };

    private sealed class OverrideGpuProvider(IHardwareInfoProvider inner, string gpuId) : IHardwareInfoProvider
    {
        public string GetVolumeSerialNumber() => inner.GetVolumeSerialNumber();
        public string GetBaseBoardManufacturer() => inner.GetBaseBoardManufacturer();
        public string GetBaseBoardSerialNumber() => inner.GetBaseBoardSerialNumber();
        public string GetBIOSManufacturer() => inner.GetBIOSManufacturer();
        public string GetBIOSSerialNumber() => inner.GetBIOSSerialNumber();
        public string GetVideoControllerDeviceId() => gpuId;
        public string GetProcessorManufacturer() => inner.GetProcessorManufacturer();
        public string GetProcessorId() => inner.GetProcessorId();
        public string GetProcessorName() => inner.GetProcessorName();
    }

    private sealed class BridgeResponse
    {
        public bool Ok { get; init; }
        public string? Error { get; init; }
        public List<GameDto>? Games { get; init; }
        public List<XboxGameDto>? XboxGames { get; init; }
        public string? Plaintext { get; init; }
    }

    private sealed class GameDto
    {
        public string Id { get; init; } = string.Empty;
        public int Platform { get; init; }
        public string PlatformGameId { get; init; } = string.Empty;
        public string Title { get; init; } = string.Empty;
        public bool IsInstalled { get; init; }
        public string? InstallPath { get; init; }
        public string LaunchKind { get; init; } = string.Empty;
        public string LaunchValue { get; init; } = string.Empty;
    }

    private sealed class XboxGameDto
    {
        public string Id { get; init; } = string.Empty;
        public string DisplayName { get; init; } = string.Empty;
        public string Path { get; init; } = string.Empty;
    }
}
