// Command magos is the Go program of Magos. Each command runs one role: the
// core or the Servo (docs/adr/0001).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/magos-ai/magos/apps/magos/internal/core"
	"github.com/magos-ai/magos/apps/magos/internal/servo"
)

const usage = `Usage: magos <command> [flags]

Commands:
  serve  Run the core.
  servo  Run the Servo.
  help   Show this help.

Flags:
  serve --data <folder> [--log]
  servo --data <folder> --core <socket> [--log]

--log writes the log to the file log in the data folder, not to stderr.
`

const (
	serveFlags = "--data <folder> and --log"
	servoFlags = "--data <folder>, --core <socket> and --log"
)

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
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "Unknown command %q.\nRun \"magos help\" for the commands.\n", args[0])
		return 2
	}

	// Each role has its own flags. The flag package prints nothing: only the
	// texts of magos reach the person.
	fs := flag.NewFlagSet("magos "+args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	data := fs.String("data", "", "")
	toFile := fs.Bool("log", false, "")
	var coreSocket *string
	if isServo {
		coreSocket = fs.String("core", "", "")
	}
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
		fmt.Fprintf(stderr, "\"magos %s\" takes only %s.\nRun \"magos help\" for the flags.\n", args[0], flags)
		return 2
	}

	if *data == "" || (isServo && *coreSocket == "") {
		base, err := os.UserConfigDir()
		if err != nil {
			return fail(stderr, "Magos cannot find the config folder: "+err.Error(), "Give the flags of \"magos "+args[0]+"\" with their folders.")
		}
		if *data == "" {
			*data = filepath.Join(base, "Magos", folder)
		}
		if isServo && *coreSocket == "" {
			*coreSocket = filepath.Join(base, "Magos", "core", "magos.sock")
		}
	}

	// The core makes each of its files for the person alone, as core.db with
	// each prompt (#65). The Servo keeps the umask: its harnesses write files
	// in the person's repositories.
	if !isServo {
		syscall.Umask(0o077)
	}
	if err := os.MkdirAll(*data, 0o700); err != nil {
		return fail(stderr, "Magos cannot make the folder "+*data+": "+err.Error(), "Give another --data.")
	}
	// MkdirAll keeps the owner and the mode of a folder that exists. In a
	// folder that others can open, they could read core.db or put a socket of
	// their own in place of magos.sock (#65).
	st, err := os.Stat(*data)
	if err != nil {
		return fail(stderr, "Magos cannot read the folder "+*data+": "+err.Error(), "Give another --data.")
	}
	if st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) || st.Mode().Perm()&0o077 != 0 {
		fmt.Fprintf(stderr, "Other users can open the folder %s.\nGive another --data, or run chmod 700 on the folder when it is yours.\n", *data)
		return 1
	}
	if *toFile {
		// ponytail: the log only grows; rotate it when it gets large.
		f, err := os.OpenFile(filepath.Join(*data, "log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return fail(stderr, "Magos cannot open the log in "+*data+": "+err.Error(), "Give another --data.")
		}
		defer f.Close()
		stderr = f
	}
	lock, err := os.OpenFile(filepath.Join(*data, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fail(stderr, "Magos cannot open the lock of "+*data+": "+err.Error(), "Give another --data.")
	}
	// The open file holds the lock until the role stops.
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			fmt.Fprintf(stderr, "Another %s runs on %s.\nStop it, or give another --data.\n", name, *data)
			return 1
		}
		return fail(stderr, "Magos cannot lock "+*data+": "+err.Error(), "Give another --data.")
	}

	// Ctrl-C stops the role, and so does the SIGTERM that launchd sends.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	title := "The " + name
	fmt.Fprintf(stderr, "%s runs.\nStop it with Ctrl-C.\n", title)
	if isServo {
		err = servo.Run(ctx, servo.Config{
			Dir:    *data,
			Core:   *coreSocket,
			Log:    stderr,
			Script: os.Getenv("MAGOS_SCRIPT_HARNESS") == "1",
		})
	} else {
		err = core.Run(ctx, core.Config{Dir: *data, Log: stderr, TestStop: os.Getenv("MAGOS_TEST_STOP")})
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s stopped: %v.\n", title, err)
		return 1
	}
	fmt.Fprintf(stderr, "%s stopped.\n", title)
	return 0
}

// fail prints what went wrong and the next step, and returns the exit code 1.
func fail(stderr io.Writer, problem, next string) int {
	fmt.Fprintf(stderr, "%s.\n%s\n", problem, next)
	return 1
}
