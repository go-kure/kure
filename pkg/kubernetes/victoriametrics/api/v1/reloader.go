package v1

// HasConfigReloader reports whether the operator starts a config-reloader
// container for the VMEstimator: at v0.76.0 it always does. It creates the
// storage section where it is unset (factory/build/defaults.go:838-840), it
// applies that default before it builds anything
// (internal/controller/operator/vmestimator_controller.go:92 and :95), and the
// storage pod template always carries a reloader
// (factory/vmestimator/storage.go:278-284). The select pods have none.
func (s *VMEstimatorSpec) HasConfigReloader() bool {
	return true
}
