package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

func (a *app) userCommand() *cobra.Command {
	return group("user", "Gerir o teu perfil e utilizadores",
		examples("user show", "user search joao", "user update -u novo_nome"),
		a.userShow(), a.userUpdate(), a.userPassword(), a.userSearch(),
		a.userList(), a.userDeactivate(), a.userActivate(),
	)
}

func (a *app) userShow() *cobra.Command {
	return &cobra.Command{
		Use: "show", Short: "Mostrar o teu perfil",
		Args: cobra.NoArgs,
		RunE: a.authed(func(ctx context.Context, _ []string) error {
			return a.showProfile(ctx, "O teu perfil", true)
		}),
	}
}

func (a *app) userUpdate() *cobra.Command {
	var username, email string
	cmd := &cobra.Command{
		Use: "update", Short: "Atualizar o teu perfil (username e/ou email)",
		Example: examples("user update -u novo_nome", "user update -e novo@email.com"),
		Args:    cobra.NoArgs,
		RunE: a.authed(func(ctx context.Context, _ []string) error {
			if username == "" && email == "" {
				return failf("Informa pelo menos --username ou --email.")
			}
			u, err := a.client.UpdateProfile(ctx, username, email)
			if err != nil {
				return err
			}
			a.success("Perfil atualizado.")
			fmt.Fprintf(a.out, "  Username: %s\n  Email:    %s\n", u.Username, u.Email)
			return nil
		}),
	}
	cmd.Flags().StringVarP(&username, "username", "u", "", "Novo username")
	cmd.Flags().StringVarP(&email, "email", "e", "", "Novo email")
	return cmd
}

func (a *app) userPassword() *cobra.Command {
	return &cobra.Command{
		Use: "password", Short: "Alterar a tua senha",
		Example: examples("user password"),
		Args:    cobra.NoArgs,
		RunE: a.authed(func(ctx context.Context, _ []string) error {
			current, err := a.in.password("Senha atual")
			if err != nil {
				return err
			}
			password, err := a.newPassword("Nova senha", "Confirmar nova senha")
			if err != nil {
				return err
			}
			if err := a.client.ChangePassword(ctx, current, password); err != nil {
				return err
			}
			a.success("Senha alterada com sucesso.")
			return nil
		}),
	}
}

func (a *app) userSearch() *cobra.Command {
	return &cobra.Command{
		Use: "search QUERY", Short: "Pesquisar utilizadores por username",
		Example: examples("user search joao", "user search mar"),
		Args:    cobra.ExactArgs(1),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			users, err := a.client.SearchUsers(ctx, args[0])
			if err != nil {
				return err
			}
			if len(users) == 0 {
				fmt.Fprintln(a.out, "Nenhum utilizador encontrado.")
				return nil
			}
			var rows [][]string
			for _, u := range users {
				rows = append(rows, []string{u.Username, u.ID})
			}
			a.printTable(fmt.Sprintf("Resultados para '%s'", args[0]),
				[]column{{"Username", highlight}, {"ID", dim}}, rows)
			return nil
		}),
	}
}

func (a *app) userList() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "Listar todos os utilizadores (apenas admin)",
		Args: cobra.NoArgs,
		RunE: a.authed(func(ctx context.Context, _ []string) error {
			users, err := a.client.AllUsers(ctx)
			if err != nil {
				return err
			}
			if len(users) == 0 {
				fmt.Fprintln(a.out, "Nenhum utilizador.")
				return nil
			}
			var rows [][]string
			for _, u := range users {
				admin := ""
				if u.IsAdmin {
					admin = "✔"
				}
				rows = append(rows, []string{u.Username, u.Status, admin, u.ID})
			}
			a.printTable("Todos os utilizadores",
				[]column{{"Username", highlight}, {"Status", dim}, {"Admin", dim}, {"ID", dim}}, rows)
			return nil
		}),
	}
}

func (a *app) userDeactivate() *cobra.Command {
	cmd := &cobra.Command{
		Use: "deactivate USERNAME", Short: "Desativar um utilizador (apenas admin)",
		Long:              "Desativar um utilizador (apenas admin).\n\nAceita username ou UUID.",
		Example:           examples("user deactivate troll123", "user deactivate troll123 -y"),
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeArgs(a.completeUsers),
	}
	yes := yesFlag(cmd)
	cmd.RunE = a.authed(func(ctx context.Context, args []string) error {
		if !*yes {
			if err := a.in.confirm("Desativar o utilizador '%s'?", args[0]); err != nil {
				return err
			}
		}
		if err := a.setUserActive(ctx, args[0], false); err != nil {
			return err
		}
		a.success("Utilizador '%s' desativado.", args[0])
		return nil
	})
	return cmd
}

func (a *app) userActivate() *cobra.Command {
	return &cobra.Command{
		Use: "activate USERNAME", Short: "Ativar um utilizador (apenas admin)",
		// The API only finds active users by name, so in practice this needs an id.
		Long:              "Ativar um utilizador (apenas admin).\n\nAceita username ou UUID.",
		Example:           examples("user activate joao"),
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeArgs(a.completeUsers),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			if err := a.setUserActive(ctx, args[0], true); err != nil {
				return err
			}
			a.success("Utilizador '%s' ativado.", args[0])
			return nil
		}),
	}
}

func (a *app) setUserActive(ctx context.Context, name string, active bool) error {
	id, err := a.userID(ctx, name)
	if err != nil {
		return err
	}
	return a.client.SetUserActive(ctx, id, active)
}
