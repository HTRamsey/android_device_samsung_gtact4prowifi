// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestReadAcrossSystemExtents(t *testing.T) {
	part := superSystem{device: strings.NewReader("abcd1234"), extents: []systemExtent{{3, 4}, {2, -1}, {2, 1}}, size: 7}
	var buf [8]byte
	n, err := part.ReadAt(buf[:], 1)
	if err != io.EOF || n != 6 || string(buf[:n]) != "23\x00\x00bc" {
		t.Fatalf("spanning read: %q, %d, %v", buf[:n], n, err)
	}
}

func TestInstallLogFilters(t *testing.T) {
	var b strings.Builder
	installLog(&b, []byte("-- Install /storage/1234-ABCD/lineage-24.0-20261127-UNOFFICIAL-gtact4prowifi-r4-watch.zip ...\nInstall completed with status 0.\nreason is [init_user0_failed]\nreason is [user_private]\nEXT4-fs error (device dm-2): checksum failed on private_name\n"))
	wanted := "package gtact4prowifi-r4-watch.zip\ninstall status 0\nrecovery reason [init_user0_failed]\nrecovery reason [other]\next4 dm-2 checksum\n"
	if b.String() != wanted {
		t.Fatal(b.String())
	}
}

func TestPartitionMetadataRejectsTruncation(t *testing.T) {
	raw := bytes.NewReader(make([]byte, 256))
	if _, _, ok := superGeometry(raw, 0); ok {
		t.Fatal("accepted zero geometry")
	}
	if _, _, err := readSuperSystem(raw, 0, 65536, 9437184000, 274432); err == nil {
		t.Fatal("accepted zero header")
	}
	var h [128]byte
	le.PutUint32(h[80:], 0xfffffffe)
	le.PutUint32(h[84:], 0xffffffff)
	le.PutUint32(h[88:], 52)
	if _, ok := metadataTable(h[:], make([]byte, 128), 80, 52); ok {
		t.Fatal("accepted wrapped descriptor")
	}
}
