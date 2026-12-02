package handlers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	seaplanev1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1"
	"github.com/openshift-online/rosa-seaplane-api/seaplane-api/pkg/clients/seaplanedb"
)

func newImageMirrorTestHandler(t *testing.T, phase seaplanev1alpha1.ClusterPhase, mirrors ...seaplanev1alpha1.ImageMirror) (*ClusterHandler, client.Client) {
	t.Helper()
	scheme := newTestScheme()
	cr := testClusterCR("uuid-1", "cluster-1", testAccountID)
	cr.Status.Phase = phase
	cr.Spec.ImageMirrors = mirrors
	fc := newClusterTestClientBuilder(scheme).WithObjects(cr).Build()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewClusterHandler(seaplanedb.NewClientFrom(fc, logger), "", 0, clusterAuthorizer(t, lifecyclePermit), logger), fc
}

func imageMirrorRequest(method, clusterName, mirrorID, body string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "/api/v0/clusters/"+clusterName+"/image_mirrors", reader)
	req = req.WithContext(testContext(testAccountID))
	vars := map[string]string{"id": clusterName}
	if mirrorID != "" {
		vars["mirrorID"] = mirrorID
	}
	return mux.SetURLVars(req, vars)
}

func storedImageMirrors(t *testing.T, c client.Client) []seaplanev1alpha1.ImageMirror {
	t.Helper()
	var cr seaplanev1alpha1.Cluster
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "account-" + testAccountID, Name: "cluster-1"}, &cr); err != nil {
		t.Fatalf("get cluster: %v", err)
	}
	return cr.Spec.ImageMirrors
}

func TestImageMirrorHandlerLifecycle(t *testing.T) {
	handler, fc := newImageMirrorTestHandler(t, seaplanev1alpha1.ClusterPhaseReady)

	// Create
	w := httptest.NewRecorder()
	handler.CreateImageMirror(w, imageMirrorRequest(http.MethodPost, "cluster-1", "",
		`{"id":"corp-registry","type":"digest","source":"registry.example.com/team","mirrors":["mirror.corp.com/team"]}`))
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201; body=%s", w.Code, w.Body.String())
	}
	var created imageMirrorView
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.ID != "corp-registry" || created.Type != seaplanev1alpha1.ImageMirrorTypeDigest || created.CreationTimestamp == nil {
		t.Errorf("created = %#v", created)
	}
	if got := storedImageMirrors(t, fc); len(got) != 1 || got[0].Source != "registry.example.com/team" {
		t.Fatalf("stored mirrors = %#v", got)
	}

	// List
	w = httptest.NewRecorder()
	handler.ListImageMirrors(w, imageMirrorRequest(http.MethodGet, "cluster-1", "", ""))
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d; body=%s", w.Code, w.Body.String())
	}
	var list imageMirrorListView
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != "corp-registry" {
		t.Errorf("list = %#v", list)
	}

	// Patch mirrors (replace)
	w = httptest.NewRecorder()
	handler.UpdateImageMirror(w, imageMirrorRequest(http.MethodPatch, "cluster-1", "corp-registry",
		`{"mirrors":["new.corp.com/team","backup.corp.com/team"]}`))
	if w.Code != http.StatusOK {
		t.Fatalf("patch status = %d; body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	handler.GetImageMirror(w, imageMirrorRequest(http.MethodGet, "cluster-1", "corp-registry", ""))
	var got imageMirrorView
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if len(got.Mirrors) != 2 || got.Mirrors[0] != "new.corp.com/team" || got.LastUpdateTimestamp == nil {
		t.Errorf("patched mirror = %#v", got)
	}

	// Delete
	w = httptest.NewRecorder()
	handler.DeleteImageMirror(w, imageMirrorRequest(http.MethodDelete, "cluster-1", "corp-registry", ""))
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d; body=%s", w.Code, w.Body.String())
	}
	if got := storedImageMirrors(t, fc); len(got) != 0 {
		t.Fatalf("stored mirrors after delete = %#v", got)
	}
}

