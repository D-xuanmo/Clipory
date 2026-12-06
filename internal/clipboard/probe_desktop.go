//go:build windows || linux

package clipboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// The Windows and Linux probes run on a disposable interactive desktop.
// They own the clipboard for this test and require it to be empty.
func Probe() error {
	if len(mygo.Clipboard.Formats()) != 0 {
		return errors.New("clipboard in use; run the probe on a fresh test desktop")
	}
	defer mygo.Clipboard.Clear()
	for _, test := range probeCases() {
		if err := mygo.Clipboard.Write(test.data, mygo.ClipboardOptions{Concealed: test.concealed}); err != nil {
			return err
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		peer := exec.CommandContext(ctx, exe, "-spike", "read-clipboard")
		output, err := peer.Output()
		cancel()
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				return fmt.Errorf("clipboard peer: %w: %s", err, exit.Stderr)
			}
			return err
		}
		want := "ordinary text matched\n"
		if test.wantExcluded {
			want = "filtered\n"
		}
		if string(output) != want {
			return fmt.Errorf("%s: unexpected peer result %q", test.label, output)
		}
		fmt.Printf("%s: %s", test.label, output)
	}
	return nil
}

const marker = "Clipory M0"

type probeCase struct {
	label                   string
	data                    transfer.Data
	concealed, wantExcluded bool
}

// ReadFixture checks policy in another process, before requesting text.
func ReadFixture() error {
	hidden, err := excluded()
	if err != nil {
		return err
	}
	if hidden {
		fmt.Println("filtered")
		return nil
	}
	b, err := mygo.Clipboard.ReadFormat(transfer.Text)
	if err != nil {
		return err
	}
	if string(b) != marker {
		return errors.New("fixture text mismatch")
	}
	fmt.Println("ordinary text matched")
	return nil
}
