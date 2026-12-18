# keychron

A tool to manage QMK configurations for a Keychron Q3 (ISO, with knob).

`keyboard.yaml` is the source of truth. The tool validates it, renders it, edits it in a TUI
and builds firmware from it.

## Requirements

Linux only. What you need depends on what you use:

| To... | You need |
|---|---|
| Build and run the tool | Go 1.27.4 or newer, a C compiler (cgo), and development files for FreeType, fontconfig, Wayland, xkbcommon and EGL/Vulkan. Arch: `go gcc freetype2 fontconfig wayland libxkbcommon mesa vulkan-headers`. These are needed even if you only use `-terminal`. Without `vulkan-headers`, build with `-tags novulkan` (the window then uses OpenGL). |
| Read and write the keyboard over USB (`info`, `pull`, `push`, `diff -board`) | A Keychron Q3 ISO with knob running VIA-enabled firmware, and the udev rule below. Stock Keychron firmware works; knob mappings need VIA protocol 12 or newer (see [Keyboard and history](#keyboard-and-history)). |
| Build and flash firmware (`build`, `flash`) | `git`, `qmk`, an ARM toolchain (`arm-none-eabi-gcc` or `gcc-arm-none-eabi-bin`), `dfu-util`, and about 1.5 GB free in `~/.cache`. |
| Compare with earlier versions of your config (`diff`, `diff REV`) | `git`, with your config in a git repository (see [Where the config lives](#where-the-config-lives)). |

The editor needs a terminal or window at least 110 columns wide.

### udev rule

Without it, only root can open the keyboard's raw HID interface. Save this as
`/etc/udev/rules.d/50-keychron.rules`:

```
KERNEL=="hidraw*", SUBSYSTEM=="hidraw", ATTRS{idVendor}=="3434", MODE="0660", TAG+="uaccess"
```

Then reload the rules and replug the keyboard:

```sh
sudo udevadm control --reload && sudo udevadm trigger
```

## Install

```sh
go install github.com/ScuttleSE/keychron/cmd/keychron@latest
```

Or from a clone:

```sh
go build -o keychron ./cmd/keychron   # builds ./keychron in the repo
go install ./cmd/keychron             # or install into ~/go/bin
```

See [Requirements](#requirements) first.

## Where the config lives

Commands use `./keyboard.yaml` if it exists in the current directory. Otherwise they use
`~/.config/keychron/keyboard.yaml` (`$XDG_CONFIG_HOME/keychron/keyboard.yaml`).
`keychron init` creates it there. Use `-f <file>` to choose another file.

Keep your config in its own git repository so `keychron diff` can compare it with earlier
versions:

```sh
keychron init
cd ~/.config/keychron && git init && git add keyboard.yaml && git commit -m "My config"
```

`keyboard.yaml` is in this repository's `.gitignore`, so a personal config is never committed here.

## Usage

```sh
./keychron            # open the TUI (same as ./keychron tui)
./keychron init       # write Keychron's default config to keyboard.yaml
./keychron validate   # check keycodes, layer references and row sizes
./keychron show       # print the layers as text
```

### Keyboard and history

```sh
./keychron info          # connected keyboard: VIA protocol, layers, macro slots
./keychron diff          # keyboard.yaml compared with git HEAD
./keychron diff HEAD~3   # ... or with any git revision
./keychron diff -board   # ... or with what is on the keyboard now
./keychron pull -o board.yaml   # read the keyboard's keymap into a file
./keychron push          # write keyboard.yaml to the keyboard over USB (asks first; -n dry run, -y no prompt)
```

`push` changes keys and knob mappings without flashing. It writes only keys that differ and then
reads them back to check. The changes are stored on the keyboard and survive unplugging.
Flashing new firmware resets the keyboard to the keymap built into the firmware, which is also
`keyboard.yaml`. Changing the number of layers needs a flash.

Knob mappings can only be read and written over USB on firmware with VIA protocol 12 or newer
(`keychron info` shows the version). Keychron's Q3 firmware V1.0.0 has protocol 9; V1.1.0, from
the [Keychron Launcher](https://launcher.keychron.com), has 12. On older firmware `push`, `pull`
and `diff -board` skip the knob and say so: `pull` keeps the knob mappings from the file, and
`diff -board` does not compare them. Update the firmware, or use `keychron flash`, to change
the knob.

The diff describes keys in words. Use `-qmk` to show QMK keycodes instead.
It compares keycodes by value, so aliases such as `KC_LOPT` and `KC_LALT` count as equal.
Keys are named after the Windows base layer, for example
`win_base row 4 key 1 (Caps Lock): Caps Lock → Tap: Esc · Hold: Ctrl`.
`pull` will not overwrite a file that differs from the keyboard unless you pass `-force`.
It keeps the file's spelling for keys that did not change.

All commands read `keyboard.yaml` by default (see [Where the config lives](#where-the-config-lives)).
Use `-f <file>` to read another file.

### TUI

`./keychron` opens the editor in its own window on Wayland (the code is shared with tuiplay).
`./keychron -terminal` runs it in the terminal instead; that is also the default without Wayland.
`-font` and `-font-size` set the window font.

The mouse works in both:

- Click a key to select it. Click it again, or right-click it, to edit it.
- Click a layer tab to switch layer, or scroll the wheel.
- In dialogs, click a list row to select it and click it again to choose it. Click a checkbox to
  toggle it, and use the buttons (`esc back`, `enter OK`, `y Yes`).
- The buttons below the keyboard do the same as their keys.

Building the window needs the FreeType, fontconfig, Wayland, xkbcommon and EGL/Vulkan
development files (Arch: `freetype2 fontconfig wayland libxkbcommon mesa vulkan-headers`).
Add `-tags nox11` to `go build` if the X11 headers are missing, and `-tags novulkan` if the
Vulkan headers are (the window then uses OpenGL). Combine them as `-tags nox11,novulkan`.

The TUI draws the keyboard to scale. The knob has round corners.

- `←↑↓→` or `hjkl`: select a key
- `tab`, `shift+tab` or `1`-`9`: switch layer
- `enter`: change the selected key in the guided editor
- `<` / `>`: change knob rotation (counter-clockwise / clockwise) on the current layer
- `del`: make the key transparent (`_______`); `x`: disable it
- `A`: add a layer after the current one (empty, or a copy of the current layer)
- `R`: rename the current layer; `D`: delete it; `[` / `]`: move it left or right
- `u`: undo; `s`: save to the file; `p`: push the current layout to the keyboard. Unsaved edits are pushed too, so you can try them before saving.
- `q`: quit. If there are unsaved changes, it asks you to confirm.

Keycaps show what tapping does in the middle and what holding does in the top edge.
For example, `┌Ctl──┐ │ Esc │` is tap Esc, hold Ctrl.
The panel below the keyboard describes the selected key in words.

The guided editor first asks what the key should do:

| Kind | Steps |
|---|---|
| Normal key | pick a key |
| Shortcut | tick modifiers, then pick a key (Ctrl+Shift+T) |
| Tap for a key, hold for a modifier | pick the tap key, then tick the hold modifiers |
| Tap for a key, hold for a layer | pick the tap key, then the layer |
| Layer key | pick the layer, then how: hold, toggle, switch to, tap 5× to lock, one-shot, set default |
| One-shot modifier | tick modifiers (they apply to the next key only) |
| Same as the layer below / Disabled | nothing more |
| QMK expression | type any QMK keycode (advanced) |

Controls in the editor:

- Lists: type to search by name or description (`esc`, `vol+`, `volume`), `↑`/`↓` to move,
  `enter` to choose, `esc` to go back one step.
- `ctrl+r` in a key list, then press a key, selects that key. The terminal reports characters,
  not physical keys, so symbols are matched as on a US layout. Modifiers on their own, and keys
  like `ö`, cannot be detected; search for those instead.
- Modifier checkboxes: `c` `s` `a` `g` toggle Ctrl, Shift, Alt and Gui. `r` switches to the right-hand modifiers.

Layer changes keep references correct: keys that point at a layer (`{layer: fn}`, `MO(3)`)
follow it when it is renamed or moved. Keys that point at a deleted layer are disabled; the delete
dialog lists them first. The Mac/Win switch selects layers 0 and 2. Deleting or moving layers can
change what the switch selects, or leave a switch position with no layer, and the TUI warns about
this. Adding or deleting layers needs a flash. Each extra layer uses 196 bytes of macro space.

Saving rewrites `keyboard.yaml` in the readable syntax (see below). Comments in the file are not kept.
Use `./keychron diff` to see what changed.

Transparent keys (`_______`) show the key they fall through to, in a dim colour.
The details panel shows the keycode, its matrix position and, for the knob, the rotation mapping.
The terminal or window needs to be at least 110 columns wide.

## Macros

A macro types text or a key sequence when you press its key.

```yaml
host_layout: se            # your computer's keyboard layout: us (default) or se
macros:
  - name: email
    steps: ["scuttle@hemmalab.se"]
  - name: sig
    steps: ["Med vänliga hälsningar", {tap: enter}, "Scuttle"]
  - name: term
    steps: [{tap: ctrl+alt+t}, {wait: 300}, "htop", {tap: enter}]
```

- Steps:
  - `"text"`: types the text
  - `{tap: key}`: presses a key or shortcut (`enter`, `ctrl+c`)
  - `{down: key}` / `{up: key}`: holds a key down or releases it
  - `{wait: ms}`: pauses for that many milliseconds
- To put a macro on a key, write `{macro: email}`, or choose "Run a macro" in the TUI editor.
  The TUI shows what the macro does.
- In the TUI, "Run a macro" also creates macros ("+ New macro…") and edits or deletes them
  ("✎ Edit a macro…"). In the step editor:
  - `t` adds text, `a` a key, `s` a shortcut, `w` a pause
  - `d` deletes the selected step; `K` / `J` move it up or down
  - `X` deletes the whole macro
  - `enter` finishes
  You can paste text: Ctrl+V in the window, or your terminal's paste. Line breaks are kept and
  typed as Enter (shown as ⏎).
  It shows how many bytes the macros use. Deleting a macro disables the keys that ran it, and
  keys for later macros are renumbered.
- The keyboard sends key presses, not characters. The tool converts text using `host_layout`,
  so `@` becomes AltGr+2 on a Swedish layout.
- Accented letters are typed with dead keys, as you would type them yourself: `é` is `´` then
  `e`, and the same works for `ü`, `ñ`, `â`, `à` and so on.
- Other characters (curly quotes, dashes, `°`, emoji) have no key. Set
  `unicode_input: ctrl_shift_u` to type them as Ctrl+Shift+U, the hex code, then Space. This is
  Linux Unicode input, which GTK and Qt apps (IBus, fcitx) understand; some programs, such as
  some terminals, do not. In the TUI macro editor, `U` turns it on or off.
- Without it, such characters are an error that lists all of them, so you can replace them
  (for example `“` with `"`).
- The keyboard has 16 macro slots and 1223 bytes. A character with Shift or AltGr uses about 9 bytes.
- Macros are stored on the keyboard. `push` writes them, `pull` reads them, and `diff` shows changes to them.
  Flashing clears them, so `flash` sends them again after the keyboard restarts.

## Tap dances

A tap dance gives one key different actions depending on how you press it.

```yaml
tap_dances:
  - name: semi
    tap: semicolon            # tap once
    double_tap: shift+semicolon
    hold: rctrl               # hold the key down
  - name: esc_fn
    tap: esc
    hold: {layer: win_fn}     # hold for the Fn layer
    tap_hold: {layer: win_fn, mode: toggle}   # tap, then hold: lock the Fn layer on/off
```

- Actions: `tap` (required), `hold`, `double_tap` and `tap_hold` (tap, then press and hold).
  A missing action falls back to `tap`. For example, without `double_tap`, a double tap types the key twice.
- Each action can be a key, a shortcut (`ctrl+c`) or a layer: `{layer: x}` (hold and tap_hold only)
  or `{layer: x, mode: toggle}`.
- To put a tap dance on a key, write `{tapdance: semi}`, or choose "Tap dance" in the TUI editor.
- The timing is QMK's tapping term (200 ms): a press longer than that counts as a hold.
- Tap dances are built into the firmware, so they only work after `flash`. `push` warns if they
  (or the layer count, or the lighting) changed since the last flash. Keys that use them can be moved with `push` as usual.

## Lighting

```yaml
rgb:
  caps_lock: red                       # Caps Lock indicator (default: Keychron's white)
layers:
  - name: win_fn
    rgb: {color: cyan, others: off}    # while win_fn is active
```

- `color`: a name (`white`, `red`, `green`, `blue`, `yellow`, `orange`, `cyan`, `teal`, `purple`,
  `magenta`, `pink`, `gold`) or `#rrggbb`.
- `keys`: `mapped` (default) lights only the keys that do something on that layer; `all` lights every key.
- `others`: `keep` (default) leaves the other keys on the normal effect; `off` turns them off.
- The colours follow the brightness you set with the RGB keys. The keyboard checks which keys are
  mapped while it runs, so keys changed with `push` light up correctly.
- To turn the lights off on a layer, use `rgb: {color: off, keys: all}`, or "All lights off" in the TUI.
- In the TUI, `c` sets the current layer's colour, and the layer tabs show it as a dot.
- Lighting is built into the firmware, so it only takes effect after `flash`.

## Firmware

```sh
./keychron generate   # write the QMK keymap to dist/keymap/ (keymap.c, rules.mk, config.h)
./keychron build      # generate and compile to dist/keychron_q3_iso_encoder_keychron_yaml.bin
./keychron flash      # build, then flash with dfu-util
```

- Builds use upstream QMK at a pinned commit (`internal/firmware/build.go`), checked out in
  `~/.cache/keychron/qmk_firmware` (about 1.5 GB). The first build downloads it.
- Arch packages needed: `qmk`, `dfu-util` and an ARM toolchain (`arm-none-eabi-gcc` or `gcc-arm-none-eabi-bin`).
- `flash` waits for bootloader mode: unplug the keyboard, hold Esc, plug it back in
  (or press the reset button under the space bar).
- The firmware has VIA enabled. Each new build resets the keymap stored on the keyboard to `keyboard.yaml`.

## keyboard.yaml

- `keyboard`: the QMK target. Only `keychron/q3/iso_encoder` is supported.
- `layers`: in layer order. Each layer has a `name`, `keys` and an optional `encoder`.
  - `keys`: one list per row, in the same order as the QMK layout macro
    (17, 17, 16, 14, 14 and 11 keys). The ISO Enter is the last key of row 4.
    The knob press is the 14th key of row 1.
  - `encoder`: `{ccw: ..., cw: ...}` for knob rotation.
- `syntax` (optional): `readable` (default) or `qmk`. This sets how the tool writes keys.
  Both forms are always accepted when the file is read.

### Writing keys

| Readable | Meaning | QMK |
|---|---|---|
| `esc`, `a`, `f5`, `vol+`, `rgb_toggle` | a key | `KC_ESC`, `KC_A`, ... |
| `ctrl+shift+t`, `gui+space`, `altgr+2` | shortcut | `LCTL(LSFT(KC_T))` |
| `{tap: esc, hold: ctrl}` | tap Esc, hold Ctrl | `LCTL_T(KC_ESC)` |
| `{tap: space, layer: fn}` | tap Space, hold layer fn | `LT(fn, KC_SPC)` |
| `{layer: fn}` | hold for layer fn | `MO(fn)` |
| `{layer: fn, mode: toggle}` | modes: `toggle`, `to`, `tap-toggle`, `oneshot`, `default` | `TG(fn)` ... |
| `{layer: fn, mods: alt}` | hold for layer fn with Alt | `LM(fn, MOD_LALT)` |
| `{oneshot: shift}` | Shift for the next key only | `OSM(MOD_LSFT)` |
| `_______`, `none` | same as layer below, disabled | `KC_TRNS`, `KC_NO` |

- Modifiers: `ctrl`, `shift`, `alt` (`opt`), `gui` (`cmd`, `win`, `super`), the right-hand
  versions `rctrl`, `rshift`, `ralt` (`altgr`) and `rgui`, and the combinations `hyper` and `meh`.
- Modifiers alone make a modifier-only key: `hyper` (Ctrl+Shift+Alt+Gui, `KC_HYPR`), `meh`, `ctrl+shift`.
- Symbol keys have names: `grave`, `minus`, `equal`, `lbracket`, `rbracket`, `semicolon`, `quote`,
  `comma`, `dot`, `slash`, and on ISO boards `iso_hash` and `iso_backslash`.
- Any QMK keycode also works, for example `KC_NUHS` or `LCTL_T(KC_ESC)`.
- Layer references accept a layer name or number.

The Mac/Win switch on the back selects the default layer: layer 0 (Mac) or layer 2 (Win).

## Hardware notes

- With this tool's firmware the keyboard has USB ID `3434:0123` and a VIA raw HID interface.
  The old custom firmware (`3434:0122`) had no VIA.
- The keycode table (`internal/keycode/codes_gen.go`) is generated from QMK's `quantum/keycodes.h`
  at the pinned commit. Regenerate it with `go generate ./internal/keycode` after changing the pin.
- Raw HID access needs a [udev rule](#udev-rule).
- The layout data comes from upstream QMK. See `internal/layout/q3_iso_encoder.json` for the commit.

## License

MIT. See [LICENSE](LICENSE).
