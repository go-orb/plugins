// Package header implements header manipulation utilities
package header

import (
	"mime"
	"strings"

	"github.com/go-orb/go-orb/codecs"

	"github.com/go-orb/plugins/server/http/headers"
)

// GetContentType parses the content type from the header value.
func GetContentType(header string) (string, error) {
	ct, _, err := mime.ParseMediaType(header)
	if err != nil {
		return "", err
	}

	return ct, nil
}

// GetAcceptType parses the Accept header and checks against the available codecs
// to find a matching content type.
func GetAcceptType(codecResolver codecs.Resolver, acceptHeader string, contentType string) string {
	accept := contentType

	// If request used Form content type, return JSON instead of form.
	if accept == headers.FormContentType {
		accept = headers.JSONContentType
	}

	if codecResolver == nil {
		return accept
	}

	// If explicitly asked for a specific content type, use that
	acceptSlice := strings.SplitSeq(acceptHeader, ",")
	for acceptType := range acceptSlice {
		ct, _, err := mime.ParseMediaType(acceptType)
		if err != nil {
			continue
		}

		// Check if we have a codec for the content type
		_, err = codecResolver.GetMime(ct)
		if err == nil {
			accept = ct
			break
		}
	}

	return accept
}
