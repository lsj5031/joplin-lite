package sync

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lsj5031/joplin-lite/internal/e2ee"
	"github.com/lsj5031/joplin-lite/internal/models"
)

type resourcePutProbe struct {
	*LocalFolderBackend
	failBlob     bool
	failMetadata bool
	loseResponse string
	calls        string
	edit         func() error
}

func (b *resourcePutProbe) Put(path string, data []byte) error {
	if strings.HasSuffix(path, ".md:/content") {
		b.calls += "M"
		if b.failMetadata {
			return errors.New("metadata PUT failed")
		}
	} else if strings.Contains(path, ".resource") {
		b.calls += "B"
		if b.failBlob {
			return errors.New("blob PUT failed")
		}
		if b.edit != nil {
			edit := b.edit
			b.edit = nil
			if err := edit(); err != nil {
				return err
			}
		}
	}
	if err := b.LocalFolderBackend.Put(path, data); err != nil {
		return err
	}
	if b.loseResponse != "" && strings.HasSuffix(b.calls, b.loseResponse) {
		return errors.New("PUT response lost")
	}
	return nil
}

func TestResourcePushBlobRequirements(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		size, blobTime, checkpoint int64
		file                       string
		want                       string
		fail                       bool
	}{
		{"new missing", 4, 0, 0, "", "", true},
		{"new timestamp", 0, 1, 0, "", "", true},
		{"unreadable", 0, 0, 0, "directory", "", true},
		{"changed missing", 4, 200, 100, "", "", true},
		{"existing uncached", 4, 50, 100, "", "M", false},
		{"JSON metadata only", 0, 0, 0, "", "M", false},
		{"empty file", 0, 0, 0, "empty", "BM", false},
		{"failed upload", 4, 0, 0, "data", "B", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t)
			b := &resourcePutProbe{LocalFolderBackend: NewLocalFolderBackend(t.TempDir()), failBlob: tc.file == "data"}
			r := &models.Resource{ID: models.NewID(), UpdatedTime: 300, Size: tc.size, BlobUpdatedTime: tc.blobTime}
			if err := db.UpsertResource(r); err != nil {
				t.Fatal(err)
			}
			if tc.checkpoint != 0 {
				if err := db.UpsertSyncItemAt(r.ID, models.TypeResource, b.SyncTarget(), tc.checkpoint); err != nil {
					t.Fatal(err)
				}
			}
			path := db.GetResourceFile(r.ID)
			switch tc.file {
			case "directory":
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			case "empty", "data":
				if err := db.SaveResourceFile(r.ID, []byte(strings.Repeat("x", int(tc.size)))); err != nil {
					t.Fatal(err)
				}
			}
			err := PushChanges(b, db, nil)
			if (err != nil) != tc.fail || b.calls != tc.want {
				t.Fatalf("PUTs %q, error %v", b.calls, err)
			}
			si, err := db.GetSyncItem(r.ID, b.SyncTarget())
			if err != nil {
				t.Fatal(err)
			}
			if !tc.fail {
				if si == nil || si.SyncTime < 300 {
					t.Fatalf("missing checkpoint: %+v", si)
				}
				return
			}
			if (tc.checkpoint == 0 && si != nil) || (tc.checkpoint != 0 && (si == nil || si.SyncTime != tc.checkpoint)) {
				t.Fatalf("advanced checkpoint: %+v", si)
			}
			if tc.file == "directory" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			if err := db.SaveResourceFile(r.ID, []byte(strings.Repeat("x", int(tc.size)))); err != nil {
				t.Fatal(err)
			}
			b.failBlob = false
			b.calls = ""
			if err := PushChanges(b, db, nil); err != nil || b.calls != "BM" {
				t.Fatalf("retry PUTs %q, error %v", b.calls, err)
			}
		})
	}
}

