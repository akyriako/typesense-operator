package controller

import (
	"errors"
	"testing"

	tsv1alpha1 "github.com/akyriako/typesense-operator/api/v1alpha1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
	gatewayv1beta1 "sigs.k8s.io/gateway-api/apis/v1beta1"
)

func newHTTPRouteReconciler(t *testing.T, watchNamespaces []string, objs ...client.Object) *TypesenseClusterReconciler {
	t.Helper()

	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{tsv1alpha1.AddToScheme, gatewayv1.Install, gatewayv1beta1.Install} {
		if err := add(scheme); err != nil {
			t.Fatalf("failed to register scheme: %v", err)
		}
	}

	return &TypesenseClusterReconciler{
		Client:          fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build(),
		Scheme:          scheme,
		WatchNamespaces: watchNamespaces,
	}
}

func TestDeleteOrphanedReferenceGrants(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		watchNamespaces []string
		routeNamespace  string
		wantDeleted     bool
	}{
		{name: "all namespaces deletes an orphan", routeNamespace: "team-a", wantDeleted: true},
		{name: "watched route namespace deletes an orphan", watchNamespaces: []string{"gateways", "team-a"}, routeNamespace: "team-a", wantDeleted: true},
		// The owning cluster is invisible here, so the grant only looks orphaned.
		{name: "unwatched route namespace keeps the grant", watchNamespaces: []string{"gateways", "team-a"}, routeNamespace: "team-b", wantDeleted: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			grant := &gatewayv1beta1.ReferenceGrant{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "grant",
					Namespace: "gateways",
					Labels:    map[string]string{"app": "gone-sts", "app.kubernetes.io/managed-by": "typesense-operator"},
				},
				Spec: gatewayv1beta1.ReferenceGrantSpec{
					From: []gatewayv1beta1.ReferenceGrantFrom{{
						Group:     gatewayv1beta1.GroupName,
						Kind:      "HTTPRoute",
						Namespace: gatewayv1beta1.Namespace(tc.routeNamespace),
					}},
				},
			}
			r := newHTTPRouteReconciler(t, tc.watchNamespaces, grant)

			if err := r.deleteOrphanedReferenceGrants(t.Context()); err != nil {
				t.Fatalf("deleteOrphanedReferenceGrants() returned unexpected error: %v", err)
			}

			err := r.Get(t.Context(), client.ObjectKeyFromObject(grant), &gatewayv1beta1.ReferenceGrant{})
			if client.IgnoreNotFound(err) != nil {
				t.Fatalf("failed to get reference grant: %v", err)
			}
			if deleted := apierrors.IsNotFound(err); deleted != tc.wantDeleted {
				t.Errorf("deleteOrphanedReferenceGrants() deleted grant = %t, want %t", deleted, tc.wantDeleted)
			}
		})
	}
}

func TestUpdateReferenceGrant(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		watchNamespaces []string
		referenceGrant  bool
		wantGrants      int
		wantErr         error
	}{
		{name: "all namespaces creates the grant", referenceGrant: true, wantGrants: 1},
		{name: "watched gateway namespace creates the grant", watchNamespaces: []string{"gateways", "team-a"}, referenceGrant: true, wantGrants: 1},
		{name: "unwatched gateway namespace rejects a grant", watchNamespaces: []string{"team-a"}, referenceGrant: true, wantErr: errNamespaceNotWatched},
		{name: "unwatched gateway namespace without a grant is allowed", watchNamespaces: []string{"team-a"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newHTTPRouteReconciler(t, tc.watchNamespaces)
			ts := &tsv1alpha1.TypesenseCluster{ObjectMeta: metav1.ObjectMeta{Name: "search", Namespace: "team-a"}}
			spec := tsv1alpha1.HttpRouteSpec{
				Name:           "public",
				ParentRef:      tsv1alpha1.GatewayParentRef{Name: "gw", Namespace: ptr.To(gatewayv1.Namespace("gateways"))},
				ReferenceGrant: ptr.To(tc.referenceGrant),
			}

			err := r.updateReferenceGrant(t.Context(), spec, ts)

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("updateReferenceGrant() error = %v, want %v", err, tc.wantErr)
			}
			// A new route creates its grant directly, without going through the update path.
			if tc.wantErr != nil {
				if _, err := r.createReferenceGrant(t.Context(), spec, ts); !errors.Is(err, tc.wantErr) {
					t.Errorf("createReferenceGrant() error = %v, want %v", err, tc.wantErr)
				}
			}
			var grants gatewayv1beta1.ReferenceGrantList
			if err := r.List(t.Context(), &grants); err != nil {
				t.Fatalf("failed to list reference grants: %v", err)
			}
			if len(grants.Items) != tc.wantGrants {
				t.Errorf("updateReferenceGrant() left %d grants, want %d", len(grants.Items), tc.wantGrants)
			}
		})
	}
}
