package imagecontent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/distribution/reference"
	hypershiftv1beta1 "github.com/openshift/hypershift/api/hypershift/v1beta1"
	k8svalidation "k8s.io/apimachinery/pkg/util/validation"
)

const (
	MaxEntries             = 255
	MaxMirrorsPerSource    = 255
	MaxRepositoryNameChars = 255
)

// ProtectedRepositoryPrefixes are service namespaces that customer IDMS
// entries must not reference directly. Matching is exact or by path prefix,
// never by substring.
var ProtectedRepositoryPrefixes = []string{
	"quay.io/openshift-release-dev/ocp-v4.0-art-dev",
	"quay.io/openshift-release-dev/ocp-release",
	"quay.io/app-sre",
	"registry.redhat.io",
	"registry.access.redhat.com",
}

// pathSegmentRE matches one lowercase repository path segment.
var pathSegmentRE = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)

// ValidateRepository validates a canonical registry/repository reference. It
// rejects URLs, credentials, tags, digests, whitespace, uppercase characters,
// and familiar-name normalization. A wildcard is permitted only as the leading
// label of the host ("*.example.com[/path]"), matching the image mirror
// patterns supported by ImageDigestMirrorSet.
func ValidateRepository(value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("must not be empty")
	}
	if len(value) > MaxRepositoryNameChars {
		return "", fmt.Errorf("must not exceed %d characters", MaxRepositoryNameChars)
	}
	if strings.ToLower(value) != value {
		return "", fmt.Errorf("must contain only lowercase characters")
	}
	if strings.Contains(value, "://") {
		return "", fmt.Errorf("must be a registry/repository reference, not a URL")
	}
	if strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return "", fmt.Errorf("must not contain whitespace")
	}
	if strings.Contains(value, "*") {
		return validateWildcardRepository(value)
	}
	if strings.ContainsAny(value, "?") {
		return "", fmt.Errorf("must not contain wildcards")
	}

	named, err := reference.ParseNormalizedNamed(value)
	if err != nil {
		return "", fmt.Errorf("must be a registry/repository reference: %w", err)
	}
	switch named.(type) {
	case reference.Tagged:
		return "", fmt.Errorf("must not include a tag")
	case reference.Digested:
		return "", fmt.Errorf("must not include a digest")
	}
	if named.Name() != value {
		return "", fmt.Errorf("must be a canonical registry/repository reference")
	}
	return named.Name(), nil
}

// validateWildcardRepository validates the "[*.]host[/path...]" form. The
// wildcard is only valid as the first host label, and the remaining host,
// optional port, and repository path must still be valid.
func validateWildcardRepository(value string) (string, error) {
	host, path, hasPath := strings.Cut(value, "/")
	if !strings.HasPrefix(host, "*.") {
		return "", fmt.Errorf("wildcard is only allowed as a leading \"*.\" host label")
	}
	hostname, port := host, ""
	if idx := strings.LastIndex(host, ":"); idx >= 0 {
		hostname, port = host[:idx], host[idx+1:]
		if port == "" {
			return "", fmt.Errorf("must be a registry/repository reference: invalid port")
		}
	}
	base := strings.TrimPrefix(hostname, "*.")
	if base == "" {
		return "", fmt.Errorf("wildcard host must include a domain")
	}
	if errs := k8svalidation.IsDNS1123Subdomain(base); len(errs) > 0 {
		return "", fmt.Errorf("wildcard host %q is not a valid DNS-1123 subdomain: %s", base, strings.Join(errs, ", "))
	}
	if port != "" {
		parsed, err := strconv.Atoi(port)
		if err != nil || parsed < 1 || parsed > 65535 {
			return "", fmt.Errorf("must be a registry/repository reference: invalid port %q", port)
		}
	}
	if hasPath {
		if path == "" {
			return "", fmt.Errorf("must be a registry/repository reference: empty path")
		}
		for _, segment := range strings.Split(path, "/") {
			if !pathSegmentRE.MatchString(segment) {
				return "", fmt.Errorf("must be a registry/repository reference: invalid path segment %q", segment)
			}
		}
	}
	return value, nil
}

// MatchedProtectedPrefix returns the protected namespace matched by value.
func MatchedProtectedPrefix(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSuffix(value, "/"))
	for _, prefix := range ProtectedRepositoryPrefixes {
		if value == prefix || strings.HasPrefix(value, prefix+"/") {
			return prefix, true
		}
	}
	return "", false
}

// Validate validates a service-owned image content source list.
func Validate(sources []hypershiftv1beta1.ImageContentSource) error {
	if len(sources) > MaxEntries {
		return fmt.Errorf("must not exceed %d entries", MaxEntries)
	}

	seenSources := make(map[string]int, len(sources))
	for i, entry := range sources {
		source, err := ValidateRepository(entry.Source)
		if err != nil {
			return fmt.Errorf("entry %d source: %w", i, err)
		}
		if previous, exists := seenSources[source]; exists {
			return fmt.Errorf("entry %d source %q duplicates entry %d", i, source, previous)
		}
		seenSources[source] = i

		if len(entry.Mirrors) == 0 {
			return fmt.Errorf("entry %d mirrors: must contain at least one mirror", i)
		}
		if len(entry.Mirrors) > MaxMirrorsPerSource {
			return fmt.Errorf("entry %d mirrors: must not exceed %d entries", i, MaxMirrorsPerSource)
		}
		for j, mirror := range entry.Mirrors {
			mirror, err := ValidateRepository(mirror)
			if err != nil {
				return fmt.Errorf("entry %d mirror %d: %w", i, j, err)
			}
			if mirror == source {
				return fmt.Errorf("entry %d mirror %d: must differ from source %q", i, j, source)
			}
		}
	}
	return nil
}

// ParseJSON parses and validates a JSON-encoded service-owned mirror list.
func ParseJSON(data []byte) ([]hypershiftv1beta1.ImageContentSource, error) {
	var sources []hypershiftv1beta1.ImageContentSource
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sources); err != nil {
		return nil, fmt.Errorf("decode image content sources: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("decode image content sources: unexpected trailing JSON value")
		}
		return nil, fmt.Errorf("decode image content sources: %w", err)
	}
	if err := Validate(sources); err != nil {
		return nil, err
	}
	return sources, nil
}
