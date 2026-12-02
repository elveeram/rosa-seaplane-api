package render

import (
	"fmt"
	"slices"

	hypershiftv1beta1 "github.com/openshift/hypershift/api/hypershift/v1beta1"

	"github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/imagecontent"
)

func mergeImageContentSources(service, customer []hypershiftv1beta1.ImageContentSource) ([]hypershiftv1beta1.ImageContentSource, error) {
	if err := imagecontent.Validate(service); err != nil {
		return nil, fmt.Errorf("invalid service-owned image content sources: %w", err)
	}
	if err := imagecontent.Validate(customer); err != nil {
		return nil, fmt.Errorf("invalid customer image content sources: %w", err)
	}

	for i, entry := range customer {
		if prefix, protected := imagecontent.MatchedProtectedPrefix(entry.Source); protected {
			return nil, fmt.Errorf("customer image content source %d uses protected registry namespace %q", i, prefix)
		}
		for j, mirror := range entry.Mirrors {
			if prefix, protected := imagecontent.MatchedProtectedPrefix(mirror); protected {
				return nil, fmt.Errorf("customer image content source %d mirror %d uses protected registry namespace %q", i, j, prefix)
			}
		}
	}

	serviceSources := make(map[string]struct{}, len(service))
	for _, entry := range service {
		serviceSources[entry.Source] = struct{}{}
	}
	for i, entry := range customer {
		if _, exists := serviceSources[entry.Source]; exists {
			return nil, fmt.Errorf("customer image content source %d %q conflicts with a service-owned source", i, entry.Source)
		}
	}

	if len(service) == 0 {
		return cloneImageContentSources(customer), nil
	}

	merged := make([]hypershiftv1beta1.ImageContentSource, 0, len(service)+len(customer))
	merged = append(merged, cloneImageContentSources(service)...)
	merged = append(merged, cloneImageContentSources(customer)...)
	if len(merged) > imagecontent.MaxEntries {
		return nil, fmt.Errorf("effective image content source list has %d entries; maximum is %d", len(merged), imagecontent.MaxEntries)
	}
	slices.SortStableFunc(merged, func(left, right hypershiftv1beta1.ImageContentSource) int {
		switch {
		case left.Source < right.Source:
			return -1
		case left.Source > right.Source:
			return 1
		default:
			return 0
		}
	})
	return merged, nil
}

func cloneImageContentSources(sources []hypershiftv1beta1.ImageContentSource) []hypershiftv1beta1.ImageContentSource {
	if sources == nil {
		return nil
	}
	cloned := make([]hypershiftv1beta1.ImageContentSource, len(sources))
	for i := range sources {
		cloned[i] = *sources[i].DeepCopy()
	}
	return cloned
}
