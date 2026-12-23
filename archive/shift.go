package archive

import (
	"archive/tar"
	"encoding/binary"
	"errors"
	"io"
	"maps"
	"math"
	"path"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Prefix of the PAX records that hold an entry's extended attributes.
const paxXattrPrefix = "SCHILY.xattr."

// Prefix of the base name of a whiteout, the entry of an OCI layer that marks
// a file the layer removes.
const whiteoutPrefix = ".wh."

// Extended attributes that hold user or group IDs.
const (
	xattrCapability = "security.capability"      // The file's capabilities, with the ID of the root they belong to.
	xattrACLAccess  = "system.posix_acl_access"  // The file's access control list.
	xattrACLDefault = "system.posix_acl_default" // The access control list a directory gives new entries.
)

// Layout of Linux's security.capability attribute. Its first word holds the
// revision in its high byte, the capability sets follow, and, in revision 3,
// the ID of the root the capabilities belong to. Linux writes every field in
// little endian order, on every architecture.
const (
	capRevisionMask = 0xff000000 // Bits of the first word that hold the revision.
	capRevision2    = 0x02000000 // Revision whose capabilities belong to every root.
	capRevision3    = 0x03000000 // Revision whose capabilities belong to the root with the ID it holds.
	capSizeV2       = 20         // Bytes of a revision 2 attribute.
	capSizeV3       = 24         // Bytes of a revision 3 attribute; the ID is in the last 4.
)

// Layout of Linux's ACL attributes, a 4 byte version followed by entries of a
// 2 byte tag, 2 bytes of permissions, and a 4 byte ID. Linux writes every
// field in little endian order, on every architecture.
const (
	aclHeaderSize = 4    // Bytes before the first entry.
	aclEntrySize  = 8    // Bytes of each entry.
	aclIDOffset   = 4    // Offset of the ID in an entry.
	aclTagUser    = 0x02 // Tag of an entry for a named user.
	aclTagGroup   = 0x08 // Tag of an entry for a named group.
)

// IDs from first, size of them, moved so the first becomes to.
type idShift struct {
	from uint32 // First ID moved.
	to   uint32 // ID the first becomes.
	size uint32 // IDs moved.
}

// Returns id moved and whether it moved.
func (s idShift) apply(id uint64) (uint32, bool) {
	if id < uint64(s.from) || id-uint64(s.from) >= uint64(s.size) {
		return 0, false
	}
	moved := uint64(s.to) + id - uint64(s.from)
	if moved > math.MaxUint32 {
		return 0, false
	}
	return uint32(moved), true
}

// Copies every entry of the uncompressed tar stream r to w, with the size
// user and group IDs from from moved to the IDs from to, in order.
//
// The owners of entries move, and so do the IDs in their extended attributes.
// The root ID of a file capability of revision 3 moves, and the capability
// becomes revision 2 when it moves to 0. The named users and groups of access
// control lists move too. Whiteouts are copied unchanged. Fails with
// [ErrInvalidArchive] when an ID is not among those that move, or an attribute
// that holds IDs is malformed. All other header fields are kept, except the tar
// format, which the writer picks again.
func ShiftAllIDs(w io.Writer, r io.Reader, from, to, size uint32) error {
	s := idShift{
		from: from,
		to:   to,
		size: size,
	}
	tr := tar.NewReader(r)
	tw := tar.NewWriter(w)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return crex.Wrap(ErrInvalidArchive, err)
		}
		shifted := hdr
		if !isWhiteout(hdr) {
			if shifted, err = shiftHeader(hdr, s); err != nil {
				return err
			}
		}
		if err := copyEntry(tw, shifted, tr); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return crex.From(err).
			Description(descWriteArchive).
			Reason("the end of the archive could not be written").
			Err()
	}
	return nil
}

// Whether hdr is a whiteout, which marks a file an OCI layer removes.
func isWhiteout(hdr *tar.Header) bool {
	return hdr.Typeflag == tar.TypeReg && strings.HasPrefix(path.Base(hdr.Name), whiteoutPrefix)
}

