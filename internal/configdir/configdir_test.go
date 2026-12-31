package configdir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPath(t *testing.T) {
	home, other := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	standard, chosen := filepath.Join(home, ".config", "linear"), filepath.Join(other, "linear")
	check := func(name, xdg, want string) {
		t.Helper()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		if got := Path("token"); got != filepath.Join(want, "token") {
			t.Errorf("%s: %s", name, got)
		}
	}
	check("not set", "", standard)
	check("relative", "x", standard)
	check("new user", other, chosen)
	if err := os.MkdirAll(standard, 0700); err != nil {
		t.Fatal(err)
	}
	check("earlier login in the standard folder", other, standard)
	if err := os.MkdirAll(chosen, 0700); err != nil {
		t.Fatal(err)
	}
	check("both exist", other, chosen)
}
