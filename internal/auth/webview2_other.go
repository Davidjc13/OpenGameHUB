//go:build !windows

package auth

import "errors"

// FindEmbeddedWebViewDLL is only supported on Windows.
func FindEmbeddedWebViewDLL() (string, error) {
	return "", errors.New("WebView2 OAuth host is only supported on Windows")
}

func runAuthWindow(title, startURL, profileDir string, session *CaptureSession) error {
	return errors.New("WebView2 OAuth host is only supported on Windows")
}
