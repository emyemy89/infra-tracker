// Package storage defines interfaces and metadata for storing
// original SEC documents and ingestion metadata.

package storage

import (
	"crypto/sha256"
	"fmt"
	"io"
)

// FileMetadata describes a stored file.
type FileMetadata struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

// Store defines the operations required by the ingestion pipeline.
type Store interface {
	Save(key string, data []byte) (FileMetadata, error)
	Inspect(key string) (FileMetadata, error)
	Read(key string) ([]byte, error)
	WriteMetadata(key string, data []byte) error
}

// CalculateChecksum calculates the SHA-256 checksum of data.
func CalculateChecksum(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// ChecksumReader calculates a SHA-256 checksum while reading data.
func ChecksumReader(reader io.Reader) (string, int64, error) {
	hash := sha256.New()

	size, err := io.Copy(hash, reader)
	if err != nil {
		return "", 0, fmt.Errorf("calculate checksum: %w", err)
	}

	return fmt.Sprintf("%x", hash.Sum(nil)), size, nil
}
