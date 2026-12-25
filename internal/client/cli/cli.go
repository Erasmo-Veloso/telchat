// Package cli implements the telchat command line.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
	"github.com/Erasmo-Veloso/telchat/internal/client/tui"
)

const appName = "telchat"

// failure is an error whose message is ready to be shown to the user. Any other
// error that reaches Main is a usage error reported by cobra.
type failure struct {
	msg string
}

func (f failure) Error() string { return f.msg }

func failf(format string, args ...any) error { return failure{fmt.Sprintf(format, args...)} }

// app is the state shared by all commands.
type app struct {
	client *api.Client
	in     *prompter
	out    io.Writer
}

// Main runs the program and returns its exit status.
func Main() int {
	store, err := api.DefaultTokenStore()
	if err != nil {
		printError(err.Error())
		return 1
	}
	a := &app{
		client: api.New(api.ServerURL(), store),
		in:     newPrompter(os.Stdin, os.Stderr),
		out:    os.Stdout,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	err = a.rootCommand().ExecuteContext(ctx)
	var f failure
	switch {
	case err == nil:
		return 0
	case errors.As(err, &f):
		printError(f.msg)
		return 1
	}
	printError(err.Error())
	return 2
}

func printError(msg string) {
	r := lipgloss.NewRenderer(os.Stderr)
	fmt.Fprintln(os.Stderr, r.NewStyle().Foreground(lipgloss.Color("1")).Render(msg))
}

func (a *app) success(format string, args ...any) {
	msg := api.PrintableLine(fmt.Sprintf(format, args...))
	fmt.Fprintln(a.out, lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Render(msg))
}

// explain turns API errors into messages for the user.
func explain(err error) error {
	var (
		f       failure
		auth    *api.AuthError
		network *api.NetworkError
	)
	switch {
	case err == nil:
		return nil
	case errors.As(err, &f):
		return f
	case errors.As(err, &auth):
		return failf("Sessão expirada. Execute:  %s login", appName)
	case errors.As(err, &network):
		return failf("Erro de rede: %v", err)
	}
	return failf("Erro: %s", api.Printable(err.Error()))
}

// run adapts a command that does not need a session.
func (a *app) run(f func(ctx context.Context, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		return explain(f(cmd.Context(), args))
	}
}

// authed adapts a command that needs a session.
func (a *app) authed(f func(ctx context.Context, args []string) error) func(*cobra.Command, []string) error {
	return a.run(func(ctx context.Context, args []string) error {
		if !a.client.LoggedIn() {
			return failf("Não autenticado. Execute:  %s login", appName)
		}
		return f(ctx, args)
	})
}

func (a *app) rootCommand() *cobra.Command {
	var room string
	root := &cobra.Command{
		Use:   appName,
		Short: "Chat de terminal — TUI + CLI",
		Long: `Chat de terminal — TUI + CLI.

Sem subcomando abre a interface gráfica (TUI).
Use os subcomandos para gerir salas, utilizadores e mensagens.`,
		Example: examples(
			"                              # abrir a TUI",
			"--room backend                # abrir a TUI na sala 'backend'",
			"login -e user@ex.com          # autenticar",
			"room list                     # listar as tuas salas",
			`message send geral "olá"      # enviar mensagem`,
		),
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: a.run(func(ctx context.Context, _ []string) error {
			if !a.client.LoggedIn() {
				return failf("✖ Não autenticado. Faz login primeiro:\n  %[1]s login -e EMAIL\n  %[1]s register -u USER -e EMAIL", appName)
			}
			msg, err := tui.Run(ctx, a.client, room)
			if err != nil {
				return err
			}
			if msg != "" {
				return failure{msg}
			}
			return nil
		}),
	}
	root.Flags().StringVar(&room, "room", "", "Abrir a TUI diretamente numa sala")
	root.RegisterFlagCompletionFunc("room", a.completeRooms)

	root.AddCommand(a.loginCommand(), a.registerCommand(), a.logoutCommand(), a.whoamiCommand())
	root.AddCommand(a.roomCommand(), a.messageCommand(), a.userCommand())
	return root
}

// examples formats example invocations for the help of a command.
func examples(lines ...string) string {
	for i, line := range lines {
		lines[i] = "  " + appName + " " + line
	}
	return strings.Join(lines, "\n")
}

// group returns a command that only has subcommands.
func group(use, short, example string, commands ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use: use, Short: short, Example: example,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(commands...)
	return cmd
}

func yesFlag(cmd *cobra.Command) *bool {
	return cmd.Flags().BoolP("yes", "y", false, "Confirmar sem perguntar")
}

// ── lookups ──────────────────────────────────────────────────────────

func isUUID(s string) bool { return len(s) == 36 && strings.Count(s, "-") == 4 }

// roomID finds one of the user's rooms by name or id.
func (a *app) roomID(ctx context.Context, name string) (string, error) {
	rooms, err := a.client.Rooms(ctx, "")
	if err != nil {
		return "", err
	}
	for _, r := range rooms {
		if r.Name == name || r.ID == name {
			return r.ID, nil
		}
	}
	return "", failf("Sala não encontrada: %s", name)
}

// userID finds a user by name. Ids are returned as they are.
func (a *app) userID(ctx context.Context, name string) (string, error) {
	if isUUID(name) {
		return name, nil
	}
	users, err := a.client.SearchUsers(ctx, name)
	if err != nil {
		return "", err
	}
	for _, u := range users {
		if strings.EqualFold(u.Username, name) {
			return u.ID, nil
		}
	}
	return "", failf("Utilizador não encontrado: %s", name)
}

// roomAndUser finds a room and a user.
func (a *app) roomAndUser(ctx context.Context, room, user string) (roomID, userID string, err error) {
	if roomID, err = a.roomID(ctx, room); err != nil {
		return "", "", err
	}
	userID, err = a.userID(ctx, user)
	return roomID, userID, err
}