func TestResourceSyncRetriesEncryptedMetadata(t *testing.T) {
	db := testDB(t)
	key := testMasterKey(t)
	if err := db.UpsertMasterKey(key); err != nil {
		t.Fatal(err)
	}
	if err := db.SetActiveMasterKeyID(key.ID); err != nil {
		t.Fatal(err)
	}
	r := &models.Resource{ID: models.NewID(), Title: "private", UpdatedTime: 100, BlobUpdatedTime: 100, Size: 1}
	if err := db.UpsertResource(r); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveResourceFile(r.ID, []byte("a")); err != nil {
		t.Fatal(err)
	}
	b := &resourcePutProbe{LocalFolderBackend: NewLocalFolderBackend(t.TempDir()), failMetadata: true}
	const password = "test-password"
	if err := NewEngine(b, db, password).Sync(t.Context()); err == nil || b.calls != "BM" {
		t.Fatalf("first sync PUTs %q, error %v", b.calls, err)
	}
	if si, err := db.GetSyncItem(r.ID, b.SyncTarget()); err != nil || si != nil {
		t.Fatalf("failed metadata checkpoint = %+v, error %v", si, err)
	}
	blob, err := b.Get("/api/items/root:/.resource%2F" + r.ID + ":/content")
	if err != nil || !strings.HasPrefix(string(blob), fileV1Prefix) {
		t.Fatalf("missing encrypted blob after metadata failure: %v", err)
	}
	b.failMetadata = false
	if err := NewEngine(b, db, password).Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	peer := testDB(t)
	if err := NewEngine(b.LocalFolderBackend, peer, password).Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err := peer.GetResource(r.ID)
	if err != nil || got == nil || got.Title != r.Title {
		t.Fatalf("metadata on peer after retry = %+v, error %v", got, err)
	}
	if data, err := os.ReadFile(peer.GetResourceFile(r.ID)); err != nil || string(data) != "a" {
		t.Fatalf("peer blob = %q, error %v", data, err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM resources").Scan(&count); err != nil || count != 1 {
		t.Fatalf("resources after retry = %d, error %v", count, err)
	}
}

func TestResourcePushEditDuringUpload(t *testing.T) {
	for name, lost := range map[string]string{"success": "", "lost metadata response": "M", "lost blob response": "B"} {
		t.Run(name, func(t *testing.T) { testResourcePushEditDuringUpload(t, lost) })
	}
}

func testResourcePushEditDuringUpload(t *testing.T, loseResponse string) {
	db := testDB(t)
	r := &models.Resource{ID: models.NewID(), UpdatedTime: 100, Size: 1}
	if err := db.UpsertResource(r); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveResourceFile(r.ID, []byte("a")); err != nil {
		t.Fatal(err)
	}
	b := &resourcePutProbe{LocalFolderBackend: NewLocalFolderBackend(t.TempDir()), loseResponse: loseResponse, edit: func() error {
		r.UpdatedTime = 200
		if err := db.UpsertResource(r); err != nil {
			return err
		}
		return db.SaveResourceFile(r.ID, []byte("b"))
	}}
	for _, want := range []string{"a", "b"} {
		if err := NewEngine(b, db, "").Sync(t.Context()); (err != nil) != (b.loseResponse != "") {
			t.Fatalf("loseResponse=%q, sync error=%v", b.loseResponse, err)
		}
		b.loseResponse = ""
		got, err := b.Get("/api/items/root:/.resource%2F" + r.ID + ":/content")
		if err != nil || string(got) != want {
			t.Fatalf("blob %q, want %q, error %v", got, want, err)
		}
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM resources").Scan(&count); err != nil || count != 1 {
		t.Fatalf("resources after upload = %d, error %v", count, err)
	}
}

func TestResourceSyncKeepsPeerBlobConflict(t *testing.T) {
	for _, tc := range []struct {
		name, remote string
		switchTarget bool
	}{
		{"peer replaced upload", "c", false},
		{"same timestamp", "d", false},
		{"same bytes on another target", "a", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t)
			r := &models.Resource{ID: models.NewID(), UpdatedTime: 100, Size: 1}
			save := func(data string) {
				if err := db.UpsertResource(r); err != nil {
					t.Fatal(err)
				}
				if err := db.SaveResourceFile(r.ID, []byte(data)); err != nil {
					t.Fatal(err)
				}
			}
			save("a")
			b := NewLocalFolderBackend(t.TempDir())
			if err := NewEngine(b, db, "").Sync(t.Context()); err != nil {
				t.Fatal(err)
			}
			r.UpdatedTime = 200
			save("b")
			if tc.switchTarget {
				b = NewLocalFolderBackend(t.TempDir())
			}
			if err := b.Put("/api/items/root:/.resource%2F"+r.ID+":/content", []byte(tc.remote)); err != nil {
				t.Fatal(err)
			}
			if tc.name == "same timestamp" {
				stamp := time.UnixMilli(100)
				if err := os.Chtimes(filepath.Join(b.dir, ".resource", r.ID), stamp, stamp); err != nil {
					t.Fatal(err)
				}
			}
			if err := NewEngine(b, db, "").Sync(t.Context()); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(db.GetResourceFile(r.ID)); err != nil || string(data) != tc.remote {
				t.Fatalf("canonical blob = %q, want %q, error %v", data, tc.remote, err)
			}
			var duplicate string
			if err := db.QueryRow("SELECT id FROM resources WHERE id != ?", r.ID).Scan(&duplicate); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(db.GetResourceFile(duplicate)); err != nil || string(data) != "b" {
				t.Fatalf("local conflict blob = %q, error %v", data, err)
			}
		})
	}
}

func TestResourceDecryptReplacesCiphertext(t *testing.T) {
	db := testDB(t)
	key := testMasterKey(t)
	svc := e2ee.NewService()
	if err := svc.LoadMasterKey(key.ID, key.Content, "test-password", key.EncryptionMethod); err != nil {
		t.Fatal(err)
	}
	cipher, err := svc.EncryptFile(key.ID, []byte("plaintext"))
	if err != nil {
		t.Fatal(err)
	}
	r := &models.Resource{ID: models.NewID(), FileExtension: "png", EncryptionBlobEncrypted: 1}
	if err := db.UpsertResource(r); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveResourceFile(r.ID, []byte(cipher)); err != nil {
		t.Fatal(err)
	}
	path := db.GetResourceFile(r.ID)
	link := path + ".original"
	if err := os.Link(path, link); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if err := decryptResourceBlob(db, svc, r.ID); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{path: "plaintext", link: cipher} {
		got, err := os.ReadFile(name)
		if err != nil || string(got) != want {
			t.Fatalf("unexpected contents for %s: %v", name, err)
		}
	}
}
