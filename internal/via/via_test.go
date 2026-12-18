package via

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeHidraw(t *testing.T, root, name, hidID string, desc []byte) {
	t.Helper()
	dir := filepath.Join(root, name, "device")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "uevent"), []byte("DRIVER=hid-generic\nHID_ID="+hidID+"\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "report_descriptor"), desc, 0o644)
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	fakeHidraw(t, root, "hidraw1", "0003:0000046D:0000C52B", append([]byte{1}, rawUsage...))
	fakeHidraw(t, root, "hidraw6", "0003:00003434:00000123", []byte{0x05, 0x01, 0x09, 0x06})
	if _, _, err := find(root); err == nil || !strings.Contains(err.Error(), "no VIA interface") {
		t.Fatalf("want no-VIA error, got %v", err)
	}
	fakeHidraw(t, root, "hidraw8", "0003:00003434:00000123", append([]byte{0x05, 0x01}, rawUsage...))
	path, pid, err := find(root)
	if err != nil || path != "/dev/hidraw8" || pid != 0x0123 {
		t.Fatalf("find = %s, %04x, %v", path, pid, err)
	}
	if _, _, err := find(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no Keychron") {
		t.Fatalf("want not-found error, got %v", err)
	}
}
