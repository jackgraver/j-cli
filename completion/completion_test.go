package completion

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cli "github.com/jackgraver/j-cli"
)

type opts struct {
	Type   string `flag:"type" value:"feature|bug" help:"type"`
	Status string `flag:"status" value:"triage|ready,..." help:"statuses"`
	File   string `flag:"file" value:"path" help:"file"`
}

func newApp(stdout, stderr *bytes.Buffer, names ...string) *cli.App[*cli.Call] {
	type command = cli.Command[*cli.Call]
	table, err := cli.NewTable("prog", []string{"Main"},
		cli.NewCommand(command{Name: "show", Group: "Main", Summary: "s", Args: "<id> [path]", MaxArgs: 2,
			Complete: func(c *cli.Call, w cli.Word) ([]string, error) {
				if w.Typed == "crash" {
					fmt.Println("noise")
					go panic("crash")
					time.Sleep(time.Second)
				}
				if w.Flag != "" || len(c.Args) > 0 {
					return nil, nil
				}
				return []string{"api-12", "host:80", "two words", "it's $5"}, nil
			}},
			opts{}, func(_ context.Context, c *cli.Call, o *opts) error {
				_, err := fmt.Fprintf(c.Stdout, "RAN %q %q\n", c.Args, *o)
				return err
			}),
		Command(command{Group: "Main"}, names...))
	if err != nil {
		panic(err)
	}
	app := &cli.App[*cli.Call]{Table: table}
	if stdout != nil {
		app.Stdout, app.Stderr = stdout, stderr
	}
	return app
}

// The test binary is the program too, when bash runs it by its name.
func TestMain(m *testing.M) {
	if base := filepath.Base(os.Args[0]); base == "prog" || base == "prg" {
		newApp(nil, nil, "prog", "prg").Main()
	}
	os.Exit(m.Run())
}

func run(names []string, args ...string) (stdout, stderr string, code int) {
	var out, errs bytes.Buffer
	code = newApp(&out, &errs, names...).Run(args)
	return out.String(), errs.String(), code
}

func TestInstall(t *testing.T) {
	first, xdg, home := t.TempDir(), t.TempDir(), t.TempDir()
	for _, tt := range []struct{ user, data, want string }{
		{first + ":/nonexistent", xdg, first + "/completions/"},
		{"", xdg, xdg + "/bash-completion/completions/"},
		{"", "", home + "/.local/share/bash-completion/completions/"},
	} {
		t.Setenv("BASH_COMPLETION_USER_DIR", tt.user)
		t.Setenv("XDG_DATA_HOME", tt.data)
		t.Setenv("HOME", home)
		for range 2 {
			stdout, stderr, code := run([]string{"prog", "prg"}, "completion", "install")
			if want := "wrote " + tt.want + "prog\nwrote " + tt.want + "prg\n"; code != 0 || stdout != want {
				t.Errorf("exit %d, stdout %q, stderr %q; want %q", code, stdout, stderr, want)
			}
		}
		for _, name := range []string{"prog", "prg"} {
			want, _ := Script(name)
			if got, err := os.ReadFile(tt.want + name); err != nil || string(got) != want {
				t.Errorf("%s: %v, %s", name, err, got)
			}
		}
	}
}

func TestInstallKeepsAFileItDidntWrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BASH_COMPLETION_USER_DIR", dir)
	other := filepath.Join(dir, "completions", "prg")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := run([]string{"prog", "prg"}, "completion", "install")
	if code != cli.ExitFailure || stdout != "" || !strings.Contains(stderr, other) || !strings.Contains(stderr, "move it away") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, _ := os.ReadFile(other); string(got) != "mine\n" {
		t.Errorf("overwritten: %s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "completions", "prog")); err == nil {
		t.Error("wrote the other file anyway")
	}
}

func TestInstallRefusesABadName(t *testing.T) {
	t.Setenv("BASH_COMPLETION_USER_DIR", t.TempDir())
	if _, stderr, code := run([]string{"../prog"}, "completion", "install"); code == 0 {
		t.Errorf("accepted: %s", stderr)
	}
}

