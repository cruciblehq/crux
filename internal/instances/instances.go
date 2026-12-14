package instances

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/spec/trust"
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

// What crux knows about one instance.
type Record struct {
	ID    trust.InstanceID `codec:"id"`              // Identifier crux assigned.
	Token []byte           `codec:"token,omitempty"` // Enrollment token, empty once enrolled.
}

// Whether the instance has completed enrollment.
func (r Record) Enrolled() bool {
	return len(r.Token) == 0
}

// Creates the record for a new instance name in dir.
//
// The record gets a fresh identifier and token. Returns [ErrRecordExists]
// when dir already holds a record for name.
func Create(dir, name string) (Record, error) {
	exists, err := file.PathExists(path(dir, name))
	if err != nil {
		return Record{}, err
	}
	if exists {
		return Record{}, crex.Newf(ErrRecordExists, "a record for instance %q exists", name)
	}
	r := Record{
		ID:    trust.NewInstanceID(),
		Token: trust.NewToken(),
	}
	if err := write(dir, name, r); err != nil {
		return Record{}, err
	}
	return r, nil
}

// Reads the record for the instance name from dir.
//
// Returns [ErrRecordNotFound] when there is no record.
func Read(dir, name string) (Record, error) {
	data, err := os.ReadFile(path(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return Record{}, crex.Newf(ErrRecordNotFound, "no record for instance %q", name)
	}
	if err != nil {
		return Record{}, err
	}
	var r Record
	if err := codec.Decode(data, &r, codec.JSON); err != nil {
		return Record{}, crex.Wrap(ErrInvalidRecord, err)
	}
	if err := r.ID.Validate(); err != nil {
		return Record{}, crex.Wrap(ErrInvalidRecord, err)
	}
	return r, nil
}

// Replaces the record for the instance name in dir with r.
//
// Returns [ErrRecordNotFound] when there is no record.
func Update(dir, name string, r Record) error {
	exists, err := file.PathExists(path(dir, name))
	if err != nil {
		return err
	}
	if !exists {
		return crex.Newf(ErrRecordNotFound, "no record for instance %q", name)
	}
	return write(dir, name, r)
}

// Removes the record for the instance name from dir.
//
// Returns [ErrRecordNotFound] when there is no record.
func Remove(dir, name string) error {
	err := os.Remove(path(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return crex.Newf(ErrRecordNotFound, "no record for instance %q", name)
	}
	return err
}

// Writes the record for the instance name to dir.
func write(dir, name string, r Record) error {
	if err := os.MkdirAll(dir, file.OwnerDirMode); err != nil {
		return err
	}
	data, err := codec.Encode(r, codec.JSON)
	if err != nil {
		return err
	}
	return file.WriteFile(path(dir, name), data, file.OwnerFileMode)
}

// Returns the file of the record for the instance name.
func path(dir, name string) string {
	return filepath.Join(dir, fmt.Sprintf("%s.json", name))
}
