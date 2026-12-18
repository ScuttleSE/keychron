// Command keychron manages configurations for Keychron QMK keyboards.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ScuttleSE/keychron/internal/board"
	"github.com/ScuttleSE/keychron/internal/config"
	"github.com/ScuttleSE/keychron/internal/diff"
	"github.com/ScuttleSE/keychron/internal/firmware"
	"github.com/ScuttleSE/keychron/internal/tui"
	"github.com/ScuttleSE/keychron/internal/via"
	"github.com/ScuttleSE/keychron/internal/window"
)

const usage = `usage: keychron <command> [flags]

commands:
  tui       edit the layout in a window (default; -terminal for the terminal)
  init      write the default configuration to keyboard.yaml
  validate  check keyboard.yaml for errors
  show      print each layer as text
  info      show the connected keyboard (VIA)
  pull      read the keymap from the keyboard into a file
  push      write keyboard.yaml to the keyboard over USB, without flashing
  diff      show changes: keyboard.yaml vs git HEAD, a revision (diff REV) or the keyboard (diff -board)
  generate  write the QMK keymap (keymap.c, rules.mk, config.h) to dist/keymap
  build     generate and compile the firmware into dist/
  flash     build, then flash the keyboard (asks for bootloader mode)
`

func main() {
	cmd, args := "tui", os.Args[1:]
	if len(os.Args) > 1 && os.Args[1][0] != '-' {
		cmd, args = os.Args[1], os.Args[2:]
	}
	var err error
	switch cmd {
	case "init":
		err = runInit(args)
	case "validate":
		err = runValidate(args)
	case "tui":
		err = runTUI(args)
	case "generate":
		err = runGenerate(args)
	case "build":
		_, err = runBuild(args)
	case "flash":
		err = runFlash(args)
	case "pull":
		err = runPull(args)
	case "push":
		err = runPush(args)
	case "diff":
		err = runDiff(args)
	case "info":
		err = runInfo()
	case "show":
		err = runShow(args)
	case "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func fileFlag(name string, args []string) (*flag.FlagSet, *string, *bool) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	path := fs.String("f", defaultConfig(), "config file")
	force := fs.Bool("force", false, "overwrite existing file")
	_ = fs.Parse(args)
	return fs, path, force
}

func runInit(args []string) error {
	_, path, force := fileFlag("init", args)
	if _, err := os.Stat(*path); err == nil && !*force {
		return fmt.Errorf("%s already exists (use -force to overwrite)", *path)
	}
	if err := os.MkdirAll(filepath.Dir(*path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*path, config.Default().Marshal(), 0o644); err != nil {
		return err
	}
	fmt.Println("wrote", *path)
	return nil
}

func load(args []string, name string) (*config.Config, error) {
	_, path, _ := fileFlag(name, args)
	c, err := config.Load(*path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s not found (run 'keychron init')", *path)
	}
	return c, err
}

func runValidate(args []string) error {
	c, err := load(args, "validate")
	if err != nil {
		return err
	}
	if err := c.Validate(); err != nil {
		return err
	}
	fmt.Println("ok")
	return nil
}

func runShow(args []string) error {
	c, err := load(args, "show")
	if err != nil {
		return err
	}
	for _, ly := range c.Layers {
		fmt.Printf("== %s\n", ly.Name)
		for _, row := range ly.Keys {
			for _, kc := range row {
				fmt.Printf("%-8s ", kc)
			}
			fmt.Println()
		}
		for i, e := range ly.Encoder {
			fmt.Printf("encoder %d: ccw=%s cw=%s\n", i, e.CCW, e.CW)
		}
		fmt.Println()
	}
	return nil
}

func runTUI(args []string) error {
	fs := flag.NewFlagSet("tui", flag.ExitOnError)
	path := fs.String("f", defaultConfig(), "config file")
	terminal := fs.Bool("terminal", false, "run in the terminal instead of a window")
	fontSize := fs.Float64("font-size", 12, "window font size in points")
	font := fs.String("font", "monospace", "window font family")
	_ = fs.Parse(args)
	c, err := config.Load(*path)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s not found (run 'keychron init')", *path)
	}
	if err != nil {
		return err
	}
	if err := c.Validate(); err != nil {
		return fmt.Errorf("%s is invalid, fix it first:\n%w", *path, err)
	}
	if *terminal || os.Getenv("WAYLAND_DISPLAY") == "" {
		return tui.Run(c, *path)
	}
	// Gio needs the main goroutine for its event loop: run the interface
	// on another goroutine and exit from there.
	go func() {
		err := tui.RunWindow(c, *path, window.Options{
			Title: "keychron · " + *path, FontFamily: *font, FontSize: *fontSize,
			Width: 1180, Height: 980, FG: "#d0d0d0", BG: "#141414",
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	window.Main()
	return nil
}

const keymapDir = "dist/keymap"

func runGenerate(args []string) error {
	c, err := load(args, "generate")
	if err != nil {
		return err
	}
	if err := firmware.Generate(c, keymapDir); err != nil {
		return err
	}
	fmt.Println("wrote", keymapDir)
	return nil
}

func runBuild(args []string) (string, error) {
	c, err := load(args, "build")
	if err != nil {
		return "", err
	}
	if err := firmware.Generate(c, keymapDir); err != nil {
		return "", err
	}
	b := &firmware.Builder{Dir: firmware.DefaultDir(), Keyboard: c.Keyboard, Out: os.Stdout}
	bin, err := b.Build(keymapDir, "dist")
	if err != nil {
		return "", err
	}
	abs, _ := filepath.Abs(bin)
	fmt.Println("built", abs)
	return bin, nil
}

func runFlash(args []string) error {
	bin, err := runBuild(args)
	if err != nil {
		return err
	}
	if err := firmware.Flash(bin, 2*time.Minute, os.Stdout); err != nil {
		return err
	}
	fmt.Println("flashed. The keyboard restarts with the new firmware.")
	if c, err := load(args, "flash"); err == nil {
		_ = firmware.RecordFlash(c.FirmwareOnly())
	}
	fmt.Println("Note: dfu-util's \"firmware is corrupt\" status at the start and \"Error during download get_status\"")
	fmt.Println("at the end are normal for this bootloader.")
	c, err := load(args, "flash")
	if err != nil || len(c.Macros) == 0 {
		return err
	}
	// Flashing clears the macros stored on the keyboard: send them again.
	fmt.Println("waiting for the keyboard to restart to send the macros…")
	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, _, err := via.Find(); err == nil {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("the keyboard did not come back; run 'keychron push' to send the macros")
		}
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(time.Second)
	lay, _ := c.Layout()
	d, err := via.Open()
	if err != nil {
		return fmt.Errorf("%w; run 'keychron push' to send the macros", err)
	}
	defer d.Close()
	res, err := board.Push(d, lay, c)
	if err != nil {
		return fmt.Errorf("sending macros: %w; run 'keychron push' to retry", err)
	}
	fmt.Println(res)
	return nil
}

func runInfo() error {
	d, err := via.Open()
	if err != nil {
		return err
	}
	defer d.Close()
	v, err := d.ProtocolVersion()
	if err != nil {
		return err
	}
	n, err := d.LayerCount()
	if err != nil {
		return err
	}
	fmt.Printf("device:   %s (3434:%04x)\nvia:      protocol %d\nlayers:   %d\n", d.Path, d.ProductID, v, n)
	if m, err := d.Macros(); err == nil {
		fmt.Printf("macros:   %d slots\n", len(m))
	}
	return nil
}

// readBoard reads the connected keyboard, naming layers after ref.
func readBoard(ref *config.Config) (*config.Config, error) {
	lay, err := ref.Layout()
	if err != nil {
		return nil, err
	}
	d, err := via.Open()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	if knob, v, err := d.HasEncoders(); err == nil && !knob && lay.Encoders > 0 {
		fmt.Fprintln(os.Stderr, "warning:", board.KnobWarning(v)+"; knob keycodes are taken from the file")
	}
	return board.Read(d, lay, ref)
}

var qmkOutput bool

func printChanges(changes []diff.Change) {
	if len(changes) == 0 {
		fmt.Println("no differences")
		return
	}
	for _, c := range changes {
		if qmkOutput {
			fmt.Println(c.QMK())
		} else {
			fmt.Println(c)
		}
	}
	fmt.Printf("%d change(s)\n", len(changes))
}

func runPull(args []string) error {
	fs := flag.NewFlagSet("pull", flag.ExitOnError)
	out := fs.String("o", defaultConfig(), "output file")
	force := fs.Bool("force", false, "overwrite an existing file")
	host := fs.String("host", "", "host layout for decoding macro text (default: from the file or keyboard.yaml)")
	_ = fs.Parse(args)
	// Names and the host layout come from the target file, else keyboard.yaml.
	ref := config.Default()
	existing, err := config.Load(*out)
	if err == nil {
		ref = existing
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	} else if kb, err := config.Load(defaultConfig()); err == nil {
		ref = kb
	}
	if *host != "" {
		ref.HostLayout = *host
	}
	c, err := readBoard(ref)
	if err != nil {
		return err
	}
	if existing != nil {
		diff.KeepNames(existing, c)
		fmt.Printf("changes from %s to the keyboard:\n", *out)
		changes := diff.Configs(existing, c)
		printChanges(changes)
		if len(changes) == 0 {
			return nil
		}
		if !*force {
			return fmt.Errorf("%s exists; use -force to overwrite it, or -o to write another file", *out)
		}
	}
	if err := c.Save(*out); err != nil {
		return err
	}
	fmt.Println("wrote", *out)
	return nil
}

func runDiff(args []string) error {
	fs := flag.NewFlagSet("diff", flag.ExitOnError)
	path := fs.String("f", defaultConfig(), "config file")
	onBoard := fs.Bool("board", false, "compare with the connected keyboard instead of git")
	fs.BoolVar(&qmkOutput, "qmk", false, "show QMK keycodes instead of descriptions")
	_ = fs.Parse(args)
	cur, err := config.Load(*path)
	if err != nil {
		return err
	}
	if *onBoard {
		b, err := readBoard(cur)
		if err != nil {
			return err
		}
		fmt.Printf("changes from the keyboard to %s:\n", *path)
		printChanges(diff.Configs(b, cur))
		return nil
	}
	rev := "HEAD"
	if fs.NArg() > 0 {
		rev = fs.Arg(0)
	}
	abs, err := filepath.Abs(*path)
	if err != nil {
		return err
	}
	// git show needs the path relative to the repository root.
	top, err := exec.Command("git", "-C", filepath.Dir(abs), "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return fmt.Errorf("%s is not in a git repository", *path)
	}
	rel, err := filepath.Rel(strings.TrimSpace(string(top)), abs)
	if err != nil {
		return err
	}
	data, err := exec.Command("git", "-C", filepath.Dir(abs), "show", rev+":"+filepath.ToSlash(rel)).Output()
	if err != nil {
		return fmt.Errorf("cannot read %s at %s", rel, rev)
	}
	old, err := config.Parse(data)
	if err != nil {
		return fmt.Errorf("%s at %s: %w", rel, rev, err)
	}
	fmt.Printf("changes from %s to %s:\n", rev, *path)
	printChanges(diff.Configs(old, cur))
	return nil
}

func runPush(args []string) error {
	fs := flag.NewFlagSet("push", flag.ExitOnError)
	path := fs.String("f", defaultConfig(), "config file")
	yes := fs.Bool("y", false, "do not ask for confirmation")
	dry := fs.Bool("n", false, "only show what would change")
	fs.BoolVar(&qmkOutput, "qmk", false, "show QMK keycodes instead of descriptions")
	_ = fs.Parse(args)
	want, err := config.Load(*path)
	if err != nil {
		return err
	}
	if err := want.Validate(); err != nil {
		return err
	}
	cur, err := readBoard(want)
	if err != nil {
		return err
	}
	changes := diff.Configs(cur, want)
	fmt.Printf("changes from the keyboard to %s:\n", *path)
	printChanges(changes)
	if len(changes) == 0 || *dry {
		return nil
	}
	if !*yes {
		fmt.Print("Write these to the keyboard? [y/N] ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			return errors.New("cancelled")
		}
	}
	lay, _ := want.Layout()
	d, err := via.Open()
	if err != nil {
		return err
	}
	defer d.Close()
	res, err := board.Push(d, lay, want)
	if err != nil {
		return err
	}
	fmt.Println(res.String() + ". The changes stay after unplugging; a new flash resets keys to the built firmware.")
	if need, why := firmware.NeedsFlash(want.FirmwareOnly(), want.UsesFirmwareFeatures()); need {
		fmt.Println("warning:", why)
	}
	return nil
}

// defaultConfig returns ./keyboard.yaml if it exists, else
// $XDG_CONFIG_HOME/keychron/keyboard.yaml (~/.config/keychron/keyboard.yaml).
func defaultConfig() string {
	if _, err := os.Stat("keyboard.yaml"); err == nil {
		return "keyboard.yaml"
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "keyboard.yaml"
	}
	return filepath.Join(dir, "keychron", "keyboard.yaml")
}
