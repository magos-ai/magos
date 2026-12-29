// Command magos is the Go program of Magos. Each command runs one role, the
// core or the Servo (docs/adr/0001), or the tools of an agent (docs/adr/0022).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"uuid"

	"github.com/go-pkgz/lgr"
	goflags "github.com/jessevdk/go-flags"

	"github.com/magos-ai/magos/apps/magos/internal/core"
	"github.com/magos-ai/magos/apps/magos/internal/servo"
)

const usage = `Usage: magos <command> [flags]

Commands:
  serve  Run the core.
  servo  Run the Servo.
  mcp    Serve the tools of an agent on stdio.
  help   Show this help.

Flags:
  serve --data <folder> [--log]
  servo --data <folder> --core <socket> [--log]
  mcp --core <socket> --session <id>

--log writes the log to the file log in the data folder, not to stderr.
`

const (
	serveFlags = "--data <folder> and --log"
	servoFlags = "--data <folder>, --core <socket> and --log"
)

// serveOpts are the flags of `magos serve`.
type serveOpts struct {
	Data string `long:"data"` // "": the folder of the role in <config>/Magos
	Log  bool   `long:"log"`  // false: the log goes to stderr
}

// servoOpts are the flags of `magos servo`, and the serveOpts in them those
// of `magos serve`.
type servoOpts struct {
	serveOpts
	Core string `long:"core"` // "": <config>/Magos/core/magos.sock; only the Servo has it
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs the command in args and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	var (
		name, folder, flags string
		isServo             bool
	)
	switch args[0] {
	case "serve":
		name, folder, flags = "core", "core", serveFlags
	case "servo":
		name, folder, flags, isServo = "Servo", "servo", servoFlags, true
	case "mcp":
		return runMCP(args[1:], stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "Unknown command %q.\nRun \"magos help\" for the commands.\n", args[0])
		return 2
	}

	// Each role has its own flags. The parser prints nothing: only the texts
	// of magos reach the person.
	var opts servoOpts
	target := any(&opts.serveOpts)
	if isServo {
		target = &opts
	}
	if rest, err := goflags.NewParser(target, goflags.None).ParseArgs(args[1:]); err != nil || len(rest) > 0 {
		fmt.Fprintf(stderr, "\"magos %s\" takes only %s.\nRun \"magos help\" for the flags.\n", args[0], flags)
		return 2
	}

	if text := opts.validate(args[0], isServo); text != "" {
		fmt.Fprint(stderr, text)
		return 2
	}
	if err := opts.withDefaults(folder, isServo); err != nil {
		return fail(stderr, "Magos cannot "+err.Error(), "Give the flags of \"magos "+args[0]+"\" with their folders.")
	}

	if err := os.MkdirAll(opts.Data, 0o700); err != nil {
		return fail(stderr, "Magos cannot make the folder "+opts.Data+": "+err.Error(), "Give another --data.")
	}
	dir, r := privateFolder(opts.Data, os.Getuid())
	if r != nil {
		return fail(stderr, r.problem, r.next)
	}
	opts.Data = dir
	if opts.Log {
		f, err := openLog(opts.Data)
		if err != nil {
			return fail(stderr, "Magos cannot open the log in "+opts.Data+": "+err.Error(), "Check the file log there, or give another --data.")
		}
		defer f.Close()
		stderr = f
	}
	// The core and the Servo log through the standard log, with the level in
	// the text; lgr adds the time and writes each line to stderr or the log.
	lgr.SetupStdLogger(lgr.Out(stderr), lgr.Err(stderr), lgr.Msec, lgr.LevelBraces, lgr.StackTraceOnError)
	lock, err := os.OpenFile(filepath.Join(opts.Data, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fail(stderr, "Magos cannot open the lock of "+opts.Data+": "+err.Error(), "Give another --data.")
	}
	// The open file holds the lock until the role stops.
	defer lock.Close()
	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			fmt.Fprintf(stderr, "Another %s runs on %s.\nStop it, or give another --data.\n", name, opts.Data)
			return 1
		}
		return fail(stderr, "Magos cannot lock "+opts.Data+": "+err.Error(), "Give another --data.")
	}

	// Ctrl-C stops the role, and so does the SIGTERM that launchd sends. A
	// second signal does not end the process at once: an exit there would
	// leave the harness processes running.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	title := "The " + name
	fmt.Fprintf(stderr, "%s runs.\nStop it with Ctrl-C.\n", title)
	if isServo {
		err = servo.Run(ctx, servo.Config{Dir: opts.Data, Core: opts.Core, Script: os.Getenv("MAGOS_SCRIPT_HARNESS") == "1"})
	} else {
		err = core.Run(ctx, core.Config{Dir: opts.Data, TestStop: os.Getenv("MAGOS_TEST_STOP")})
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s stopped: %v.\n", title, err)
		return 1
	}
	fmt.Fprintf(stderr, "%s stopped.\n", title)
	return 0
}

