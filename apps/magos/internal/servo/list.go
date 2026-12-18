package servo

import (
	"cmp"
	"context"
	"errors"
	"os/exec"
	"strconv"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// list runs the list command of a connector that m holds, in the data folder
// of the Servo and with the PATH of the login shell, and sends its stdout in
// one last part on c. An error goes in that part: the first line of stderr
// that is not empty. The command ends after the listWait of the Servo, and
// when c closes.
func (s *servo) list(c *conn, m protocol.Fetch) {
	ctx, cancel := context.WithTimeout(context.Background(), s.listWait)
	defer cancel()
	go func() {
		select {
		case <-c.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	why := "the core sent no command"
	if argv := *m.Command; len(argv) > 0 {
		s.usePath()
		out, stderr, err := runCommand(ctx, s.cfg.Dir, argv, nil)
		switch {
		case err == nil && len(out) <= partBytes:
			c.write(protocol.Part{ID: m.ID, Data: out, Last: true})
			return
		case err == nil:
			why = "the list is longer than 1 MiB"
		case errors.Is(err, exec.ErrNotFound):
			why = argv[0] + " is not on the PATH of the login shell"
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			why = "the list took longer than " + strconv.Itoa(int(s.listWait.Seconds())) + " s"
		default:
			why = cmp.Or(firstLine(stderr), err.Error())
		}
	}
	c.write(protocol.Part{ID: m.ID, Last: true, Error: &why})
}
