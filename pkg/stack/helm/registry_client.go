package helm

import (
	"net/http"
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
		BlockedRealmPrefixes: append(auth.DefaultBlockedRealmPrefixes(), auth.PrivateRealmPrefixes()...),
	}
	authorizer.SetUserAgent("Helm/" + strings.TrimPrefix(common.DefaultCapabilities.HelmVersion.Version, "v"))
	return newRegistryClient(append(opts, registry.ClientOptAuthorizer(authorizer))...)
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
