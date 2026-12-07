package main

import (
	"testing"

	metal3v1 "github.com/metal3-io/baremetal-operator/apis/metal3.io/v1alpha1"
)

func TestFindChecksum(t *testing.T) {
	tests := []struct {
		name     string
		items    []string
		image    string
		wantFile string
		wantType metal3v1.ChecksumType
	}{
		{
			name:     "checksum of the requested image wins over other images",
			items:    []string{"first.qcow2", "first.qcow2.md5sum", "second.qcow2", "second.qcow2.sha256sum"},
			image:    "second.qcow2",
			wantFile: "second.qcow2.sha256sum",
			wantType: metal3v1.SHA256,
		},
		{
			name:     "compressed image",
			items:    []string{"image.qcow2.gz", "image.qcow2.gz.sha512sum"},
			image:    "image.qcow2.gz",
			wantFile: "image.qcow2.gz.sha512sum",
			wantType: metal3v1.SHA512,
		},
		{
			name:     "falls back to any algorithm named file",
			items:    []string{"image.qcow2", "SHA256SUMS"},
			image:    "image.qcow2",
			wantFile: "SHA256SUMS",
			wantType: metal3v1.SHA256,
		},
		{
			name:     "checksum of the requested image in upper case",
			items:    []string{"image.qcow2", "image.qcow2.SHA256SUM"},
			image:    "image.qcow2",
			wantFile: "image.qcow2.SHA256SUM",
			wantType: metal3v1.SHA256,
		},
		{
			name:     "image file itself is not a checksum",
			items:    []string{"image.qcow2"},
			image:    "image.qcow2",
			wantFile: "",
			wantType: "",
		},
		{
			name:     "checksum of a prefix-sharing sibling is not used",
			items:    []string{"image.qcow2", "image.qcow2.gz", "image.qcow2.gz.sha512sum"},
			image:    "image.qcow2",
			wantFile: "",
			wantType: "",
		},
		{
			name:     "checksum of another image is not used",
			items:    []string{"first.qcow2", "first.qcow2.md5sum"},
			image:    "second.qcow2",
			wantFile: "",
			wantType: "",
		},
		{
			name:     "image name containing an algorithm token is not its own checksum",
			items:    []string{"rhel9-sha256.qcow2"},
			image:    "rhel9-sha256.qcow2",
			wantFile: "",
			wantType: "",
		},
		{
			name:     "sibling image whose name embeds an algorithm token is not a checksum",
			items:    []string{"rhel9.qcow2", "rhel9-sha256.qcow2"},
			image:    "rhel9.qcow2",
			wantFile: "",
			wantType: "",
		},
		{
			name:     "compressed sibling image is skipped by the fallback",
			items:    []string{"rhel9.qcow2", "rhel9.qcow2.gz", "SHA256SUMS"},
			image:    "rhel9.qcow2",
			wantFile: "SHA256SUMS",
			wantType: metal3v1.SHA256,
		},
		{
			name:     "compressed image whose name embeds an algorithm token is not a checksum",
			items:    []string{"rhel9.qcow2", "backup-sha256.qcow2.gz"},
			image:    "rhel9.qcow2",
			wantFile: "",
			wantType: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fileName, checksumType := findChecksum(tt.items, tt.image)

			if fileName != tt.wantFile {
				t.Errorf("findChecksum() file = %q, expected %q", fileName, tt.wantFile)
			}
			if checksumType != tt.wantType {
				t.Errorf("findChecksum() type = %q, expected %q", checksumType, tt.wantType)
			}
		})
	}
}
