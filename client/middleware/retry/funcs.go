package retry

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-orb/go-orb/client"
	"github.com/go-orb/go-orb/util/orberrors"
)

// Always always retry on error.
// WARNING: This will retry on all errors, including business logic errors.
func Always(_ context.Context, _ error, _ *client.CallOptions) (bool, error) {
	return true, nil
}

// OnTimeoutError retries a request on a 408 timeout error, as well as on 503/504 connection errors.
func OnTimeoutError(ctx context.Context, err error, options *client.CallOptions) (bool, error) {
	if err == nil {
		return false, nil
	}

	err = orberrors.From(err)
	if orbe, ok := errors.AsType[*orberrors.Error](err); ok {
		switch orbe.Code {
		// Retry on timeout, not on 500 internal server error, as that is a business
		// logic error that should be handled by the user.
		case http.StatusRequestTimeout:
			return true, nil
		case http.StatusGatewayTimeout:
			fallthrough
		// Retry on connection error: Service Unavailable
		case http.StatusServiceUnavailable:
			timeout := time.After(options.DialTimeout)
			select {
			case <-ctx.Done():
				return false, nil
			case <-timeout:
				return true, nil
			}
		default:
			return false, nil
		}
	}

	return false, nil
}

// OnConnectionError retries a request on a 503/504 connection error.
// This is the default.
func OnConnectionError(ctx context.Context, err error, options *client.CallOptions) (bool, error) {
	if err == nil {
		return false, nil
	}

	err = orberrors.From(err)
	if orbe, ok := errors.AsType[*orberrors.Error](err); ok {
		switch orbe.Code {
		case http.StatusGatewayTimeout:
			fallthrough
		// Retry on connection error: Service Unavailable
		case http.StatusServiceUnavailable:
			timeout := time.After(options.DialTimeout)
			select {
			case <-ctx.Done():
				return false, nil
			case <-timeout:
				return true, nil
			}
		default:
			return false, nil
		}
	}

	return false, nil
}
