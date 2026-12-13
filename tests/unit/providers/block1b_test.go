package providers_test

import (
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/providers/ea"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
)

func TestEaParseInstallInfoAndLogs(t *testing.T) {
	jsonPayload := `{
		"installInfos": [
			{"softwareId": "Origin.OFR.50.0001234", "baseSlug": "mass-effect-legendary-edition", "installedStatus": "NotInstalled"},
			{"softwareId": "Origin.OFR.50.0009999", "baseSlug": "sims-4-stuff-pack", "installedStatus": "NotInstalled"},
			{"softwareId": "Origin.OFR.50.0001111", "baseSlug": "dead-space", "installedStatus": "Installed"}
		]
	}`

	entries := ea.ParseInstallInfoJSON(jsonPayload)
	if len(entries) != 1 || entries[0].BaseSlug != "mass-effect-legendary-edition" {
		t.Fatalf("expected 1 non-DLC NotInstalled EA entry, got %+v", entries)
	}
	if entries[0].Title != "Mass Effect Legendary Edition" {
		t.Errorf("unexpected EA title: %q", entries[0].Title)
	}

	logContent := `
[2026-04-01T10:00:00.000Z] IS update: set installInfo for softwareId=[Origin.OFR.50.0001] baseSlug=[it-takes-two] installedStatus=[NotInstalled]
[2026-04-02T10:00:00.000Z] IS update: set installInfo for softwareId=[Origin.OFR.50.0002] baseSlug=[star-wars-jedi-survivor] installedStatus=[NotInstalled]
[2026-04-03T10:00:00.000Z] IS update: set installInfo for softwareId=[Origin.OFR.50.0001] baseSlug=[it-takes-two] installedStatus=[Installed]
`
	logEntries := ea.ParseLogContent(logContent)
	if len(logEntries) != 1 || logEntries[0].BaseSlug != "star-wars-jedi-survivor" {
		t.Fatalf("expected only star-wars-jedi-survivor (it-takes-two became Installed), got %+v", logEntries)
	}

	xmlData := []byte(`<DiPManifest><gameTitles><gameTitle locale="en_US">Dead Space</gameTitle></gameTitles><contentIDs><contentID>197732</contentID></contentIDs></DiPManifest>`)
	title, cid := ea.ParseInstallerDataXML(xmlData)
	if title != "Dead Space" || cid != "197732" {
		t.Errorf("unexpected installerdata.xml parse: title=%q cid=%q", title, cid)
	}
}

func TestSteamLocalVDFParsers(t *testing.T) {
	loginVDF := `"users"
{
	"76561198000000001"
	{
		"AccountName"		"olduser"
		"PersonaName"		"Old"
		"MostRecent"		"0"
		"Timestamp"		"1700000000"
	}
	"76561198000000002"
	{
		"AccountName"		"activeuser"
		"PersonaName"		"Active"
		"MostRecent"		"1"
		"Timestamp"		"1710000000"
	}
}`
	acc := steam.ParseLoginUsersVDF(loginVDF)
	if acc == nil || acc.SteamID64 != "76561198000000002" || acc.AccountName != "activeuser" {
		t.Fatalf("unexpected active steam account: %+v", acc)
	}

	localCfg := `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"apps"
				{
					"620"
					{
						"LastPlayed"		"1700000000"
						"Playtime"		"420"
					}
					"753"
					{
						"Playtime"		"5"
					}
				}
			}
		}
	}
}`
	apps := steam.ParseLocalConfigApps(localCfg)
	if len(apps) != 1 || apps[0].AppID != 620 || apps[0].PlaytimeMinutes != 420 || apps[0].LastPlayed == nil {
		t.Fatalf("unexpected localconfig apps: %+v", apps)
	}
}
