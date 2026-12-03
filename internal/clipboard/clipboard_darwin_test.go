//go:build darwin

package clipboard

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const setClipboardAttempts = 5

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func setClipboard(t *testing.T, script string) {
	t.Helper()
	for range setClipboardAttempts {
		if out, err := exec.Command("osascript", "-e", script).CombinedOutput(); err != nil {
			t.Fatalf("osascript: %v: %s", err, out)
		}
		info, err := exec.Command("osascript", "-e", "clipboard info").Output()
		if err != nil {
			t.Fatal(err)
		}
		if len(bytes.TrimSpace(info)) > 0 {
			return
		}
	}
	t.Fatal("clipboard stayed empty after setting it")
}

func setClipboardFiles(t *testing.T, paths ...string) {
	t.Helper()
	if _, err := exec.LookPath("swift"); err != nil {
		t.Skip("swift not installed")
	}
	args := append([]string{filepath.Join("testdata", "set_clipboard_files.swift")}, paths...)
	if out, err := exec.Command("swift", args...).CombinedOutput(); err != nil {
		t.Fatalf("swift: %v: %s", err, out)
	}
}

func writeTempFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func encodePNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func mustRead(t *testing.T) Content {
	t.Helper()
	content, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestReadClipboardText(t *testing.T) {
	if err := Write("hello clip"); err != nil {
		t.Fatal(err)
	}

	got := mustRead(t)
	if string(got.Data) != "hello clip" || got.MIMEType != "text/plain; charset=utf-8" {
		t.Fatalf("got %q, %q", got.Data, got.MIMEType)
	}
}

func TestWriteClipboardIsReadableByPbpaste(t *testing.T) {
	const want = "héllo wörld 日本"
	if err := Write(want); err != nil {
		t.Fatal(err)
	}

	got, err := exec.Command("pbpaste").Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("pbpaste returned %q, want %q", got, want)
	}
}

func TestReadClipboardPNG(t *testing.T) {
	want := encodePNG(t)
	path := writeTempFile(t, "in.png", want)
	setClipboard(t, `set the clipboard to (read (POSIX file "`+path+`") as «class PNGf»)`)

	got := mustRead(t)
	if got.MIMEType != "image/png" || !bytes.Equal(got.Data, want) {
		t.Fatalf("mime %q, got %d bytes, want %d identical bytes", got.MIMEType, len(got.Data), len(want))
	}
}

func TestReadClipboardTIFFIsConvertedToPNG(t *testing.T) {
	pngPath := writeTempFile(t, "in.png", encodePNG(t))
	tiffPath := filepath.Join(t.TempDir(), "in.tiff")
	if out, err := exec.Command("sips", "-s", "format", "tiff", pngPath, "--out", tiffPath).CombinedOutput(); err != nil {
		t.Fatalf("sips: %v: %s", err, out)
	}
	setClipboard(t, `set the clipboard to (read (POSIX file "`+tiffPath+`") as «class TIFF»)`)

	got := mustRead(t)
	if got.MIMEType != "image/png" || !bytes.HasPrefix(got.Data, pngMagic) {
		t.Fatalf("mime %q, prefix % x", got.MIMEType, got.Data[:min(len(pngMagic), len(got.Data))])
	}
}

func TestReadClipboardFileUploadsContents(t *testing.T) {
	path := writeTempFile(t, "my file.txt", []byte("file body"))
	setClipboardFiles(t, path)

	got := mustRead(t)
	if string(got.Data) != "file body" || got.MIMEType != "" {
		t.Fatalf("got %q, %q", got.Data, got.MIMEType)
	}
}

func TestReadClipboardMultipleFilesIsAnError(t *testing.T) {
	first := writeTempFile(t, "a.txt", []byte("a"))
	second := writeTempFile(t, "b.txt", []byte("b"))
	setClipboardFiles(t, first, second)

	if _, err := Read(); !errors.Is(err, ErrMultipleFiles) {
		t.Fatalf("got error %v, want ErrMultipleFiles", err)
	}
}

func TestReadEmptyClipboardIsErrEmpty(t *testing.T) {
	if err := exec.Command("pbcopy").Run(); err != nil {
		t.Fatal(err)
	}

	if _, err := Read(); !errors.Is(err, ErrEmpty) {
		t.Fatalf("got error %v, want ErrEmpty", err)
	}
}
