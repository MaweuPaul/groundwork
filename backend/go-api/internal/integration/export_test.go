package integration

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"groundwork/internal/repository"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// recordLine returns the value of the first "key=value" line of a record's text.
func recordLine(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			return value
		}
	}
	return ""
}

func TestExportParcel(t *testing.T) {
	tx := begin(t)
	owner := newUser(t, tx, "asset_holder")
	parcel := newParcel(t, tx, owner, "Export parcel")
	repo := repository.NewSnapshotRepository(tx)

	empty, err := repo.ExportParcelForOwner(parcel.ID, owner)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Format != "groundwork-audit-export-v1" || empty.Parcel.ID != parcel.ID || empty.ChainHead != nil {
		t.Errorf("empty export = %+v", empty)
	}
	// Nil would reach the file as null instead of [] and {}.
	if empty.Records == nil || len(empty.Records) != 0 || empty.Manifests == nil || len(empty.Manifests) != 0 {
		t.Errorf("empty export: records = %v, manifests = %v", empty.Records, empty.Manifests)
	}

	_, first := runSnapshot(t, tx, owner, parcel, clearResult)
	_, second := runSnapshot(t, tx, owner, parcel, clearResult)
	runSnapshot(t, tx, owner, newParcel(t, tx, owner, "Not exported"), clearResult)
	queueSnapshot(t, tx, owner, parcel, nil)

	export, err := repo.ExportParcelForOwner(parcel.ID, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(export.Records) != 2 {
		t.Fatalf("%d records, want only this parcel's 2 sealed ones", len(export.Records))
	}

	prev := genesis
	for i, want := range []string{first, second} {
		r := export.Records[i]
		if r.ParcelSeq == nil || *r.ParcelSeq != int64(i+1) {
			t.Errorf("record %d: parcel_seq = %v", i, r.ParcelSeq)
		}
		if r.RecordHash != want || r.PrevRecordHash != prev {
			t.Errorf("record %d: hash %s after %s, want %s after %s", i, r.RecordHash, r.PrevRecordHash, want, prev)
		}
		if got := sha256Hex([]byte(r.RecordText)); got != r.RecordHash {
			t.Errorf("record %d: text hashes to %s, want %s", i, got, r.RecordHash)
		}
		boundary, err := hex.DecodeString(r.GeometryEWKBHex)
		if err != nil {
			t.Fatal(err)
		}
		if got, sealed := sha256Hex(boundary), recordLine(r.RecordText, "geometry_ewkb_sha256"); got != sealed {
			t.Errorf("record %d: boundary hashes to %s, sealed as %s", i, got, sealed)
		}
		manifest := export.Manifests[r.MethodologyID.String()]
		if got, sealed := sha256Hex([]byte(manifest)), recordLine(r.RecordText, "manifest_sha256"); got != sealed {
			t.Errorf("record %d: manifest hashes to %s, sealed as %s", i, got, sealed)
		}
		prev = r.RecordHash
	}
	if export.ChainHead == nil || export.ChainHead.Seq != 2 || export.ChainHead.Hash != second {
		t.Errorf("chain head = %+v, want 2 %s", export.ChainHead, second)
	}

	stranger := newUser(t, tx, "asset_holder")
	if _, err := repo.ExportParcelForOwner(parcel.ID, stranger); !errors.Is(err, repository.ErrParcelNotFound) {
		t.Errorf("another user's export: %v, want ErrParcelNotFound", err)
	}
	if _, err := repo.ExportParcelForOwner(uuid.New(), owner); !errors.Is(err, repository.ErrParcelNotFound) {
		t.Errorf("unknown parcel: %v, want ErrParcelNotFound", err)
	}
}

// findPython tries each name by running it: on Windows, python3 can be a stub that only opens
// the Microsoft Store.
func findPython(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"python3", "python"} {
		if exec.Command(name, "-c", "import sys; sys.exit(sys.version_info < (3, 8))").Run() == nil {
			return name
		}
	}
	if os.Getenv("CI") != "" {
		t.Fatal("no Python 3.8+ on PATH")
	}
	t.Skip("no Python 3.8+ on PATH")
	return ""
}

func TestStandaloneScriptChecksExports(t *testing.T) {
	python := findPython(t)
	script := filepath.Join("..", "..", "..", "..", "tools", "verify_export.py")

	tx := begin(t)
	owner := newUser(t, tx, "asset_holder")
	parcel := newParcel(t, tx, owner, "Offline check")
	repo := repository.NewSnapshotRepository(tx)
	firstID, first := runSnapshot(t, tx, owner, parcel, clearResult)
	runSnapshot(t, tx, owner, parcel, clearResult)

	export := func(t *testing.T) *repository.AuditExport {
		t.Helper()
		e, err := repo.ExportParcelForOwner(parcel.ID, owner)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	check := func(t *testing.T, e *repository.AuditExport, wantExit int, wantOutput string, args ...string) {
		t.Helper()
		body, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "export.json")
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(python, append([]string{script, path}, args...)...)
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil {
			t.Fatalf("run the script: %v", err)
		}
		if code := cmd.ProcessState.ExitCode(); code != wantExit || !strings.Contains(string(out), wantOutput) {
			t.Errorf("exit %d, want %d with %q in:\n%s", code, wantExit, wantOutput, out)
		}
	}

	t.Run("intact", func(t *testing.T) {
		check(t, export(t), 0, "RESULT: intact")
	})
	t.Run("kept fingerprint", func(t *testing.T) {
		check(t, export(t), 0, "found at record #1", "--kept", first)
		check(t, export(t), 1, "NOT in this chain", "--kept", strings.Repeat("a", 64))
	})
	t.Run("file edited", func(t *testing.T) {
		e := export(t)
		e.Records[0].RecordText = strings.Replace(e.Records[0].RecordText, "ndvi_mean:0.6", "ndvi_mean:0.7", 1)
		check(t, e, 1, "does not match its fingerprint")
	})
	t.Run("last record dropped", func(t *testing.T) {
		e := export(t)
		e.Records = e.Records[:1]
		check(t, e, 1, "does not match the last record")
	})
	t.Run("database edited", func(t *testing.T) {
		inSavepoint(t, tx, "tamper_export", func() {
			withoutTriggers(t, tx, "measurements", `UPDATE measurements SET value = 0.95 WHERE snapshot_id = ?`, firstID)
			check(t, export(t), 1, "does not match its fingerprint")
		})
	})
}
