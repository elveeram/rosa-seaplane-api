package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// ImageMirrorTypeDigest is the only supported image mirror type.
const ImageMirrorTypeDigest = "digest"

// ImageMirror is a customer-configured Day 2 image mirror entry. It is stored
// as service-set state on the Cluster and merged into the rendered
// HostedCluster.spec.imageContentSources by the operator.
type ImageMirror struct {
	// ID is the customer-provided unique identifier for this mirror.
	// +kubebuilder:validation:MaxLength=63
	// +required
	ID string `json:"id"`

	// Type specifies the mirror type; only "digest" is supported.
	// +kubebuilder:validation:Enum=digest
	// +kubebuilder:default="digest"
	// +optional
	Type string `json:"type,omitempty"`

	// Source is the registry repository that is mirrored.
	// +kubebuilder:validation:MaxLength=255
	// +required
	Source string `json:"source"`

	// Mirrors are the registry repositories that serve the source.
	// +kubebuilder:validation:MaxItems=255
	// +required
	Mirrors []string `json:"mirrors"`

	// CreationTimestamp is when the mirror entry was created.
	// +optional
	CreationTimestamp *metav1.Time `json:"creationTimestamp,omitempty"`

	// LastUpdateTimestamp is when the mirror entry was last updated.
	// +optional
	LastUpdateTimestamp *metav1.Time `json:"lastUpdateTimestamp,omitempty"`
}
