package controller

import (
	"context"
	"testing"

	baremetalv1 "github.com/openstack-k8s-operators/openstack-baremetal-operator/api/v1beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestGetLocalImageURLEmptyFilename(t *testing.T) {
	instance := &baremetalv1.OpenStackProvisionServer{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "edpm-compute-baremetalset-provisionserver",
			Namespace: "openstack",
		},
		Spec: baremetalv1.OpenStackProvisionServerSpec{
			Port: 6190,
		},
	}

	r := &OpenStackProvisionServerReconciler{}

	url, err := r.getLocalImageURL(context.Background(), nil, instance, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if url != "" {
		t.Fatalf("expected an empty URL for an empty file name, got %q", url)
	}
}
