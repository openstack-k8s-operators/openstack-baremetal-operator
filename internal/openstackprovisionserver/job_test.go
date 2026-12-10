package openstackprovisionserver

import (
	"testing"

	"github.com/openstack-k8s-operators/lib-common/modules/common/util"
	baremetalv1 "github.com/openstack-k8s-operators/openstack-baremetal-operator/api/v1beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func provisionServerForOSImage(osImage string) *baremetalv1.OpenStackProvisionServer {
	osImageDir := "/usr/local/apache2/htdocs"

	return &baremetalv1.OpenStackProvisionServer{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "edpm-compute-baremetalset-provisionserver",
			Namespace: "openstack",
		},
		Spec: baremetalv1.OpenStackProvisionServerSpec{
			OSImage:             osImage,
			OSImageDir:          &osImageDir,
			OSContainerImageURL: "quay.io/podified-antelope-centos9/edpm-hardened-uefi:current-podified",
			AgentImageURL:       "quay.io/openstack-k8s-operators/openstack-baremetal-operator-agent:latest",
		},
	}
}

func checksumJobHash(t *testing.T, instance *baremetalv1.OpenStackProvisionServer) string {
	t.Helper()

	job := ChecksumJob(instance, map[string]string{}, map[string]string{})

	hash, err := util.ObjectHash(job.Spec.Template.Spec)
	if err != nil {
		t.Fatalf("unexpected error hashing job template: %v", err)
	}

	return hash
}

func TestChecksumJobHashTracksOSImage(t *testing.T) {
	sameHash := checksumJobHash(t, provisionServerForOSImage("edpm-hardened-uefi.qcow2"))
	if sameHash != checksumJobHash(t, provisionServerForOSImage("edpm-hardened-uefi.qcow2")) {
		t.Fatal("hash is not stable for identical input")
	}

	differentHash := checksumJobHash(t, provisionServerForOSImage("other-image.qcow2"))
	if sameHash == differentHash {
		t.Fatal("changing spec.osImage must change the checksum job hash, otherwise the job never re-runs")
	}
}

func TestChecksumJobPassesOSImage(t *testing.T) {
	instance := provisionServerForOSImage("edpm-hardened-uefi.qcow2")
	job := ChecksumJob(instance, map[string]string{}, map[string]string{})

	var found bool
	for _, envVar := range job.Spec.Template.Spec.Containers[0].Env {
		if envVar.Name == "OS_IMAGE" {
			found = true
			if envVar.Value != instance.Spec.OSImage {
				t.Fatalf("OS_IMAGE is %q, expected %q", envVar.Value, instance.Spec.OSImage)
			}
		}
	}

	if !found {
		t.Fatal("OS_IMAGE is not passed to the checksum discovery container")
	}
}
