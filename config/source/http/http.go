// Package http provides the http source for the config.
package http

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	"github.com/go-orb/go-orb/codecs"
	"github.com/go-orb/go-orb/config/source"
	"github.com/go-orb/go-orb/log"
)

// Source is the http source for config.
type Source struct {
	codecs codecs.Resolver
}

// New creates a new http source for config using the given codec resolver.
func New(codecResolver codecs.Resolver) source.Source {
	return &Source{codecs: codecResolver}
}

// Schemes returns the supported schemes for this source.
func (s *Source) Schemes() []string {
	return []string{"http", "https"}
}

// String returns the name of the source.
func (s *Source) String() string {
	return "http"
}

func (s *Source) Read(myURL *url.URL) (map[string]any, error) {
	if s.codecs == nil {
		return nil, codecs.ErrNoFileMarshaler
	}

	decoder, err := s.codecs.GetExt(filepath.Ext(myURL.Path))
	if err != nil {
		return nil, codecs.ErrNoFileMarshaler
	}

	// Download the file
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*30)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, myURL.String(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}

	defer func() {
		err := resp.Body.Close()
		if err != nil {
			log.Error("Error while closing the body", "url", myURL.String(), "error", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		_, err = io.Copy(io.Discard, resp.Body)
		if err != nil {
			log.Error("Error while closing the body", "url", myURL.String(), "error", err)
		}

		return nil, fmt.Errorf("bad response status code '%d', status text: %s", resp.StatusCode, resp.Status)
	}

	result := map[string]any{}

	err = decoder.NewDecoder(resp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return result, nil
}
