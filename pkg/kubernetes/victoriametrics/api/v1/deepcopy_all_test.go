package v1

import (
	"testing"

	"github.com/go-kure/kure/internal/typecopytest"
)

// copiedTypes lists every type deepcopy.go gives a DeepCopy.
var copiedTypes = []any{
	&OAuth2{}, &OTLPGRPCSpec{}, &SyslogServerSpec{}, &SyslogTCPListener{}, &SyslogUDPListener{}, &TLSConfig{},
	&TLSServerConfig{}, &VLAgent{}, &VLAgentK8sCollector{}, &VLAgentRemoteWriteSettings{},
	&VLAgentRemoteWriteSpec{}, &VLAgentSpec{}, &VLCluster{}, &VLClusterSpec{}, &VLInsert{}, &VLSelect{},
	&VLSingle{}, &VLSingleSpec{}, &VLStorage{}, &VLStorageNode{}, &VMAnomaly{}, &VMAnomalyHTTPClientSpec{},
	&VMAnomalyMonitoringPullSpec{}, &VMAnomalyMonitoringPushSpec{}, &VMAnomalyMonitoringSpec{},
	&VMAnomalyReadersSpec{}, &VMAnomalyServerSpec{}, &VMAnomalySpec{}, &VMAnomalyVMWriterMetricFormatSpec{},
	&VMAnomalyWritersSpec{}, &VMEstimator{}, &VMEstimatorSelect{}, &VMEstimatorSpec{}, &VMEstimatorStorage{},
	&VMEstimatorStream{}, &VTAgent{}, &VTAgentRemoteWriteSettings{},
	&VTAgentRemoteWriteSpec{}, &VTAgentSpec{}, &VTCluster{}, &VTClusterSpec{}, &VTInsert{}, &VTSelect{},
	&VTSingle{}, &VTSingleSpec{}, &VTStorage{}, &VTStorageNode{},
}

// TestDeepCopyListIsComplete: a type deepcopy.go copies that the list above
// does not name would go untested.
func TestDeepCopyListIsComplete(t *testing.T) {
	typecopytest.CheckDeepCopyListIsComplete(t, copiedTypes)
}

// TestDeepCopyEveryType: with every field set, each copy equals its source and
// shares no memory with it.
func TestDeepCopyEveryType(t *testing.T) { typecopytest.CheckDeepCopyEveryType(t, copiedTypes) }
