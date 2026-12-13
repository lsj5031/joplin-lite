package sync

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/lsj5031/joplin-lite/internal/e2ee"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// DecryptPulledItems loads master keys, then decrypts all items with encryption_applied = 1.
func DecryptPulledItems(db *store.DB, svc *e2ee.Service, masterPassword string) error {
	if masterPassword == "" {
		slog.Debug("no master password configured, skipping decryption")
		return nil
	}

	haveKeys, err := loadSyncMasterKeys(db, svc, masterPassword)
	if err != nil || !haveKeys {
		return err
	}

	// Decrypt items with encryption_applied = 1
	items, err := db.GetEncryptedItems()
	if err != nil {
		return fmt.Errorf("cannot get encrypted items: %w", err)
	}

	slog.Info("decrypting items", "count", len(items))

	for _, item := range items {
		if err := decryptItem(db, svc, item); err != nil {
			return fmt.Errorf("cannot decrypt item %s: %w", item.ID, err)
		}
	}

	// Decrypt resource blobs
	encResources, err := db.GetEncryptedResourceBlobs()
	if err != nil {
		return fmt.Errorf("cannot get encrypted resource blobs: %w", err)
	}

	for _, er := range encResources {
		if err := decryptResourceBlob(db, svc, er.ID); err != nil {
			return fmt.Errorf("cannot decrypt resource blob %s: %w", er.ID, err)
		}
	}

	return nil
}

func loadSyncMasterKeys(db *store.DB, svc *e2ee.Service, password string) (bool, error) {
	if password == "" {
		return false, nil
	}
	keys, err := db.ListMasterKeys()
	if err != nil {
		return false, fmt.Errorf("cannot list master keys: %w", err)
	}
	for _, key := range keys {
		if svc.HasMasterKey(key.ID) {
			continue
		}
		if err := svc.LoadMasterKey(key.ID, key.Content, password, key.EncryptionMethod); err != nil {
			slog.Warn("cannot unlock master key", "id", key.ID)
		}
	}
	return len(keys) > 0, nil
}

func decryptItem(db *store.DB, svc *e2ee.Service, item store.EncryptedItem) error {
	plaintext, err := svc.DecryptString(item.CipherText)
	if err != nil {
		return err
	}

	// The decrypted text is in Joplin's serialized format — re-deserialize and update
	switch item.ItemType {
	case models.TypeNote:
		note := models.DeserializeNote(plaintext)
		note.ID = item.ID
		note.EncryptionCipherText = ""
		note.EncryptionApplied = 0
		if err := db.UpsertNote(note); err != nil {
			return err
		}
		return saveDecryptedRaw(db, item.ID, plaintext, note.UpdatedTime)

	case models.TypeFolder:
		folder := models.DeserializeFolder(plaintext)
		folder.ID = item.ID
		folder.EncryptionCipherText = ""
		folder.EncryptionApplied = 0
		if err := db.UpsertFolder(folder); err != nil {
			return err
		}
		return saveDecryptedRaw(db, item.ID, plaintext, folder.UpdatedTime)

	case models.TypeTag:
		tag := models.DeserializeTag(plaintext)
		tag.ID = item.ID
		tag.EncryptionCipherText = ""
		tag.EncryptionApplied = 0
		if err := db.UpsertTag(tag); err != nil {
			return err
		}
		return saveDecryptedRaw(db, item.ID, plaintext, tag.UpdatedTime)

	case models.TypeRevision:
		// Note-history envelope: the plaintext carries the index fields
		// (item_id, diffs) that were inside the cipher text.
		rev := models.DeserializeRevision(plaintext)
		if rev == nil {
			return fmt.Errorf("cannot parse decrypted revision %s", item.ID)
		}
		rev.ID = item.ID
		rev.EncryptionCipherText = ""
		rev.EncryptionApplied = 0
		if err := db.UpsertRevision(rev); err != nil {
			return err
		}
		return saveDecryptedRaw(db, item.ID, plaintext, rev.UpdatedTime)

	case models.TypeResource:
		resource := models.DeserializeResource(plaintext)
		resource.ID = item.ID
		resource.EncryptionCipherText = ""
		resource.EncryptionApplied = 0
		_, fields := models.Deserialize(plaintext)
		if fields["blob_updated_time"] == "" {
			existing, err := db.GetResource(item.ID)
			if err != nil {
				return err
			}
			if existing != nil {
				resource.BlobUpdatedTime = existing.BlobUpdatedTime
			}
		}
		// encryption_blob_encrypted stays as decrypted from the plaintext: it
		// marks the blob at the target as FileV1-encrypted and drives the blob
		// decryption pass below.
		if err := db.UpsertResource(resource); err != nil {
			return err
		}
		return saveDecryptedRaw(db, item.ID, plaintext, resource.UpdatedTime)

	default:
		return fmt.Errorf("unsupported item type %d for decryption", item.ItemType)
	}
}

// saveDecryptedRaw replaces the raw sidecar with the decrypted plaintext.
// The pull path stored the envelope bytes; keeping those would make the
// merge path re-serialize an envelope as if it were a plaintext item (and
// push would encrypt it twice). The plaintext is the canonical source for
// later re-serialization — same role the raw copy has for plain pulls.
func saveDecryptedRaw(db *store.DB, id, plaintext string, updatedTime int64) error {
	if err := db.SaveItemRaw(id, []byte(plaintext), updatedTime); err != nil {
		slog.Error("failed to store decrypted raw copy", "id", id, "error", err)
	}
	return nil
}

func decryptResourceBlob(db *store.DB, svc *e2ee.Service, resourceID string) error {
	// Read the encrypted blob from disk
	blobPath := db.GetResourceFile(resourceID)
	data, err := os.ReadFile(blobPath)
	if err != nil {
		return fmt.Errorf("cannot read resource blob: %w", err)
	}

	// Only a FileV1 envelope can be decrypted. Anything else is already the
	// plaintext, and the row must stop claiming otherwise, or every later sync
	// would keep trying it.
	if !bytes.HasPrefix(data, []byte(fileV1Prefix)) {
		slog.Debug("resource blob is not a FileV1 envelope; nothing to decrypt", "id", resourceID)
		resource, err := db.GetResource(resourceID)
		if err != nil || resource == nil || resource.EncryptionBlobEncrypted == 0 {
			return err
		}
		resource.EncryptionBlobEncrypted = 0
		return db.UpsertResource(resource)
	}

	decrypted, err := svc.DecryptFile(string(data))
	if err != nil {
		return err
	}

	// Keep the ciphertext available for retry until all plaintext is on disk.
	if err := replaceDecryptedBlob(blobPath, decrypted); err != nil {
		return fmt.Errorf("cannot write decrypted resource blob: %w", err)
	}

	_, err = db.Exec("UPDATE resources SET encryption_blob_encrypted = 0, size = ? WHERE id = ?", len(decrypted), resourceID)
	return err
}

func replaceDecryptedBlob(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".decrypt-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
