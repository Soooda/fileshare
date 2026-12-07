package main

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUploadPageProgressAndCSP(t *testing.T) {
	server, uploadPath, _ := newUploadTestServer(t, 100, 10, 1000)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, uploadPath, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload page status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{
		`method="post"`,
		`enctype="multipart/form-data"`,
		`id="folder"`,
		`webkitdirectory`,
		`<progress id="upload-progress"`,
		`role="status"`,
		`role="alert"`,
		`<noscript>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("upload page missing %q", want)
		}
	}

	start := strings.Index(body, "<script>")
	end := strings.LastIndex(body, "</script>")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("upload page script not found")
	}
	script := body[start+len("<script>") : end]
	if script != uploadScript {
		t.Fatal("rendered script does not match the CSP-hashed script constant")
	}
	sum := sha256.Sum256([]byte(script))
	hash := base64.StdEncoding.EncodeToString(sum[:])
	csp := recorder.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'sha256-"+hash+"'") {
		t.Fatalf("CSP does not contain the rendered script hash: %q", csp)
	}
	if !strings.Contains(csp, "connect-src 'self'") {
		t.Fatalf("CSP missing same-origin XHR permission: %q", csp)
	}
	if strings.Contains(csp, "script-src 'unsafe-inline'") {
		t.Fatalf("CSP allows unsafe inline scripts: %q", csp)
	}
}
