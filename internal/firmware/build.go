package firmware

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Pinned QMK source. The layout data in internal/layout comes from this commit.
const (
	QMKRepo   = "https://github.com/qmk/qmk_firmware.git"
	QMKCommit = "aae819773be7a98e53e99aaa4a5fcb878fab2c43"
)

// STM32 DFU bootloader USB ID.
const dfuID = "0483:df11"

// Builder builds firmware in a cached QMK tree.
type Builder struct {
	Dir      string    // QMK checkout
	Keyboard string    // QMK keyboard target, e.g. keychron/q3/iso_encoder
	Out      io.Writer // command output
}

// DefaultDir returns the default QMK checkout location.
func DefaultDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = filepath.Join(os.TempDir(), "cache")
	}
	return filepath.Join(dir, "keychron", "qmk_firmware")
}

func (b *Builder) run(dir, name string, args ...string) error {
	fmt.Fprintf(b.Out, "$ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = b.Out, b.Out
	cmd.Env = append(os.Environ(), "QMK_HOME="+b.Dir)
	return cmd.Run()
}

func (b *Builder) head() string {
	out, err := exec.Command("git", "-C", b.Dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Ensure makes sure the QMK tree exists at the pinned commit with submodules.
func (b *Builder) Ensure() error {
	if b.head() == QMKCommit {
		return nil
	}
	if _, err := os.Stat(filepath.Join(b.Dir, ".git")); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(b.Dir, 0o755); err != nil {
			return err
		}
		if err := b.run(b.Dir, "git", "init", "-q"); err != nil {
			return err
		}
		if err := b.run(b.Dir, "git", "remote", "add", "origin", QMKRepo); err != nil {
			return err
		}
	}
	steps := [][]string{
		{"fetch", "--depth", "1", "origin", QMKCommit},
		{"checkout", "-q", "--force", QMKCommit},
		{"submodule", "update", "--init", "--recursive", "--depth", "1"},
	}
	for _, s := range steps {
		if err := b.run(b.Dir, "git", s...); err != nil {
			return fmt.Errorf("prepare QMK tree: %w", err)
		}
	}
	return nil
}

// Build copies the keymap files in keymapDir into the QMK tree, compiles,
// and returns the path of the firmware binary copied to outDir.
func (b *Builder) Build(keymapDir, outDir string) (string, error) {
	if err := b.Ensure(); err != nil {
		return "", err
	}
	dst := filepath.Join(b.Dir, "keyboards", b.Keyboard, "keymaps", KeymapName)
	if err := os.RemoveAll(dst); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(keymapDir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(keymapDir, e.Name()))
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), data, 0o644); err != nil {
			return "", err
		}
	}
	if err := b.run(b.Dir, "make", fmt.Sprintf("%s:%s", b.Keyboard, KeymapName)); err != nil {
		return "", fmt.Errorf("build failed: %w", err)
	}
	name := strings.ReplaceAll(b.Keyboard, "/", "_") + "_" + KeymapName + ".bin"
	data, err := os.ReadFile(filepath.Join(b.Dir, name))
	if err != nil {
		return "", fmt.Errorf("firmware not found: %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	out := filepath.Join(outDir, name)
	return out, os.WriteFile(out, data, 0o644)
}

// InBootloader reports whether a device is in STM32 DFU mode.
func InBootloader() bool {
	out, _ := exec.Command("dfu-util", "-l").CombinedOutput()
	return strings.Contains(strings.ToLower(string(out)), "["+dfuID+"]")
}

// Flash waits up to wait for the keyboard to enter the bootloader, then
// writes bin with dfu-util and restarts the keyboard.
func Flash(bin string, wait time.Duration, out io.Writer) error {
	if _, err := os.Stat(bin); err != nil {
		return err
	}
	if !InBootloader() {
		fmt.Fprintln(out, "Put the keyboard in bootloader mode: unplug it, hold Esc and plug it back in")
		fmt.Fprintln(out, "(or press the reset button under the space bar). Waiting...")
		deadline := time.Now().Add(wait)
		for !InBootloader() {
			if time.Now().After(deadline) {
				return fmt.Errorf("no keyboard in bootloader mode (%s) after %s", dfuID, wait)
			}
			time.Sleep(time.Second)
		}
	}
	fmt.Fprintln(out, "Bootloader found, flashing", bin)
	cmd := exec.Command("dfu-util", "-a", "0", "-d", dfuID, "-s", "0x08000000:leave", "-D", bin)
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		// dfu-util often exits non-zero after :leave even though flashing worked.
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 74 {
			return nil
		}
		return fmt.Errorf("dfu-util: %w", err)
	}
	return nil
}

// flashedFile records FirmwareOnly of the last flashed config.
const flashedFile = "dist/flashed.txt"

// RecordFlash stores the firmware-only settings of the flashed config.
func RecordFlash(firmwareOnly string) error {
	if err := os.MkdirAll(filepath.Dir(flashedFile), 0o755); err != nil {
		return err
	}
	return os.WriteFile(flashedFile, []byte(firmwareOnly), 0o644)
}

// NeedsFlash reports whether firmware-only settings differ from the last
// flash, with a reason. Without a record, it reports true only when the
// config uses firmware-only features.
func NeedsFlash(firmwareOnly string, usesFirmwareFeatures bool) (bool, string) {
	// usesFirmwareFeatures: the config has tap dances or lighting.
	data, err := os.ReadFile(flashedFile)
	if err != nil {
		if usesFirmwareFeatures {
			return true, "no record of the last flash; tap dances only work after 'keychron flash'"
		}
		return false, ""
	}
	if string(data) != firmwareOnly {
		return true, "tap dances, lighting or the layer count changed since the last flash; run 'keychron flash' for them to work"
	}
	return false, ""
}
