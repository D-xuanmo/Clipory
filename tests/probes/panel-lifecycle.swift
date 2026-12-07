// Drives a normal Clipory collector with physical keyboard and mouse events.
// The temporary profile and the separate receiver window belong to this test.
import AppKit

struct Failure: Error, CustomStringConvertible { let description: String; init(_ s: String) { description = s } }
let app = NSApplication.shared
let root = FileManager.default.temporaryDirectory.appendingPathComponent("clipory-lifecycle-" + UUID().uuidString)
let binary = URL(fileURLWithPath: CommandLine.arguments[1])
var child: Process?
func pause(_ duration: TimeInterval) { Thread.sleep(forTimeInterval:duration) }
func receiverIsActive() -> Bool { DispatchQueue.main.sync { app.isActive } }
func wait(_ description: String, until predicate: () -> Bool) throws {
    let deadline = Date().addingTimeInterval(8)
    while Date() < deadline {
        if predicate() { return }
        if let p = child, !p.isRunning { throw Failure("collector exited \(p.terminationStatus) waiting for \(description)") }
        pause(0.04)
    }
    throw Failure("timed out waiting for " + description)
}
func key(_ code: CGKeyCode, flags: CGEventFlags = []) {
    for down in [true, false] {
        let event = CGEvent(keyboardEventSource: nil, virtualKey: code, keyDown: down)
        event?.flags = flags
        event?.post(tap: .cghidEventTap)
    }
}
func mouse(_ type: CGEventType, _ point: CGPoint) {
    CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: point, mouseButton: .left)?.post(tap: .cghidEventTap)
    pause(0.07)
}
func frame() -> CGRect? {
    guard let pid = child?.processIdentifier else { return nil }
    let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
    for row in list where row[kCGWindowOwnerPID as String] as? Int32 == pid {
        guard let b = row[kCGWindowBounds as String] as? [String: CGFloat],
              let x=b["X"], let y=b["Y"], let w=b["Width"], let h=b["Height"], w>400, h>=220 else { continue }
        return CGRect(x:x,y:y,width:w,height:h)
    }
    return nil
}
func start() throws {
    let p=Process(); p.executableURL=binary; p.arguments=["-data-dir",root.path]
    child=p; try p.run()
    try wait("SQLite startup") { FileManager.default.fileExists(atPath:root.appendingPathComponent("clipory.db").path) }
    try wait("visible launch window") { frame() != nil }
    // First launch shows onboarding. On later launches the picker is visible.
    // Bring the independent receiver forward before testing the global chord.
    DispatchQueue.main.sync { app.activate(ignoringOtherApps:true) }
    try wait("receiver active") { receiverIsActive() }
}
func stop() {
    if let p=child, p.isRunning {p.terminate();p.waitUntilExit()}
    child=nil
}
func show() throws -> CGRect {
    let height: CGFloat = 328
    if frame()?.height == height {
        key(49,flags:[.maskAlternate]);try wait("shortcut hid panel"){frame()==nil}
    }
    key(49,flags:[.maskAlternate])
    try wait("panel height \(height)") { frame()?.height == height }
    pause(0.35)
    guard let r=frame(),r.height==height,receiverIsActive() else {throw Failure("unstable panel or receiver activation")}
    return r
}
func test() throws {
    guard CGPreflightPostEventAccess() else {throw Failure("CGPreflightPostEventAccess() == false")}
    try FileManager.default.createDirectory(at:root,withIntermediateDirectories:true)
    defer { stop(); try? FileManager.default.removeItem(at:root) }
    try wait("active receiver") { receiverIsActive() }
    try start()
    let r=try show()
    let point=CGPoint(x:r.midX,y:r.minY+2)
    mouse(.leftMouseDown,point)
    for delta in stride(from:8,through:64,by:8){mouse(.leftMouseDragged,CGPoint(x:point.x,y:point.y-CGFloat(delta)))}
    mouse(.leftMouseUp,CGPoint(x:point.x,y:point.y-64))
    pause(0.2)
    guard frame() == r else { throw Failure("dragging the top edge changed the panel bounds") }
    key(53);try wait("Escape to hide"){frame()==nil}
    stop();try start()
    let restored=try show()
    let outside=CGPoint(x:restored.midX,y:restored.minY-32)
    mouse(.leftMouseDown,outside);mouse(.leftMouseUp,outside)
    try wait("blur to hide"){frame()==nil}
    print("PASS: global shortcut, fixed panel size, Escape, restart and outside click")

}
final class Receiver:NSObject,NSApplicationDelegate {
    var window:NSWindow!
    func applicationDidFinishLaunching(_ notification:Notification){
        let rect=NSScreen.main!.visibleFrame.insetBy(dx:32,dy:32)
        window=NSWindow(contentRect:rect,styleMask:[.titled,.resizable],backing:.buffered,defer:false)
        window.title="Clipory lifecycle receiver"
        app.activate(ignoringOtherApps:true)
        window.makeKeyAndOrderFront(nil)
        DispatchQueue.global().async {
            do {try test();exit(0)} catch {fputs("\(error)\n",stderr);exit(1)}
        }
    }
}
let receiver=Receiver()
app.delegate=receiver
app.setActivationPolicy(.regular)
app.run()
