// Package clipboard reads the system clipboard for upload and writes text back to it.
package clipboard

import "errors"

const (
	mimePNG  = "image/png"
	mimeText = "text/plain; charset=utf-8"
)

var ErrEmpty = errors.New("clipboard is empty, nothing to upload")

// Content is what the clipboard held. An empty MIMEType means the type is unknown and must be detected from Data.
type Content struct {
	Data     []byte
	MIMEType string
}

// Read returns the clipboard content, preferring a copied file, then an image, then text.
func Read() (Content, error) {
	data, mimeType, err := read()
	if err != nil {
		return Content{}, err
	}
	return Content{Data: data, MIMEType: mimeType}, nil
}

// Write replaces the clipboard content with text.
func Write(text string) error {
	return write(text)
}
