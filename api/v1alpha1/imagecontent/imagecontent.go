package imagecontent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/distribution/reference"
	hypershiftv1beta1 "github.com/openshift/hypershift/api/hypershift/v1beta1"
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

// ValidateRepository validates a canonical registry/repository reference. It
// rejects URLs, credentials, tags, digests, wildcards, whitespace, uppercase
// characters, and familiar-name normalization.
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
	if strings.ContainsAny(value, "*?") {
		return "", fmt.Errorf("must not contain wildcards")
	}
	if strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return "", fmt.Errorf("must not contain whitespace")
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
		seenMirrors := make(map[string]int, len(entry.Mirrors))
		for j, mirror := range entry.Mirrors {
			mirror, err := ValidateRepository(mirror)
			if err != nil {
				return fmt.Errorf("entry %d mirror %d: %w", i, j, err)
			}
			if mirror == source {
				return fmt.Errorf("entry %d mirror %d: must differ from source %q", i, j, source)
			}
			if previous, exists := seenMirrors[mirror]; exists {
				return fmt.Errorf("entry %d mirror %d %q duplicates mirror %d", i, j, mirror, previous)
			}
			seenMirrors[mirror] = j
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