// Returns a copy of hdr with its owner and the IDs in its extended attributes
// moved by s. A negative ID is never among those that move.
func shiftHeader(hdr *tar.Header, s idShift) (*tar.Header, error) {
	uid, ok := s.apply(uint64(hdr.Uid))
	if !ok {
		return nil, crex.Fail(ErrInvalidArchive).
			Reason("entry %q belongs to user %d, which is not among the IDs that move", hdr.Name, hdr.Uid).
			Err()
	}
	gid, ok := s.apply(uint64(hdr.Gid))
	if !ok {
		return nil, crex.Fail(ErrInvalidArchive).
			Reason("entry %q belongs to group %d, which is not among the IDs that move", hdr.Name, hdr.Gid).
			Err()
	}
	records, err := shiftAllRecords(hdr, s)
	if err != nil {
		return nil, err
	}
	return &tar.Header{
		Typeflag:   hdr.Typeflag,
		Name:       hdr.Name,
		Linkname:   hdr.Linkname,
		Size:       hdr.Size,
		Mode:       hdr.Mode,
		Uid:        int(uid),
		Gid:        int(gid),
		Uname:      hdr.Uname,
		Gname:      hdr.Gname,
		ModTime:    hdr.ModTime,
		AccessTime: hdr.AccessTime,
		ChangeTime: hdr.ChangeTime,
		Devmajor:   hdr.Devmajor,
		Devminor:   hdr.Devminor,
		PAXRecords: records,
		Format:     tar.FormatUnknown,
	}, nil
}

// Returns a copy of hdr's PAX records with the IDs in its extended attributes
// moved by s.
func shiftAllRecords(hdr *tar.Header, s idShift) (map[string]string, error) {
	records := maps.Clone(hdr.PAXRecords)
	var err error
	for key, value := range records {
		switch key {
		case paxXattrPrefix + xattrCapability:
			records[key], err = shiftCapability(hdr.Name, value, s)
		case paxXattrPrefix + xattrACLAccess, paxXattrPrefix + xattrACLDefault:
			records[key], err = shiftACL(hdr.Name, value, s)
		}
		if err != nil {
			return nil, err
		}
	}
	return records, nil
}

// Returns value, the file capabilities of entry name, with the root ID of a
// revision 3 attribute moved by s. An attribute moved to root ID 0 becomes
// revision 2, which is how Linux keeps the capabilities of every root.
// Attributes of other revisions hold no ID and are returned unchanged.
func shiftCapability(name, value string, s idShift) (string, error) {
	b := []byte(value)
	if len(b) < 4 || binary.LittleEndian.Uint32(b)&capRevisionMask != capRevision3 {
		return value, nil
	}
	if len(b) != capSizeV3 {
		return "", crex.Fail(ErrInvalidArchive).
			Reason("entry %q has file capabilities of %d bytes, not %d", name, len(b), capSizeV3).
			Err()
	}
	root, ok := s.apply(uint64(binary.LittleEndian.Uint32(b[capSizeV2:])))
	if !ok {
		return "", crex.Fail(ErrInvalidArchive).
			Reason("entry %q has file capabilities of a root that is not among the IDs that move", name).
			Err()
	}
	if root == 0 {
		flags := binary.LittleEndian.Uint32(b) &^ capRevisionMask
		binary.LittleEndian.PutUint32(b, capRevision2|flags)
		return string(b[:capSizeV2]), nil
	}
	binary.LittleEndian.PutUint32(b[capSizeV2:], root)
	return string(b), nil
}

// Returns value, an access control list of entry name, with the ID of each
// named user and group moved by s.
func shiftACL(name, value string, s idShift) (string, error) {
	b := []byte(value)
	if len(b) < aclHeaderSize || (len(b)-aclHeaderSize)%aclEntrySize != 0 {
		return "", crex.Fail(ErrInvalidArchive).
			Reason("entry %q has an access control list of %d bytes, which holds no whole number of entries", name, len(b)).
			Err()
	}
	for off := aclHeaderSize; off < len(b); off += aclEntrySize {
		tag := binary.LittleEndian.Uint16(b[off:])
		if tag != aclTagUser && tag != aclTagGroup {
			continue
		}
		id, ok := s.apply(uint64(binary.LittleEndian.Uint32(b[off+aclIDOffset:])))
		if !ok {
			return "", crex.Fail(ErrInvalidArchive).
				Reason("entry %q has an access control list naming an ID that is not among the IDs that move", name).
				Err()
		}
		binary.LittleEndian.PutUint32(b[off+aclIDOffset:], id)
	}
	return string(b), nil
}
