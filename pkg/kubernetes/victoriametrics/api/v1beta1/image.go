package v1beta1

import (
	"fmt"
	"regexp"
	"strings"
)

// IsProvided reports whether the spec accepts the enterprise terms or carries a
// licence key: the operator's License.IsProvided at v0.76.0, which decides
// whether it appends the enterprise suffix to the tag it derives.
func (l *License) IsProvided() bool {
	if l == nil {
		return false
	}
	return l.AcceptEULA || l.Key != nil || l.KeyRef != nil
}

// EnterpriseTag is the tag the operator writes for a version it derives
// (componentVersion, or its own default) when a licence is provided: the
// operator's addEntSuffixToTag (internal/controller/operator/factory/build/
// defaults.go, v0.76.0). It changes a vX.Y.Z tag with no suffix, or with the
// suffix -cluster, and leaves every other tag as it is.
func EnterpriseTag(versionTag string) string {
	if !strings.HasPrefix(versionTag, "v") || strings.Count(versionTag, ".") != 2 {
		return versionTag
	}
	if strings.Contains(versionTag, "@") {
		return versionTag
	}
	if idx := strings.Index(versionTag, "-"); idx > 0 {
		if versionTag[idx:] == "-cluster" {
			versionTag = versionTag[:idx] + "-enterprise-cluster"
		}
		return versionTag
	}
	return versionTag + "-enterprise"
}

// imageDigestTagRegexp matches a tag that is a digest (`sha256:<hex>`): the
// operator writes such a tag after an `@`, not a `:` (operator/v1beta1
// vmextra_types.go in v0.76.0).
var imageDigestTagRegexp = regexp.MustCompile(`^[a-zA-Z0-9-_+.]+:[a-fA-F0-9]{32,}$`)

// Reference is the image the operator starts from the object: repository@tag
// for a digest, repository:tag otherwise. It is the operator's Image.Reference
// at v0.76.0, copied because the registry and image-level checks must read the
// string the kubelet will pull.
func (i Image) Reference() string {
	if imageDigestTagRegexp.MatchString(i.Tag) {
		return fmt.Sprintf("%s@%s", i.Repository, i.Tag)
	}
	return fmt.Sprintf("%s:%s", i.Repository, i.Tag)
}
