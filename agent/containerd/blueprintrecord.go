package containerd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/xos"
)

// Storage of blueprint records.
const (
	blueprintRecordExt = ".json"    // Extension of a blueprint record.
	blueprintFormat    = codec.JSON // Encoding of a blueprint record.
)

// What the agent keeps of a blueprint across restarts.
type blueprintRecord struct {
	ID      bundle.BlueprintID       `codec:"id"`      // The blueprint's identity.
	Info    agent.BlueprintInfo      `codec:"info"`    // Description the blueprint was created from, without its token.
	Images  map[string]agent.ImageID `codec:"images"`  // Each service's image in the blueprint's store, by service ID.
	Running bool                     `codec:"running"` // Whether the blueprint is running.
}

// Writes rec into dir as its blueprint's record.
//
// Only the current user can read the record, since environments can hold secrets.
func writeBlueprintRecord(dir string, rec blueprintRecord) error {
	data, err := codec.Encode(rec, blueprintFormat)
	if err != nil {
		return crex.Wrap(ErrBlueprint, err)
	}
	if err := xos.WriteFile(blueprintRecordPath(dir, rec.ID), data, xos.OwnerFileMode); err != nil {
		return crex.Wrapf(ErrBlueprint, crex.Explain(err), "the record of blueprint %s could not be written", rec.ID)
	}
	return nil
}

// Reads every blueprint record in dir.
//
// A missing directory holds no records. A record that cannot be decoded is an
// error.
func readAllBlueprintRecords(dir string) ([]blueprintRecord, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, crex.Wrapf(ErrBlueprint, crex.Explain(err), "directory %s could not be read", dir)
	}
	var records []blueprintRecord
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), blueprintRecordExt) {
			continue
		}
		rec, err := readBlueprintRecord(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, nil
}

// Reads the blueprint record at path.
func readBlueprintRecord(path string) (blueprintRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return blueprintRecord{}, crex.Wrapf(ErrBlueprint, crex.Explain(err), "file %s could not be read", path)
	}
	var rec blueprintRecord
	if err := codec.Decode(data, &rec, blueprintFormat); err != nil {
		return blueprintRecord{}, crex.Wrapf(ErrBlueprint, err, "blueprint record %q cannot be decoded", filepath.Base(path))
	}
	return rec, nil
}

// Removes the record of blueprint id from dir.
//
// A missing record is not an error.
func removeBlueprintRecord(dir string, id bundle.BlueprintID) error {
	if err := os.Remove(blueprintRecordPath(dir, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return crex.Wrapf(ErrBlueprint, crex.Explain(err), "the record of blueprint %s could not be removed", id)
	}
	return nil
}

// Returns the path of the record of blueprint id in dir.
func blueprintRecordPath(dir string, id bundle.BlueprintID) string {
	return filepath.Join(dir, fmt.Sprintf("%s%s", id, blueprintRecordExt))
}
