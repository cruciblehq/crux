package archive

import (
	"archive/tar"
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

const (
	testBase uint32 = 300000
	testSize uint32 = 65535
)

func shiftEntry(t *testing.T, hdr *tar.Header, from, to uint32) (*tar.Header, error) {
	t.Helper()
	data := tarBytes(t, entry{hdr, ""})
	var out bytes.Buffer
	if err := ShiftAllIDs(&out, bytes.NewReader(data), from, to, testSize); err != nil {
		return nil, err
	}
	return readHeaders(t, out.Bytes())[hdr.Name], nil
}

func capability(revision, root uint32) string {
	b := make([]byte, capSizeV3)
	binary.LittleEndian.PutUint32(b, revision|1)
	binary.LittleEndian.PutUint32(b[4:], 1<<13)
	if revision == capRevision2 {
		return string(b[:capSizeV2])
	}
	binary.LittleEndian.PutUint32(b[capSizeV2:], root)
	return string(b)
}

func acl(user, group uint32) string {
	b := binary.LittleEndian.AppendUint32(nil, 2)
	for _, e := range []struct {
		tag uint16
		id  uint32
	}{{0x01, 0xffffffff}, {aclTagUser, user}, {0x04, 0xffffffff}, {aclTagGroup, group}, {0x10, 0xffffffff}, {0x20, 0xffffffff}} {
		b = binary.LittleEndian.AppendUint16(b, e.tag)
		b = binary.LittleEndian.AppendUint16(b, 6)
		b = binary.LittleEndian.AppendUint32(b, e.id)
	}
	return string(b)
}

func xattr(hdr *tar.Header, name string) string {
	return hdr.PAXRecords[paxXattrPrefix+name]
}

func TestShiftAllIDsOwnersDown(t *testing.T) {
	hdr, err := shiftEntry(t, &tar.Header{Name: "f", Typeflag: tar.TypeReg, Mode: 0o644, Uid: int(testBase), Gid: int(testBase) + 5}, testBase, 0)
	if err != nil {
		t.Fatalf("ShiftAllIDs() = %v", err)
	}
	if hdr.Uid != 0 || hdr.Gid != 5 {
		t.Errorf("owner = %d:%d, want 0:5", hdr.Uid, hdr.Gid)
	}
}

func TestShiftAllIDsOwnersUp(t *testing.T) {
	hdr, err := shiftEntry(t, &tar.Header{Name: "f", Typeflag: tar.TypeReg, Mode: 0o644, Uid: 7, Gid: 9}, 0, testBase)
	if err != nil {
		t.Fatalf("ShiftAllIDs() = %v", err)
	}
	if hdr.Uid != int(testBase)+7 || hdr.Gid != int(testBase)+9 {
		t.Errorf("owner = %d:%d, want %d:%d", hdr.Uid, hdr.Gid, testBase+7, testBase+9)
	}
}

func TestShiftAllIDsOwnerOutside(t *testing.T) {
	_, err := shiftEntry(t, &tar.Header{Name: "f", Typeflag: tar.TypeReg, Mode: 0o644, Uid: int(testSize), Gid: 0}, 0, testBase)
	if !errors.Is(err, ErrInvalidArchive) {
		t.Errorf("ShiftAllIDs() = %v, want %v", err, ErrInvalidArchive)
	}
}

func TestShiftAllIDsCapabilityToRevision2(t *testing.T) {
	hdr, err := shiftEntry(t, &tar.Header{
		Name:       "bin",
		Typeflag:   tar.TypeReg,
		Mode:       0o755,
		Uid:        int(testBase),
		Gid:        int(testBase),
		PAXRecords: map[string]string{paxXattrPrefix + xattrCapability: capability(capRevision3, testBase)},
	}, testBase, 0)
	if err != nil {
		t.Fatalf("ShiftAllIDs() = %v", err)
	}
	if got, want := xattr(hdr, xattrCapability), capability(capRevision2, 0); got != want {
		t.Errorf("capability = %x, want %x", got, want)
	}
}

func TestShiftAllIDsCapabilityRoot(t *testing.T) {
	hdr, err := shiftEntry(t, &tar.Header{
		Name:       "bin",
		Typeflag:   tar.TypeReg,
		Mode:       0o755,
		PAXRecords: map[string]string{paxXattrPrefix + xattrCapability: capability(capRevision3, 3)},
	}, 0, testBase)
	if err != nil {
		t.Fatalf("ShiftAllIDs() = %v", err)
	}
	if got, want := xattr(hdr, xattrCapability), capability(capRevision3, testBase+3); got != want {
		t.Errorf("capability = %x, want %x", got, want)
	}
}

func TestShiftAllIDsCapabilityRevision2Unchanged(t *testing.T) {
	v2 := capability(capRevision2, 0)
	hdr, err := shiftEntry(t, &tar.Header{
		Name:       "bin",
		Typeflag:   tar.TypeReg,
		Mode:       0o755,
		PAXRecords: map[string]string{paxXattrPrefix + xattrCapability: v2},
	}, 0, testBase)
	if err != nil {
		t.Fatalf("ShiftAllIDs() = %v", err)
	}
	if got := xattr(hdr, xattrCapability); got != v2 {
		t.Errorf("capability = %x, want %x", got, v2)
	}
}

func TestShiftAllIDsCapabilityMalformed(t *testing.T) {
	_, err := shiftEntry(t, &tar.Header{
		Name:       "bin",
		Typeflag:   tar.TypeReg,
		Mode:       0o755,
		PAXRecords: map[string]string{paxXattrPrefix + xattrCapability: capability(capRevision3, 0)[:capSizeV2]},
	}, 0, testBase)
	if !errors.Is(err, ErrInvalidArchive) {
		t.Errorf("ShiftAllIDs() = %v, want %v", err, ErrInvalidArchive)
	}
}

func TestShiftAllIDsACL(t *testing.T) {
	hdr, err := shiftEntry(t, &tar.Header{
		Name:       "f",
		Typeflag:   tar.TypeReg,
		Mode:       0o644,
		PAXRecords: map[string]string{paxXattrPrefix + xattrACLAccess: acl(7, 9)},
	}, 0, testBase)
	if err != nil {
		t.Fatalf("ShiftAllIDs() = %v", err)
	}
	if got, want := xattr(hdr, xattrACLAccess), acl(testBase+7, testBase+9); got != want {
		t.Errorf("acl = %x, want %x", got, want)
	}
}

func TestShiftAllIDsACLMalformed(t *testing.T) {
	_, err := shiftEntry(t, &tar.Header{
		Name:       "f",
		Typeflag:   tar.TypeReg,
		Mode:       0o644,
		PAXRecords: map[string]string{paxXattrPrefix + xattrACLDefault: acl(7, 9)[:10]},
	}, 0, testBase)
	if !errors.Is(err, ErrInvalidArchive) {
		t.Errorf("ShiftAllIDs() = %v, want %v", err, ErrInvalidArchive)
	}
}

func TestShiftAllIDsKeepsWhiteouts(t *testing.T) {
	hdr, err := shiftEntry(t, &tar.Header{Name: "etc/.wh.hostname", Typeflag: tar.TypeReg}, testBase, 0)
	if err != nil {
		t.Fatalf("ShiftAllIDs() = %v", err)
	}
	if hdr.Uid != 0 || hdr.Gid != 0 {
		t.Errorf("owner = %d:%d, want 0:0", hdr.Uid, hdr.Gid)
	}
}

func TestShiftAllIDsKeepsContent(t *testing.T) {
	data := tarBytes(t, entry{&tar.Header{Name: "f", Typeflag: tar.TypeReg, Mode: 0o644, Size: 5}, "hello"})
	var out bytes.Buffer
	if err := ShiftAllIDs(&out, bytes.NewReader(data), 0, testBase, testSize); err != nil {
		t.Fatalf("ShiftAllIDs() = %v", err)
	}
	tr := tar.NewReader(&out)
	if _, err := tr.Next(); err != nil {
		t.Fatal(err)
	}
	var content bytes.Buffer
	if _, err := content.ReadFrom(tr); err != nil {
		t.Fatal(err)
	}
	if content.String() != "hello" {
		t.Errorf("content = %q, want %q", content.String(), "hello")
	}
}
