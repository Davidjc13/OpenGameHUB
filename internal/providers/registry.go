package providers

import (
	"net/http"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/battlenet"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/ea"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/epic"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/gog"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/riot"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/rockstar"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/ubisoft"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/xbox"
)

// defaultTransportCloser closes idle connections on http.DefaultTransport after sync.
type defaultTransportCloser struct{}

func (defaultTransportCloser) CloseIdleConnections() {
	if tr, ok := http.DefaultTransport.(*http.Transport); ok {
		tr.CloseIdleConnections()
	}
}

var _ application.IdleConnectionCloser = defaultTransportCloser{}

// Registry wires all 9 storefront providers (installed scanners, cloud providers,
// post-scan enrichers, launch target resolvers, platform cover sources, account gateways,
// and idle HTTP connection closers) for the Composition Root.
type Registry struct {
	EpicCloud *epic.CloudClient
	XboxCloud *xbox.CloudClient

	XboxGateway      application.XboxAccountGateway
	EpicGateway      application.EpicAccountGateway
	SteamGateway     application.SteamAccountGateway
	BattleNetGateway application.BattleNetAccountGateway

	scanners        []application.InstalledScanner
	cloudProviders  []application.CloudLibraryProvider
	enrichers       []application.PostScanEnricher
	launchResolvers []application.LaunchTargetResolver
	coverSources    []application.CoverSource
	idleClosers     []application.IdleConnectionCloser
}

// NewDefaultRegistry constructs the production Registry with all 9 storefronts wired.
func NewDefaultRegistry() *Registry {
	return NewRegistry(epic.NewCloudClient(), xbox.NewCloudClient())
}

// NewRegistry constructs a Registry backed by the supplied Epic and Xbox cloud clients.
func NewRegistry(epicCloud *epic.CloudClient, xboxCloud *xbox.CloudClient) *Registry {
	if epicCloud == nil {
		epicCloud = epic.NewCloudClient()
	}
	if xboxCloud == nil {
		xboxCloud = xbox.NewCloudClient()
	}

	steamCloud := steam.NewCloudProvider()
	steamStoreCover := NewSteamStoreAPICoverSource(nil)

	return &Registry{
		EpicCloud: epicCloud,
		XboxCloud: xboxCloud,

		XboxGateway:      xbox.NewAccountGateway(xboxCloud),
		EpicGateway:      epic.NewAccountGateway(epicCloud),
		SteamGateway:     steam.NewAccountGateway(),
		BattleNetGateway: battlenet.NewAccountGateway(),

		scanners: []application.InstalledScanner{
			steam.NewInstalledScanner(),
			epic.NewInstalledScanner(),
			ea.NewInstalledScanner(),
			battlenet.NewInstalledScanner(),
			ubisoft.NewInstalledScanner(),
			riot.NewInstalledScanner(),
			rockstar.NewInstalledScanner(),
			xbox.NewInstalledScanner(),
			gog.NewInstalledScanner(),
		},
		cloudProviders: []application.CloudLibraryProvider{
			steamCloud,
			epic.NewCloudProvider(epicCloud),
			gog.NewCloudProvider(),
			ubisoft.NewCloudProvider(),
			ea.NewCloudProvider(),
			riot.NewCloudProvider(),
			rockstar.NewCloudProvider(),
			battlenet.NewCloudProvider(),
			xbox.NewCloudProvider(xboxCloud),
		},
		enrichers: []application.PostScanEnricher{
			steam.NewEnricher(steamCloud),
			ubisoft.NewCoverEnricher(),
			riot.NewCoverEnricher(),
			rockstar.NewCoverEnricher(),
			battlenet.NewCoverEnricher(),
		},
		launchResolvers: []application.LaunchTargetResolver{
			xbox.NewLaunchTargetResolver(xboxCloud),
		},
		coverSources: []application.CoverSource{
			NewSteamLocalCoverSource(),
			NewCatalogURLCoverSource(),
			NewSteamCDNCoverSource(),
			NewBattleNetCoverSource(),
			NewRiotCoverSource(),
			NewRockstarCoverSource(),
			steamStoreCover,
		},
		idleClosers: []application.IdleConnectionCloser{
			epicCloud,
			xboxCloud,
			steamStoreCover,
			defaultTransportCloser{},
		},
	}
}

func (r *Registry) InstalledScanners() []application.InstalledScanner {
	if r == nil {
		return nil
	}
	return append([]application.InstalledScanner(nil), r.scanners...)
}

func (r *Registry) CloudProviders() []application.CloudLibraryProvider {
	if r == nil {
		return nil
	}
	return append([]application.CloudLibraryProvider(nil), r.cloudProviders...)
}

func (r *Registry) Enrichers() []application.PostScanEnricher {
	if r == nil {
		return nil
	}
	return append([]application.PostScanEnricher(nil), r.enrichers...)
}

func (r *Registry) LaunchResolvers() []application.LaunchTargetResolver {
	if r == nil {
		return nil
	}
	return append([]application.LaunchTargetResolver(nil), r.launchResolvers...)
}

func (r *Registry) CoverSources() []application.CoverSource {
	if r == nil {
		return nil
	}
	return append([]application.CoverSource(nil), r.coverSources...)
}

func (r *Registry) IdleClosers() []application.IdleConnectionCloser {
	if r == nil {
		return nil
	}
	return append([]application.IdleConnectionCloser(nil), r.idleClosers...)
}
