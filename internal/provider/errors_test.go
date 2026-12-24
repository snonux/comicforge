package provider

import (
	"errors"
	"fmt"
	"testing"
)

func TestClassifyHTTPStatus(t *testing.T) {
	t.Parallel()

	base := errors.New("api failure")
	for status, permanent := range map[int]bool{
		400: true, 401: true, 402: true, 403: true, 404: true, 422: true,
		0: false, 408: false, 409: false, 429: false, 500: false, 503: false,
	} {
		err := fmt.Errorf("wrapped: %w", ClassifyHTTPStatus(status, base))
		if got := IsPermanent(err); got != permanent {
			t.Errorf("status %d permanent = %t, want %t", status, got, permanent)
		}
		if !errors.Is(err, base) {
			t.Errorf("status %d lost the original error", status)
		}
	}
	if Permanent(nil) != nil || IsPermanent(nil) {
		t.Error("nil must stay nil and retryable")
	}
}
