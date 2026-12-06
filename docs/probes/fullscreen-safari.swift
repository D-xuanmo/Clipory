// Runs on the disposable macOS CI desktop. Use Safari's actual fullscreen
// window as the target of the panel probe and verify it stays foreground.
import AppKit
import ApplicationServices

enum ProbeError: Error { case missingWindow, fullscreen(AXError), launchFailure, activationLost, panel(Int32) }
func nextRunLoop() { RunLoop.current.run(until:Date().addingTimeInterval(0.1)) }
func window(_ app: AXUIElement) -> AXUIElement? {
    var value:CFTypeRef?
    guard AXUIElementCopyAttributeValue(app,kAXFocusedWindowAttribute as CFString,&value) == .success, let value else {return nil}
    return (value as! AXUIElement)
}
func test() throws {
    guard AXIsProcessTrusted() else {throw ProbeError.fullscreen(.apiDisabled)}
    let opener=Process();opener.executableURL=URL(fileURLWithPath:"/usr/bin/open");opener.arguments=["-a","Safari","about:blank"]
    try opener.run();opener.waitUntilExit();guard opener.terminationStatus==0 else {throw ProbeError.launchFailure}
    let deadline=Date().addingTimeInterval(20)
    var safari:NSRunningApplication?;var safariWindow:AXUIElement?
    while Date()<deadline,safariWindow==nil{
        nextRunLoop();guard let front=NSWorkspace.shared.frontmostApplication, front.bundleIdentifier=="com.apple.Safari" else {continue}
        safari=front;safariWindow=window(AXUIElementCreateApplication(front.processIdentifier))
    }
    guard let safari,let safariWindow else {throw ProbeError.missingWindow}
    let key="AXFullScreen" as CFString
    let result=AXUIElementSetAttributeValue(safariWindow,key,kCFBooleanTrue)
    guard result == .success else {throw ProbeError.fullscreen(result)}
    defer {_ = AXUIElementSetAttributeValue(safariWindow,key,kCFBooleanFalse)}
    var full=false
    while Date()<deadline,!full{
        nextRunLoop();var value:CFTypeRef?
        if AXUIElementCopyAttributeValue(safariWindow,key,&value) == .success{full=(value as? Bool)==true}
    }
    guard full else {throw ProbeError.fullscreen(.cannotComplete)}
    Thread.sleep(forTimeInterval:1)
    let p=Process();p.executableURL=URL(fileURLWithPath:CommandLine.arguments[1]);p.arguments=["-spike","panel","-target-pid",String(safari.processIdentifier)]
    try p.run();p.waitUntilExit();guard p.terminationStatus==0 else {throw ProbeError.panel(p.terminationStatus)}
    guard NSWorkspace.shared.frontmostApplication?.processIdentifier==safari.processIdentifier else {throw ProbeError.activationLost}
    print("PASS: AXFullScreen=true; Safari stayed active at pid \(safari.processIdentifier)")
}
do {try test()}catch{fputs("\(error)\n",stderr);exit(1)}
