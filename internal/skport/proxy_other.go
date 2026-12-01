//go:build !windows && !darwin

package skport

import (
	"net/http"
	"net/url"
)

func resolveOSProxy(_ *http.Request) (*url.URL, error) {
	return nil, nil
}
