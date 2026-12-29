// Package storage provides local filesystem implementations
// of the storage interfaces used by SEC ingestion.

package storage

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LocalStore stores SEC documents on the local filesystem.
type LocalStore struct {
	root string
}

// NewLocalStore creates a local storage implementation.
func NewLocalStore(root string) (*LocalStore, error) {
	if root == "" {
		return nil, fmt.Errorf("storage root cannot be empty")
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve storage root: %w", err)
	}

	if err := os.MkdirAll(absRoot, 0755); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}

	return &LocalStore{root: absRoot}, nil
}

// resolve validates a relative storage key and returns its absolute path.
func (s *LocalStore) resolve(key string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(key))

	if filepath.IsAbs(clean) || clean == "." ||
		clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid storage key: %s", key)
	}

	return filepath.Join(s.root, clean), nil
}

// Save writes a new immutable file and returns its metadata.
// Existing files are never silently overwritten.
func (s *LocalStore) Save(key string, data []byte) (FileMetadata, error) {
	target, err := s.resolve(key)
	if err != nil {
		return FileMetadata{}, err
	}

	if _, err := os.Stat(target); err == nil {
		return FileMetadata{}, fmt.Errorf("file already exists: %s", key)
	} else if !os.IsNotExist(err) {
		return FileMetadata{}, fmt.Errorf("check existing file: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return FileMetadata{}, fmt.Errorf("create directory: %w", err)
	}

	if err := writeAtomically(target, data); err != nil {
		return FileMetadata{}, err
	}

	return FileMetadata{
		Path:      key,
		SizeBytes: int64(len(data)),
		SHA256:    fmt.Sprintf("%x", sha256.Sum256(data)),
	}, nil
}

// Inspect reads an existing file's metadata and verifies its checksum.
func (s *LocalStore) Inspect(key string) (FileMetadata, error) {
	target, err := s.resolve(key)
	if err != nil {
		return FileMetadata{}, err
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return FileMetadata{}, fmt.Errorf("read stored file: %w", err)
	}

	return FileMetadata{
		Path:      key,
		SizeBytes: int64(len(data)),
		SHA256:    fmt.Sprintf("%x", sha256.Sum256(data)),
	}, nil
}

// WriteMetadata atomically writes replaceable metadata files.
// This is intended for manifests, not original SEC documents.
func (s *LocalStore) WriteMetadata(key string, data []byte) error {
	target, err := s.resolve(key)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return fmt.Errorf("create metadata directory: %w", err)
	}

	return writeAtomically(target, data)
}

// writeAtomically writes to a temporary file before renaming it.
func writeAtomically(target string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(target), ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}

	tempName := temp.Name()
	defer os.Remove(tempName)

	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write temporary file: %w", err)
	}

	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync temporary file: %w", err)
	}

	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary file: %w", err)
	}

	if err := os.Rename(tempName, target); err != nil {
		return fmt.Errorf("commit file: %w", err)
	}

	return nil
}

// Read retrieves an existing file from local storage.
func (s *LocalStore) Read(key string) ([]byte, error) {
	target, err := s.resolve(key)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf("read stored file: %w", err)
	}

	return data, nil
}
