// macOS-only test fixture. Usage: receiver /path/to/clipory panel|paste|double
// A separate regular AppKit process owns the fullscreen Space and text view.
import AppKit

guard CommandLine.arguments.count == 3, ["panel", "paste", "double"].contains(CommandLine.arguments[2]) else {
    fputs("usage: receiver CLIPORY panel|paste|double\n", stderr)
    exit(2)
}
let binary = URL(fileURLWithPath: CommandLine.arguments[1])
let mode = CommandLine.arguments[2]

final class Receiver: NSObject, NSApplicationDelegate, NSWindowDelegate {
    var window: NSWindow!
    let editor = NSTextView()
    let child = Process()
    let marker = UUID().uuidString
    var saved: [NSPasteboardItem] = []
    var finished = false
    var preserveClipboard = false
    var returnWasPosted = false
    var receiverGotReturn = false
    var returnMonitor: Any?

    func applicationDidFinishLaunching(_ notification: Notification) {
        let mainMenu = NSMenu()
        let appMenuItem = NSMenuItem()
        mainMenu.addItem(appMenuItem)
        appMenuItem.submenu = NSMenu(title: "Clipory receiver")
        let editItem = NSMenuItem()
        mainMenu.addItem(editItem)
        let edit = NSMenu(title: "Edit")
        edit.addItem(withTitle: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        editItem.submenu = edit
        NSApp.mainMenu = mainMenu
        window = NSWindow(contentRect: NSRect(x: 0,y: 0,width: 540,height: 240),
                          styleMask: [.titled, .resizable, .closable], backing: .buffered, defer: false)
        window.title = "Clipory M0 receiver"
        window.delegate = self
        window.contentView = editor
        window.collectionBehavior = [.fullScreenPrimary]
        window.center()
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        window.makeFirstResponder(editor)
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { self.window.toggleFullScreen(nil) }
        DispatchQueue.main.asyncAfter(deadline: .now() + 18) { self.finish("fullscreen/receiver timeout") }
    }
    func windowDidEnterFullScreen(_ notification: Notification) {
        guard NSApp.isActive, window.isKeyWindow else { finish("receiver did not become foreground"); return }
        print("receiver entered native fullscreen; pid=\(ProcessInfo.processInfo.processIdentifier)")
        if mode != "panel" {
            returnMonitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { event in
                if self.returnWasPosted && event.keyCode == 36 { self.receiverGotReturn = true }
                return event
            }
            // Keep all representations in memory and restore only while our
            // marker is current. Never log user clipboard contents.
            preserveClipboard = true
            for item in NSPasteboard.general.pasteboardItems ?? [] {
                if item.types.contains(NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType")) {
                    finish("use a disposable desktop for the paste fixture when private content is present"); return
                }
                let copy = NSPasteboardItem()
                for type in item.types {
                    guard let data = item.data(forType: type), copy.setData(data, forType: type) else {
                        finish("cannot preserve existing clipboard"); return
                    }
                }
                saved.append(copy)
            }
        }
        child.executableURL = binary
        child.arguments = ["-spike",mode == "double" ? "copy" : mode,"-target-pid",String(ProcessInfo.processInfo.processIdentifier),"-marker",marker]
        if mode != "panel" {
            let output = Pipe()
            child.standardOutput = output
            DispatchQueue.global().async {
                let handle = output.fileHandleForReading
                var lines = Data()
                var shortcutPosted = false
                while true {
                    let data = handle.availableData
                    if data.isEmpty { break }
                    lines.append(data)
                    guard let line = String(data: lines, encoding: .utf8) else { continue }
                    if !shortcutPosted && line.contains("M2 shortcut ready:") {
                        shortcutPosted = true
                        DispatchQueue.main.async { self.postKey(49, flags: [.maskAlternate]) }
                    }
                    if line.contains("M2 ready:") {
                        print(line.trimmingCharacters(in: .whitespacesAndNewlines))
                        DispatchQueue.main.async { self.drivePanel() }
                        break
                    }
                }
            }
        }
        child.terminationHandler = { process in
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) {
                guard process.terminationStatus == 0 else {
                    if mode != "panel" {
                        print("manual paste marker available=\(NSPasteboard.general.string(forType: .string) == self.marker), returnPosted=\(self.returnWasPosted), returnReachedReceiver=\(self.receiverGotReturn), receiverKey=\(self.window.isKeyWindow)")
                    }
                    self.finish("probe exited \(process.terminationStatus)")
                    return
                }
                if mode == "double", !self.editor.string.isEmpty || NSPasteboard.general.string(forType: .string) != self.marker {
                    self.finish("panel closed without a copy or pasted into the receiver"); return
                }
                if mode == "paste", self.editor.string != self.marker { self.finish("receiver text mismatch: length=\(self.editor.string.count), editorFocused=\(self.window.firstResponder === self.editor), clipboardMatches=\(NSPasteboard.general.string(forType: .string) == self.marker)"); return }
                self.finish(nil)
            }
        }
        do { try child.run() } catch { finish(error.localizedDescription) }
    }
    func postKey(_ code: CGKeyCode, flags: CGEventFlags = []) {
        guard NSApp.isActive, child.isRunning else { finish("receiver lost activation"); return }
        guard CGPreflightPostEventAccess() else { finish("CGPreflightPostEventAccess() == false"); return }
        for down in [true, false] {
            guard let event = CGEvent(keyboardEventSource: nil, virtualKey: code, keyDown: down) else {
                finish("cannot create keyboard event"); return
            }
            event.flags = flags
            event.post(tap: .cghidEventTap)
            if down { Thread.sleep(forTimeInterval: 0.03) }
        }
    }
    func drivePanel() {
        if mode == "paste" {
            returnWasPosted = true
            postKey(36)
            return
        }
        guard NSApp.isActive, child.isRunning else { finish("receiver lost activation"); return }
        let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
        guard let entry = list.first(where: { ($0[kCGWindowOwnerPID as String] as? Int32) == child.processIdentifier }),
              let bounds = entry[kCGWindowBounds as String] as? [String: CGFloat],
              let x = bounds["X"], let y = bounds["Y"] else { finish("cannot locate visible Clipory window"); return }
        for click in 1...2 {
            for type: CGEventType in [.leftMouseDown, .leftMouseUp] {
                let event = CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: CGPoint(x: x+115, y: y+145), mouseButton: .left)
                event?.setIntegerValueField(.mouseEventClickState, value: Int64(click))
                event?.post(tap: .cghidEventTap)
                Thread.sleep(forTimeInterval: 0.035)
            }
        }

    }
    func finish(_ failure: String?) {
        guard !finished else { return }
        finished = true
        if let returnMonitor { NSEvent.removeMonitor(returnMonitor) }
        if child.isRunning { child.terminate() }
        var error = failure
        if preserveClipboard, NSPasteboard.general.string(forType: .string) == marker {
            NSPasteboard.general.clearContents()
            if !saved.isEmpty && !NSPasteboard.general.writeObjects(saved) { error = "failed to restore clipboard" }
        }
        if let error { fputs(error + "\n", stderr) }
        else if mode == "double" { print("PASS: double click copied the marker and closed the panel without pasting") }
        else { print(mode == "paste" ? "PASS: receiver text matched marker" : "PASS: fullscreen panel") }
        exit(error == nil ? 0 : 1)
    }
}
let app = NSApplication.shared
let receiver = Receiver()
app.delegate = receiver
app.setActivationPolicy(.regular)
app.run()