// openLog opens the file log in the data folder dir. launchd gives the agents
// no stderr, so a crash of the runtime goes to the log too.
func openLog(dir string) (*os.File, error) {
	// ponytail: the log only grows; rotate it when it gets large.
	f, err := os.OpenFile(filepath.Join(dir, "log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, fmt.Errorf("the file log: %w", err)
	}
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		fmt.Fprintf(f, "Magos cannot write a crash to the log: %v\n", err)
	}
	return f, nil
}

// mcpOpts are the flags of `magos mcp`, both needed.
type mcpOpts struct {
	Core    string `long:"core" required:"true"`    // the socket of the core
	Session string `long:"session" required:"true"` // the session of the agent
}

// runMCP serves the tools of the agent of a task on stdin and stdout, and
// returns the exit code. The harness starts it, so it holds no data folder, and
// its log goes to stderr.
func runMCP(args []string, stderr io.Writer) int {
	var opts mcpOpts
	rest, err := goflags.NewParser(&opts, goflags.None).ParseArgs(args)
	if err != nil || len(rest) > 0 || opts.Core == "" {
		fmt.Fprint(stderr, "\"magos mcp\" needs --core <socket> and --session <id>, and takes no more.\nRun \"magos help\" for the flags.\n")
		return 2
	}
	session, err := uuid.Parse(opts.Session)
	if err != nil {
		fmt.Fprintf(stderr, "--session is %q, which is no id of a session.\nGive the id that Magos gave the session.\n", opts.Session)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := servo.RunMCP(ctx, servo.MCPConfig{Core: opts.Core, Session: session}, os.Stdin, os.Stdout); err != nil {
		return fail(stderr, "The tools stopped: "+err.Error(), "The agent works on without them.")
	}
	return 0
}

// validate gives the text that refuses the command, and "" when none does.
// Inside a Magos session, a command that would take a default folder is
// refused: a harness session that runs magos in a checkout of Magos must
// never reach the folders of the live core and Servo. MAGOS_SCRIPT_HARNESS,
// a hook of the tests that only the Servo reads, takes only "1".
func (o *servoOpts) validate(command string, isServo bool) string {
	if script := os.Getenv("MAGOS_SCRIPT_HARNESS"); isServo && script != "" && script != "1" {
		return fmt.Sprintf("MAGOS_SCRIPT_HARNESS is %q.\nSet it to 1, or unset it.\n", script)
	}
	if _, ok := os.LookupEnv("MAGOS_SESSION"); !ok || o.Data != "" && (!isServo || o.Core != "") {
		return ""
	}
	give := "Give --data <folder>."
	if isServo {
		give = "Give --data <folder> and --core <socket>."
	}
	return fmt.Sprintf("\"magos %s\" runs inside a Magos session, so it takes no default folder.\n%s\n", command, give)
}

// withDefaults fills each empty path with its folder of Magos in the config
// folder of the user: the data folder, named folder, and for the Servo the
// socket of the core.
func (o *servoOpts) withDefaults(folder string, isServo bool) error {
	if o.Data != "" && (!isServo || o.Core != "") {
		return nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return fmt.Errorf("find the config folder: %w", err)
	}
	if o.Data == "" {
		o.Data = filepath.Join(base, "Magos", folder)
	}
	if isServo && o.Core == "" {
		o.Core = filepath.Join(base, "Magos", "core", "magos.sock")
	}
	return nil
}

// fail prints what went wrong and the next step, and returns the exit code 1.
func fail(stderr io.Writer, problem, next string) int {
	fmt.Fprintf(stderr, "%s.\n%s\n", problem, next)
	return 1
}
