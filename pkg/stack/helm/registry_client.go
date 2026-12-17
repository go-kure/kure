package helm

import (
	"net/http"
	"net/netip"
	"strings"

	"helm.sh/helm/v4/pkg/chart/common"
	"helm.sh/helm/v4/pkg/helmpath"
	"helm.sh/helm/v4/pkg/registry"
	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/credentials"

	"github.com/go-kure/kure/pkg/errors"
)

// pullClient returns the registry client a chart is pulled with. hc is the HTTP
// client of every request it sends; nil is Helm's own default.
//
// Its authorizer is the one registry.NewClient builds, with one difference: it
// refuses a token realm on a private or shared address, which oras-go allows by
// default since v2.7.0. registry.NewClient has no option for that list, so kure
// builds the authorizer itself until it has one (helm/helm#33114).
func pullClient(hc *http.Client) (*registry.Client, error) {
	var opts []registry.ClientOption
	if hc == nil {
		hc = &http.Client{Transport: registry.NewTransport(false)}
	} else {
		opts = append(opts, registry.ClientOptHTTPClient(hc))
	}
	store, err := credentialStore()
	if err != nil {
		return nil, err
	}
	authorizer := auth.Client{
		Client:               hc,
		Credential:           credentials.Credential(store),
		BlockedRealmPrefixes: blockedRealmPrefixes(),
	}
	authorizer.SetUserAgent(helmUserAgent)
	return newRegistryClient(append(opts, registry.ClientOptAuthorizer(authorizer))...)
}

// helmUserAgent is the user agent of a registry.NewClient client. Helm builds it
// from a version it does not export; the same version is read here from the
// capabilities a chart's templates see, at start-up, before an application can
// have changed them.
var helmUserAgent = "Helm/" + strings.TrimPrefix(common.DefaultCapabilities.HelmVersion.Version, "v")

// blockedRealmPrefixes are the addresses a token realm is refused on: oras-go's
// default and private lists, and link-local multicast under every flag value
// (ff02::/16 to fff2::/16), of which oras-go lists the first alone.
func blockedRealmPrefixes() []netip.Prefix {
	prefixes := append(auth.DefaultBlockedRealmPrefixes(), auth.PrivateRealmPrefixes()...)
	for flags := range byte(16) {
		group := netip.AddrFrom16([16]byte{0xff, flags<<4 | 0x02})
		prefixes = append(prefixes, netip.PrefixFrom(group, 16))
	}
	return prefixes
}

// credentialStore is the store registry.NewClient reads credentials from:
// Helm's registry config, and Docker's for a host Helm's has none for. Helm
// goes on without Docker's when it cannot be opened, and so does this.
func credentialStore() (credentials.Store, error) {
	options := credentials.StoreOptions{AllowPlaintextPut: true, DetectDefaultNativeStore: true}
	store, err := credentials.NewStore(helmpath.ConfigPath(registry.CredentialsFileBasename), options)
	if err != nil {
		return nil, errors.Wrap(err, "open Helm's registry config")
	}
	if docker, dockerErr := credentials.NewStoreFromDocker(options); dockerErr == nil {
		return credentials.NewStoreWithFallbacks(store, docker), nil
	}
	return store, nil
}