func TestBashPrintsTheProgramsOwnNameByDefault(t *testing.T) {
	want, _ := Script("prog")
	if stdout, stderr, code := run(nil, "completion", "bash"); code != 0 || stdout != want || stderr != "" {
		t.Errorf("exit %d, %q, %q", code, stdout, stderr)
	}
}

// TestInBash types lines with a Tab in them at a real prompt, and checks what
// the program is then run with.
func TestInBash(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bin/prog", "bin/prg", "work/a file", "work/sub dir/x"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(name, "bin/") {
			err = os.Symlink(exe, filepath.Join(dir, name))
		} else {
			err = os.WriteFile(filepath.Join(dir, name), nil, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("BASH_COMPLETION_USER_DIR", filepath.Join(dir, "user"))
	if _, stderr, code := run([]string{"prog", "prg"}, "completion", "install"); code != 0 {
		t.Fatal(stderr)
	}

	const loader = "/usr/share/bash-completion/bash_completion"
	for setup, rc := range map[string]string{
		"sourced":          `eval "$(prog completion bash)"`,
		"loaded on demand": "source " + loader,
	} {
		t.Run(setup, func(t *testing.T) {
			if _, err := os.Stat(loader); err != nil && setup != "sourced" {
				t.Skip("no bash-completion")
			}
			rcFile := filepath.Join(t.TempDir(), "rc")
			if err := os.WriteFile(rcFile, []byte("PS1=\nPATH="+dir+"/bin:$PATH\nHISTFILE=\n"+rc+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, tt := range []struct{ typed, want string }{
				{"prog sh\tapi\t", `["api-12"] {"" "" ""}`},
				{"prg show ap\t", `["api-12"] {"" "" ""}`},
				{"~/bin/prog show ap\t", `["api-12"] {"" "" ""}`},
				{"prog show x --ty\tfe\t", `["x"] {"feature" "" ""}`},
				{"prog show --type=fe\t", `[] {"feature" "" ""}`},
				{"prog show --type='fe\t", `[] {"feature" "" ""}`},
				{"prog show --type fe\t x", `["x"] {"feature" "" ""}`},
				{"prog show host:\t", `["host:80"] {"" "" ""}`},
				{"prog show ho\t", `["host:80"] {"" "" ""}`},
				{"prog show tw\t", `["two words"] {"" "" ""}`},
				{"prog show 'two w\t", `["two words"] {"" "" ""}`},
				{"prog show it\t", `["it's $5"] {"" "" ""}`},
				{"prog show \"it\t", `["it's $5"] {"" "" ""}`},
				{"prog show x a\t", `["x" "a file"] {"" "" ""}`},
				{"prog show x su\tx\t", `["x" "sub dir/x"] {"" "" ""}`},
				{"prog show --file=a\t", `[] {"" "" "a file"}`},
				{"prog show --file a\t", `[] {"" "" "a file"}`},
				{"prog show crash\t", `["crash"] {"" "" ""}`},
			} {
				if got := typeInBash(t, bash, rcFile, dir, tt.typed); got != tt.want+"\n" {
					t.Errorf("%q ran with %q, want %q", tt.typed, got, tt.want)
				}
			}
		})
	}
}

func typeInBash(t *testing.T, bash, rcFile, dir, line string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bash, "--noprofile", "--rcfile", rcFile, "-i")
	cmd.Dir = filepath.Join(dir, "work")
	cmd.Env = append(os.Environ(), "TERM=dumb", "HOME="+dir, "INPUTRC=/dev/null", "LC_ALL=C.UTF-8", "GORACE=atexit_sleep_ms=0")
	// The space keeps bash from taking the first character for a tty reply.
	cmd.Stdin = strings.NewReader(" " + line + "\n")
	out, err := cmd.CombinedOutput()
	_, ran, ok := strings.Cut(string(out), "RAN ")
	if !ok || strings.Contains(string(out), "noise") || strings.Contains(string(out), "goroutine") {
		t.Errorf("%q: %v\n%s", line, err, out)
	}
	ran, _, _ = strings.Cut(ran, "\n")
	return ran + "\n"
}
