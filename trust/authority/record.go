package authority

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/xos"
)

// Reason of a failure to find an instance's record, with %q for its name.
const reasonRecordNotFound = "no record for instance %q"

// Extension of each instance record's file, after the instance name.
const recordExt = ".json"

// What the authority knows about one instance.
//
// A record holds the instance identifier checked on every connection and,
// until enrollment completes, the enrollment token, which is used once.
// Records are readable only by the user, because the token lets an agent
// enroll its instance.
type record struct {
	ID    trust.InstanceID `codec:"id"`              // Identifier the authority assigned.
	Token []byte           `codec:"token,omitempty"` // Enrollment token, empty once enrolled.
}

// Whether the instance has completed enrollment.
func (r record) enrolled() bool {
	return len(r.Token) == 0
}

// Creates the record for a new instance name in dir.
//
// The record gets a new identifier and token. Returns [ErrRecordExists]
// when dir already holds a record for name.
func createRecord(dir, name string) (record, error) {
	exists, err := xos.PathExists(recordPath(dir, name))
	if err != nil {
		return record{}, err
	}
	if exists {
		return record{}, crex.Newf(ErrRecordExists, "a record for instance %q exists", name)
	}
	r := record{
		ID:    trust.NewInstanceID(),
		Token: trust.NewToken(),
	}
	if err := writeRecord(dir, name, r); err != nil {
		return record{}, err
	}
	return r, nil
}

// Reads the record for the instance name from dir.
//
// Returns [ErrRecordNotFound] when there is no record.
func readRecord(dir, name string) (record, error) {
	data, err := os.ReadFile(recordPath(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, crex.Newf(ErrRecordNotFound, reasonRecordNotFound, name)
	}
	if err != nil {
		return record{}, crex.From(crex.Explain(err)).
			Reason("file %s could not be read", recordPath(dir, name)).
			Err()
	}
	var r record
	if err := codec.Decode(data, &r, codec.JSON); err != nil {
		return record{}, crex.Wrap(ErrInvalidRecord, err)
	}
	if err := r.ID.Validate(); err != nil {
		return record{}, crex.Wrap(ErrInvalidRecord, err)
	}
	return r, nil
}

// Replaces the record for the instance name in dir with r.
//
// Returns [ErrRecordNotFound] when there is no record.
func updateRecord(dir, name string, r record) error {
	exists, err := xos.PathExists(recordPath(dir, name))
	if err != nil {
		return err
	}
	if !exists {
		return crex.Newf(ErrRecordNotFound, reasonRecordNotFound, name)
	}
	return writeRecord(dir, name, r)
}

// Removes the record for the instance name from dir.
//
// Returns [ErrRecordNotFound] when there is no record.
func removeRecord(dir, name string) error {
	err := os.Remove(recordPath(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return crex.Newf(ErrRecordNotFound, reasonRecordNotFound, name)
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be removed", recordPath(dir, name)).
			Err()
	}
	return nil
}

// Writes the record for the instance name to dir.
func writeRecord(dir, name string, r record) error {
	if err := os.MkdirAll(dir, xos.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("directory %s could not be created", dir).
			Err()
	}
	data, err := codec.Encode(r, codec.JSON)
	if err != nil {
		return err
	}
	return xos.WriteFile(recordPath(dir, name), data, xos.OwnerFileMode)
}

// Returns the file of the record for the instance name.
func recordPath(dir, name string) string {
	return filepath.Join(dir, fmt.Sprintf("%s%s", name, recordExt))
}
