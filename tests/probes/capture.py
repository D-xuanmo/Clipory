"""Exercise the shipping collector and -dump on a disposable desktop."""
import json
import pathlib
import subprocess
import sys
import tempfile
import time
import uuid

binary = pathlib.Path(sys.argv[1]).resolve()
windows = sys.platform == "win32"


def copy(text, concealed=False):
    if windows:
        script = (
            "Add-Type -AssemblyName System.Windows.Forms;"
            "$d=New-Object Windows.Forms.DataObject;"
            "$d.SetText($env:CLIPORY_TEST_TEXT);"
            + ("$d.SetData('ExcludeClipboardContentFromMonitorProcessing',[byte[]](1,0,0,0));" if concealed else "")
            + "[Windows.Forms.Clipboard]::SetDataObject($d,$true)"
        )
        import os
        subprocess.run(["powershell", "-STA", "-NoProfile", "-Command", script],
                       env={**os.environ, "CLIPORY_TEST_TEXT": text}, check=True)
    elif concealed:
        subprocess.run(["swift", "-e", """
import AppKit
let pb = NSPasteboard.general
let item = NSPasteboardItem()
item.setString(CommandLine.arguments[1], forType: .string)
item.setData(Data(), forType: .init("org.nspasteboard.ConcealedType"))
pb.clearContents()
if !pb.writeObjects([item]) { exit(1) }
""", text], check=True)
    else:
        subprocess.run(["pbcopy"], input=text.encode(), check=True)


def eventually(check, reason):
    until = time.monotonic() + 15
    while time.monotonic() < until:
        if check():
            return
        if collector.poll() is not None:
            raise RuntimeError(f"collector exited {collector.returncode}: {log.read_text()}")
        time.sleep(0.1)
    raise RuntimeError(f"{reason}: {log.read_text()}")


with tempfile.TemporaryDirectory() as temp:
    base = pathlib.Path(temp)
    log = base / "collector.log"
    args = [str(binary), "-data-dir", str(base / "data")]
    token = uuid.uuid4().hex
    with log.open("w") as output:
        collector = subprocess.Popen(args, stdout=output, stderr=output)
        try:
            eventually(lambda: "clipboard monitor ready" in log.read_text(),
                       "monitor did not become ready")

            def records():
                return json.loads(subprocess.check_output([*args, "-dump"]))

            def count(text):
                return sum(row["use_count"] for row in records() if row["content"] == text)

            copy(token)
            eventually(lambda: count(token) == 1, "ordinary text missing")
            copy(token)
            eventually(lambda: count(token) == 2, "repeat missing")
            assert len([r for r in records() if r["content"] == token]) == 1
            copy("private-" + token, concealed=True)
            time.sleep(0.8)
            own = "writeback-" + token
            subprocess.run([str(binary), "-spike", "write-clipboard", "-marker", own], check=True)
            time.sleep(0.8)
            assert count(own) == 0, "Clipory captured its own writeback"
            copy(own)
            eventually(lambda: count(own) == 1, "external re-copy of writeback missing")
            copy("final-" + token)
            eventually(lambda: count("final-" + token) == 1, "final change missing")
            assert count("private-" + token) == 0
            result = json.loads(subprocess.check_output([*args, "-search", token[9:16]]))
            assert {row["content"] for row in result} == {token, own, "final-" + token}
            print("PASS: OS change -> capture -> SQLite -> dump/search; duplicate count=2; concealed rows=0; self-write rows=0; external re-copy=1")
        finally:
            collector.terminate()
            try:
                collector.wait(timeout=5)
            except subprocess.TimeoutExpired:
                collector.kill()
                collector.wait()
