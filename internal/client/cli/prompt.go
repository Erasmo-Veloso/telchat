package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// prompter asks the user questions. It also works with piped input.
type prompter struct {
	file *os.File // for reading passwords without echo
	in   *bufio.Reader
	out  io.Writer
}

func newPrompter(in, out *os.File) *prompter {
	return &prompter{in, bufio.NewReader(in), out}
}

var errAborted = failure{"Cancelado."}

func (p *prompter) readLine() (string, error) {
	line, err := p.in.ReadString('\n')
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		return "", errAborted
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// ask asks until it gets a non-empty answer.
func (p *prompter) ask(label string) (string, error) {
	for {
		fmt.Fprintf(p.out, "%s: ", label)
		if answer, err := p.readLine(); err != nil || answer != "" {
			return answer, err
		}
	}
}

// password is like ask, without showing what is typed.
func (p *prompter) password(label string) (string, error) {
	if p.file == nil || !term.IsTerminal(int(p.file.Fd())) {
		return p.ask(label)
	}
	for {
		fmt.Fprintf(p.out, "%s: ", label)
		answer, err := term.ReadPassword(int(p.file.Fd()))
		fmt.Fprintln(p.out)
		if err != nil {
			return "", errAborted
		}
		if len(answer) > 0 {
			return string(answer), nil
		}
	}
}

// confirm returns an error unless the user agrees.
func (p *prompter) confirm(format string, args ...any) error {
	for {
		fmt.Fprintf(p.out, format+" [y/N]: ", args...)
		answer, err := p.readLine()
		if err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes", "s", "sim":
			return nil
		case "", "n", "no", "não", "nao":
			return errAborted
		}
	}
}
