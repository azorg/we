// File: "main_test.go"

package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRunFlagsAndVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), []string{"--version"}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(out.String(), "we-mcp-chromium ") {
		t.Fatalf("--version: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run(context.Background(), []string{"--help"}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(errOut.String(), "Usage:") {
		t.Fatalf("--help: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run(context.Background(), []string{"--headless", "--visible"}, strings.NewReader(""), &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "cannot be combined") {
		t.Fatalf("headless+visible: code=%d err=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run(context.Background(), []string{"--port", "70000"}, strings.NewReader(""), &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "--port") {
		t.Fatalf("bad port: code=%d err=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run(context.Background(), []string{"extra"}, strings.NewReader(""), &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "unexpected argument") {
		t.Fatalf("extra arg: code=%d err=%q", code, errOut.String())
	}
}

// EOF: "main_test.go"
