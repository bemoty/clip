import AppKit

let pb = NSPasteboard.general
pb.clearContents()
pb.writeObjects(CommandLine.arguments.dropFirst().map { path -> NSPasteboardItem in
	let reference = NSURL(fileURLWithPath: path).perform(Selector(("fileReferenceURL")))!.takeUnretainedValue() as! NSURL
	let item = NSPasteboardItem()
	item.setString(reference.absoluteString!, forType: .fileURL)
	return item
})
