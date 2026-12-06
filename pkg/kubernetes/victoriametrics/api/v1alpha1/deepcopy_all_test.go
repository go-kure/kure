package v1alpha1

import (
	"testing"

	"github.com/go-kure/kure/internal/typecopytest"
)

// copiedTypes lists every type deepcopy.go gives a DeepCopy.
var copiedTypes = []any{
	&DistributedAuth{}, &VLDistributed{}, &VLDistributedSpec{}, &VLDistributedZone{}, &VLDistributedZoneAgent{},
	&VLDistributedZoneAgentSpec{}, &VLDistributedZoneCluster{}, &VLDistributedZoneCommon{},
	&VLDistributedZoneRemoteWriteSpec{}, &VLDistributedZoneSingle{}, &VMDistributed{}, &VMDistributedSpec{},
	&VMDistributedZone{}, &VMDistributedZoneAgent{}, &VMDistributedZoneAgentSpec{}, &VMDistributedZoneCluster{},
	&VMDistributedZoneCommon{}, &VMDistributedZoneRemoteWriteSpec{}, &VMDistributedZoneSingle{},
}

// TestDeepCopyListIsComplete: a type deepcopy.go copies that the list above
// does not name would go untested.
func TestDeepCopyListIsComplete(t *testing.T) {
	typecopytest.CheckDeepCopyListIsComplete(t, copiedTypes)
}

// TestDeepCopyEveryType: with every field set, each copy equals its source and
// shares no memory with it.
func TestDeepCopyEveryType(t *testing.T) { typecopytest.CheckDeepCopyEveryType(t, copiedTypes) }
