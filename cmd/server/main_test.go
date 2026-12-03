package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunHelpReturnsSuccess(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-h"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run(-h) exit code = %d, want 0", code)
	}
	if !strings.Contains(stderr.String(), "-tls-cert") {
		t.Fatalf("help output does not include TLS options:\n%s", stderr.String())
	}
}

func TestRunRequiresTLSCertificate(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("run() exit code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "-tls-cert and -tls-key are required") {
		t.Fatalf("stderr = %q, want missing TLS certificate error", stderr.String())
	}
}
