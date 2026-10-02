package service

import (
	"net/url"

	"github.com/plastic-chain/backend/pkg/errcode"
)

// validateMediaURL enforces the http/https allow-list for externally hosted
// media (producer certification logo & factory-tour video, CO-3). An empty
// string is accepted (means "no media" — the UI simply hides the element).
// Any non-empty value must parse as a URL whose scheme is http or https;
// otherwise errcode.ErrInvalidParam is returned so the caller can reject the
// write. No third-party dependency — only the standard library net/url.
func validateMediaURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return errcode.ErrInvalidParam
	}
	return nil
}
