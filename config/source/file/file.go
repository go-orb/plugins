// Package file is the file source for orb/config.
package file

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/go-orb/go-orb/codecs"
	"github.com/go-orb/go-orb/config"
	"github.com/go-orb/go-orb/config/source"
	"github.com/go-orb/go-orb/log"
)

// Source is the file source for config.
type Source struct {
	codecs codecs.Resolver
}

// New creates a new file source for config using the given codec resolver.
func New(codecResolver codecs.Resolver) source.Source {
	return &Source{codecs: codecResolver}
}

// Schemes returns the supported schemes for this source.
func (s *Source) Schemes() []string {
	return []string{"", "file"}
}

// String returns the name of the source.
func (s *Source) String() string {
	return "file"
}

func (s *Source) Read(u *url.URL) (map[string]any, error) {
	// Handle base64-encoded content from URL parameter.
	if b64Param := u.Query().Get("base64"); b64Param != "" {
		return s.readFromBase64(u.Path, b64Param)
	}

	// Handle regular file path.
	return s.readFromFile(u.Host + u.Path)
}

// readFromBase64 reads config from a base64-encoded string.
func (s *Source) readFromBase64(path, b64Content string) (map[string]any, error) {
	result := map[string]any{}

	// Get marshaler for file extension.
	marshaler := s.getMarshaler(path)
	if marshaler == nil {
		return nil, config.ErrCodecNotFound
	}

	// Decode base64 content.
	data, err := base64.URLEncoding.DecodeString(b64Content)
	if err != nil {
		return nil, fmt.Errorf("failed to decode base64 config: %w", err)
	}

	// Unmarshal the data.
	err = marshaler.Unmarshal(data, &result)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal base64 config: %w", err)
	}

	return result, nil
}

// readFromFile reads config from a filesystem path.
func (s *Source) readFromFile(path string) (map[string]any, error) {
	result := map[string]any{}
	cleanPath := filepath.Clean(path)

	// Check if file exists
	_, err := os.Stat(cleanPath) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("%w: %w", config.ErrFileNotFound, err)
	}

	// Get marshaler for file extension.
	marshaler := s.getMarshaler(cleanPath)
	if marshaler == nil {
		return nil, config.ErrCodecNotFound
	}

	// Open and read the file.
	fh, err := os.Open(cleanPath) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("failed to open config file: %w", err)
	}

	defer func() {
		err := fh.Close()
		if err != nil {
			log.Error("failed to close config file", "path", path, "error", err)
		}
	}()

	// Decode the file content.
	err = marshaler.NewDecoder(fh).Decode(&result)
	if err != nil {
		return nil, fmt.Errorf("failed to decode config file: %w", err)
	}

	return result, nil
}

// getMarshaler finds an appropriate marshaler for the given file path based on extension.
func (s *Source) getMarshaler(path string) codecs.Marshaler {
	if s.codecs == nil {
		return nil
	}

	m, err := s.codecs.GetExt(filepath.Ext(path))
	if err != nil {
		return nil
	}

	return m
}
