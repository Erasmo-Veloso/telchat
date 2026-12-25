package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

// askIfEmpty prompts for a flag the user did not set.
func (a *app) askIfEmpty(value *string, label string) (err error) {
	if *value == "" {
		*value, err = a.in.ask(label)
	}
	return err
}

func (a *app) loginCommand() *cobra.Command {
	var email string
	cmd := &cobra.Command{
		Use: "login", Short: "Autenticar e guardar sessão",
		Example: examples("login -e user@example.com"),
		Args:    cobra.NoArgs,
		RunE: a.run(func(ctx context.Context, _ []string) error {
			if err := a.askIfEmpty(&email, "Email"); err != nil {
				return err
			}
			password, err := a.in.password("Password")
			if err != nil {
				return err
			}
			err = a.client.Login(ctx, email, password)
			var auth *api.AuthError
			if errors.As(err, &auth) {
				return failf("Email ou password incorretos.")
			}
			if err != nil {
				return err
			}
			a.success("Autenticado como %s", email)
			return nil
		}),
	}
	cmd.Flags().StringVarP(&email, "email", "e", "", "Email do utilizador")
	return cmd
}

func (a *app) registerCommand() *cobra.Command {
	var username, email string
	cmd := &cobra.Command{
		Use: "register", Short: "Criar conta nova e autenticar",
		Example: examples("register -u joao -e joao@example.com"),
		Args:    cobra.NoArgs,
		RunE: a.run(func(ctx context.Context, _ []string) error {
			if err := a.askIfEmpty(&username, "Username"); err != nil {
				return err
			}
			if err := a.askIfEmpty(&email, "Email"); err != nil {
				return err
			}
			password, err := a.newPassword("Password", "Confirmar password")
			if err != nil {
				return err
			}
			if err := a.client.Register(ctx, username, email, password); err != nil {
				return err
			}
			a.success("Conta criada e autenticado como %s", username)
			return nil
		}),
	}
	cmd.Flags().StringVarP(&username, "username", "u", "", "Nome de utilizador (3-32 chars)")
	cmd.Flags().StringVarP(&email, "email", "e", "", "Email do utilizador")
	return cmd
}

// newPassword asks for a password twice.
func (a *app) newPassword(label, confirmLabel string) (string, error) {
	password, err := a.in.password(label)
	if err != nil {
		return "", err
	}
	confirmation, err := a.in.password(confirmLabel)
	if err != nil {
		return "", err
	}
	if password != confirmation {
		return "", failf("As passwords não coincidem")
	}
	return password, nil
}

func (a *app) logoutCommand() *cobra.Command {
	return &cobra.Command{
		Use: "logout", Short: "Terminar sessão e apagar tokens locais",
		Example: examples("logout"),
		Args:    cobra.NoArgs,
		RunE: a.authed(func(ctx context.Context, _ []string) error {
			if err := a.client.Logout(ctx); err != nil {
				return err
			}
			a.success("Logout realizado.")
			return nil
		}),
	}
}

func (a *app) whoamiCommand() *cobra.Command {
	return &cobra.Command{
		Use: "whoami", Short: "Mostrar o utilizador autenticado",
		Example: examples("whoami"),
		Args:    cobra.NoArgs,
		RunE: a.authed(func(ctx context.Context, _ []string) error {
			return a.showProfile(ctx, "Sessão atual", false)
		}),
	}
}

func (a *app) showProfile(ctx context.Context, title string, withDate bool) error {
	me, err := a.client.Me(ctx)
	if err != nil {
		return err
	}
	rows := [][]string{
		{"ID", me.ID},
		{"Username", me.Username},
		{"Email", me.Email},
		{"Status", me.Status},
	}
	if withDate {
		rows = append(rows, []string{"Criado em", me.CreatedAt})
	}
	a.printTable(title, []column{{"Campo", bold}, {"Valor", plain}}, rows)

	if len(me.Rooms) == 0 {
		return nil
	}
	rows = nil
	for _, r := range me.Rooms {
		rows = append(rows, []string{r.Name, r.Type, r.Role})
	}
	a.printTable(fmt.Sprintf("Salas (%d)", len(me.Rooms)),
		[]column{{"Nome", highlight}, {"Tipo", dim}, {"Cargo", dim}}, rows)
	return nil
}
