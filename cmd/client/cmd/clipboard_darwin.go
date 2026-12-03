//go:build darwin

package cmd

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Selectors and type identifiers: https://developer.apple.com/documentation/appkit/nspasteboard
// and https://developer.apple.com/documentation/appkit/nsbitmapimagerep
const (
	appKitPath = "/System/Library/Frameworks/AppKit.framework/AppKit"

	utiFileURL = "public.file-url"
	utiPNG     = "public.png"
	utiTIFF    = "public.tiff"
	utiText    = "public.utf8-plain-text"

	bitmapFileTypePNG uint = 4

	nilID objc.ID = 0
)

var (
	selAlloc                   = objc.RegisterName("alloc")
	selInit                    = objc.RegisterName("init")
	selDrain                   = objc.RegisterName("drain")
	selGeneralPasteboard       = objc.RegisterName("generalPasteboard")
	selClearContents           = objc.RegisterName("clearContents")
	selSetStringForType        = objc.RegisterName("setString:forType:")
	selPasteboardItems         = objc.RegisterName("pasteboardItems")
	selCount                   = objc.RegisterName("count")
	selObjectAtIndex           = objc.RegisterName("objectAtIndex:")
	selStringForType           = objc.RegisterName("stringForType:")
	selDataForType             = objc.RegisterName("dataForType:")
	selStringWithUTF8String    = objc.RegisterName("stringWithUTF8String:")
	selURLWithString           = objc.RegisterName("URLWithString:")
	selFilePathURL             = objc.RegisterName("filePathURL")
	selPath                    = objc.RegisterName("path")
	selUTF8String              = objc.RegisterName("UTF8String")
	selLength                  = objc.RegisterName("length")
	selGetBytesLength          = objc.RegisterName("getBytes:length:")
	selImageRepWithData        = objc.RegisterName("imageRepWithData:")
	selDataWithBytesLength     = objc.RegisterName("dataWithBytes:length:")
	selRepresentationUsingType = objc.RegisterName("representationUsingType:properties:")
)

type pasteboard objc.ID

func newNSString(s string) objc.ID {
	b := append([]byte(s), 0)
	return objc.ID(objc.GetClass("NSString")).Send(selStringWithUTF8String, unsafe.Pointer(unsafe.SliceData(b)))
}

func goString(s objc.ID) string {
	if s == nilID {
		return ""
	}
	return objc.Send[string](s, selUTF8String)
}

func newNSData(b []byte) objc.ID {
	return objc.ID(objc.GetClass("NSData")).Send(selDataWithBytesLength, unsafe.Pointer(unsafe.SliceData(b)), uint(len(b)))
}

func goBytes(d objc.ID) []byte {
	if d == nilID {
		return nil
	}
	n := objc.Send[uint](d, selLength)
	if n == 0 {
		return nil
	}
	buf := make([]byte, n)
	d.Send(selGetBytesLength, unsafe.Pointer(unsafe.SliceData(buf)), n)
	return buf
}

// Finder writes file reference URLs (file:///.file/id=...) that only Foundation can resolve to a path.
func pathFromFileURL(raw string) string {
	u := objc.ID(objc.GetClass("NSURL")).Send(selURLWithString, newNSString(raw))
	return goString(u.Send(selFilePathURL).Send(selPath))
}

func tiffToPNG(tiff []byte) ([]byte, error) {
	rep := objc.ID(objc.GetClass("NSBitmapImageRep")).Send(selImageRepWithData, newNSData(tiff))
	if rep == nilID {
		return nil, fmt.Errorf("clipboard image is not valid TIFF")
	}
	png := goBytes(rep.Send(selRepresentationUsingType, bitmapFileTypePNG, nilID))
	if png == nil {
		return nil, fmt.Errorf("convert clipboard image to PNG failed")
	}
	return png, nil
}

func openPasteboard() (pasteboard, func(), error) {
	runtime.LockOSThread()

	if _, err := purego.Dlopen(appKitPath, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		runtime.UnlockOSThread()
		return 0, nil, fmt.Errorf("load AppKit: %w", err)
	}
	// Without a pool, autoreleased objects leak on this thread (about 15 MB per 6 MB TIFF read)
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(selAlloc).Send(selInit)
	release := func() {
		pool.Send(selDrain)
		runtime.UnlockOSThread()
	}

	return pasteboard(objc.ID(objc.GetClass("NSPasteboard")).Send(selGeneralPasteboard)), release, nil
}

func (pb pasteboard) send(sel objc.SEL, args ...any) objc.ID {
	return objc.ID(pb).Send(sel, args...)
}

func (pb pasteboard) dataFor(uti string) []byte {
	return goBytes(pb.send(selDataForType, newNSString(uti)))
}

func (pb pasteboard) stringFor(uti string) string {
	return goString(pb.send(selStringForType, newNSString(uti)))
}

func (pb pasteboard) filePaths() []string {
	items := pb.send(selPasteboardItems)
	count := objc.Send[int](items, selCount)

	var paths []string
	for i := range count {
		item := items.Send(selObjectAtIndex, i)
		raw := goString(item.Send(selStringForType, newNSString(utiFileURL)))
		if raw == "" {
			continue
		}
		if path := pathFromFileURL(raw); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

func (pb pasteboard) read() ([]byte, string, error) {
	// a file takes precedence over any image or text flavors on the same pasteboard
	if paths := pb.filePaths(); len(paths) > 0 {
		data, err := resolveFile(paths)
		if err != nil {
			return nil, "", err
		}
		return data, "", nil
	}

	if png := pb.dataFor(utiPNG); png != nil {
		return png, mimePNG, nil
	}

	if tiff := pb.dataFor(utiTIFF); tiff != nil {
		png, err := tiffToPNG(tiff)
		if err != nil {
			return nil, "", err
		}
		return png, mimePNG, nil
	}

	if text := pb.stringFor(utiText); text != "" {
		return []byte(text), mimeText, nil
	}

	return nil, "", fmt.Errorf("clipboard is empty, nothing to upload")
}

func (pb pasteboard) write(s string) error {
	pb.send(selClearContents)
	if !objc.Send[bool](objc.ID(pb), selSetStringForType, newNSString(s), newNSString(utiText)) {
		return fmt.Errorf("clipboard write failed")
	}
	return nil
}

func readClipboard() ([]byte, string, error) {
	pb, release, err := openPasteboard()
	if err != nil {
		return nil, "", err
	}
	defer release()

	return pb.read()
}

func writeClipboard(s string) error {
	pb, release, err := openPasteboard()
	if err != nil {
		return err
	}
	defer release()

	return pb.write(s)
}