func TestImageMirrorHandlerCreateValidation(t *testing.T) {
	existing := seaplanev1alpha1.ImageMirror{
		ID:      "corp-registry",
		Type:    seaplanev1alpha1.ImageMirrorTypeDigest,
		Source:  "registry.example.com/team",
		Mirrors: []string{"mirror.corp.com/team"},
	}
	handler, _ := newImageMirrorTestHandler(t, seaplanev1alpha1.ClusterPhaseReady, existing)

	tests := []struct {
		name string
		body string
		want int
	}{
		{name: "default type", body: `{"id":"other","source":"registry.example.com/other","mirrors":["mirror.corp.com/other"]}`, want: http.StatusCreated},
		{name: "duplicate id", body: `{"id":"corp-registry","source":"registry.example.com/new","mirrors":["mirror.corp.com/new"]}`, want: http.StatusConflict},
		{name: "duplicate source", body: `{"id":"new-id","source":"registry.example.com/team","mirrors":["mirror.corp.com/new"]}`, want: http.StatusConflict},
		{name: "protected source", body: `{"id":"protected","source":"quay.io/app-sre/image","mirrors":["mirror.corp.com/image"]}`, want: http.StatusUnprocessableEntity},
		{name: "uppercase source", body: `{"id":"upper","source":"registry.example.com/Team","mirrors":["mirror.corp.com/team"]}`, want: http.StatusUnprocessableEntity},
		{name: "missing mirrors", body: `{"id":"empty","source":"registry.example.com/empty"}`, want: http.StatusUnprocessableEntity},
		{name: "bad type", body: `{"id":"bad-type","type":"tag","source":"registry.example.com/tag","mirrors":["mirror.corp.com/tag"]}`, want: http.StatusUnprocessableEntity},
		{name: "unknown field", body: `{"id":"unknown","source":"registry.example.com/unknown","mirrors":["mirror.corp.com/unknown"],"extra":true}`, want: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.CreateImageMirror(w, imageMirrorRequest(http.MethodPost, "cluster-1", "", tt.body))
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tt.want, w.Body.String())
			}
		})
	}
}

func TestImageMirrorHandlerRequiresReadyCluster(t *testing.T) {
	handler, _ := newImageMirrorTestHandler(t, seaplanev1alpha1.ClusterPhaseProvisioning)
	w := httptest.NewRecorder()
	handler.CreateImageMirror(w, imageMirrorRequest(http.MethodPost, "cluster-1", "",
		`{"id":"corp-registry","source":"registry.example.com/team","mirrors":["mirror.corp.com/team"]}`))
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", w.Code, w.Body.String())
	}
}

func TestImageMirrorHandlerPatchRejectsImmutableFields(t *testing.T) {
	existing := seaplanev1alpha1.ImageMirror{
		ID:      "corp-registry",
		Type:    seaplanev1alpha1.ImageMirrorTypeDigest,
		Source:  "registry.example.com/team",
		Mirrors: []string{"mirror.corp.com/team"},
		CreationTimestamp: func() *metav1.Time {
			now := metav1.Now()
			return &now
		}(),
	}
	handler, _ := newImageMirrorTestHandler(t, seaplanev1alpha1.ClusterPhaseReady, existing)
	for _, body := range []string{
		`{"id":"renamed","mirrors":["mirror.corp.com/team"]}`,
		`{"source":"registry.example.com/other","mirrors":["mirror.corp.com/team"]}`,
		`{"type":"tag","mirrors":["mirror.corp.com/team"]}`,
	} {
		w := httptest.NewRecorder()
		handler.UpdateImageMirror(w, imageMirrorRequest(http.MethodPatch, "cluster-1", "corp-registry", body))
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("body %s: status = %d, want 422; body=%s", body, w.Code, w.Body.String())
		}
	}
}
