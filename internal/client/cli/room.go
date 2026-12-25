package cli

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

func (a *app) roomCommand() *cobra.Command {
	return group("room", "Gerir salas de chat",
		examples("room list", "room create minha-sala", "room info backend", "room leave geral"),
		a.roomList(), a.roomSearch(), a.roomCreate(), a.roomInfo(), a.roomDelete(),
		a.roomLeave(), a.roomMembers(), a.roomAdd(), a.roomRemove(), a.roomBan(), a.roomUnban(),
	)
}

func (a *app) roomList() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "Listar salas a que pertences",
		Args: cobra.NoArgs,
		RunE: a.authed(func(ctx context.Context, _ []string) error {
			return a.showRooms(ctx, "", "As tuas salas")
		}),
	}
}

func (a *app) roomSearch() *cobra.Command {
	return &cobra.Command{
		Use: "search QUERY", Short: "Pesquisar salas por nome",
		Example: examples("room search back"),
		Args:    cobra.ExactArgs(1),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			return a.showRooms(ctx, args[0], fmt.Sprintf("Resultados para '%s'", args[0]))
		}),
	}
}

func (a *app) showRooms(ctx context.Context, search, title string) error {
	rooms, err := a.client.Rooms(ctx, search)
	if err != nil {
		return err
	}
	if len(rooms) == 0 {
		fmt.Fprintln(a.out, "Nenhuma sala encontrada.")
		return nil
	}
	var rows [][]string
	for _, r := range rooms {
		rows = append(rows, []string{r.Name, r.Type, r.ID})
	}
	a.printTable(title, []column{{"Nome", highlight}, {"Tipo", dim}, {"ID", dim}}, rows)
	return nil
}

func (a *app) roomCreate() *cobra.Command {
	var private bool
	cmd := &cobra.Command{
		Use: "create NAME", Short: "Criar uma nova sala",
		Example: examples("room create backend", "room create segredos --private"),
		Args:    cobra.ExactArgs(1),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			roomType := "public"
			if private {
				roomType = "private"
			}
			r, err := a.client.CreateRoom(ctx, args[0], roomType)
			if err != nil {
				return err
			}
			a.success("Sala criada: %s (%s)", r.Name, r.ID)
			return nil
		}),
	}
	cmd.Flags().BoolVar(&private, "private", false, "Criar sala privada")
	return cmd
}

// memberName returns the username if the server sent it, or a short id.
func memberName(m api.Member) string {
	if m.Username != "" {
		return m.Username
	}
	return or(api.ShortID(m.UserID))
}

func (a *app) roomInfo() *cobra.Command {
	return &cobra.Command{
		Use: "info ROOM", Short: "Mostrar detalhes de uma sala",
		Example:           examples("room info backend", "room info <room-uuid>"),
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeArgs(a.completeRooms),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			id, err := a.roomID(ctx, args[0])
			if err != nil {
				return err
			}
			r, err := a.client.Room(ctx, id)
			if err != nil {
				return err
			}
			members, err := a.client.Members(ctx, id)
			if err != nil {
				return err
			}
			a.printTable("Sala: "+r.Name, []column{{"Campo", bold}, {"Valor", plain}}, [][]string{
				{"ID", r.ID},
				{"Nome", r.Name},
				{"Tipo", r.Type},
				{"Criada em", r.CreatedAt},
				{"Membros", strconv.Itoa(len(members))},
			})
			var rows [][]string
			for _, m := range members {
				rows = append(rows, []string{memberName(m), m.Role, m.JoinedAt})
			}
			a.printTable("Membros", []column{{"Utilizador", highlight}, {"Cargo", dim}, {"Entrou em", dim}}, rows)
			return nil
		}),
	}
}

func (a *app) roomMembers() *cobra.Command {
	return &cobra.Command{
		Use: "members ROOM", Short: "Listar membros de uma sala",
		Example:           examples("room members backend"),
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeArgs(a.completeRooms),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			id, err := a.roomID(ctx, args[0])
			if err != nil {
				return err
			}
			members, err := a.client.Members(ctx, id)
			if err != nil {
				return err
			}
			var rows [][]string
			for _, m := range members {
				rows = append(rows, []string{memberName(m), m.Role, m.UserID})
			}
			a.printTable(fmt.Sprintf("Membros de '%s'", args[0]),
				[]column{{"Utilizador", highlight}, {"Cargo", dim}, {"ID", dim}}, rows)
			return nil
		}),
	}
}

func (a *app) roomDelete() *cobra.Command {
	cmd := &cobra.Command{
		Use: "delete ROOM", Short: "Apagar uma sala (apenas o dono)",
		Example:           examples("room delete teste", "room delete teste -y"),
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeArgs(a.completeRooms),
	}
	yes := yesFlag(cmd)
	cmd.RunE = a.authed(func(ctx context.Context, args []string) error {
		if !*yes {
			if err := a.in.confirm("Tens a certeza que queres apagar a sala '%s'? Esta ação é irreversível.", args[0]); err != nil {
				return err
			}
		}
		id, err := a.roomID(ctx, args[0])
		if err != nil {
			return err
		}
		if err := a.client.DeleteRoom(ctx, id); err != nil {
			return err
		}
		a.success("Sala '%s' apagada.", args[0])
		return nil
	})
	return cmd
}

func (a *app) roomLeave() *cobra.Command {
	cmd := &cobra.Command{
		Use: "leave ROOM", Short: "Sair de uma sala",
		Example:           examples("room leave geral", "room leave backend -y"),
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeArgs(a.completeRooms),
	}
	yes := yesFlag(cmd)
	cmd.RunE = a.authed(func(ctx context.Context, args []string) error {
		if !*yes {
			if err := a.in.confirm("Queres sair da sala '%s'?", args[0]); err != nil {
				return err
			}
		}
		id, err := a.roomID(ctx, args[0])
		if err != nil {
			return err
		}
		me, err := a.client.Me(ctx)
		if err != nil {
			return err
		}
		if err := a.client.RemoveMember(ctx, id, me.ID); err != nil {
			return err
		}
		a.success("Saíste da sala '%s'.", args[0])
		return nil
	})
	return cmd
}

// memberCommand returns a command that does something to a user in a room. If
// question is not empty, it is asked first. Both question and done are formats
// that take the user and the room.
func (a *app) memberCommand(name, short, question, done string, do func(ctx context.Context, roomID, userID string) error) *cobra.Command {
	cmd := &cobra.Command{
		Use: name + " ROOM USERNAME", Short: short,
		Long:              short + ".\n\nAceita username ou UUID.",
		Example:           examples("room "+name+" backend joao", "room "+name+" backend <user-uuid>"),
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeArgs(a.completeRooms, a.completeUsers),
	}
	yes := new(bool)
	if question != "" {
		yes = yesFlag(cmd)
	}
	cmd.RunE = a.authed(func(ctx context.Context, args []string) error {
		room, user := args[0], args[1]
		if question != "" && !*yes {
			if err := a.in.confirm(question, user, room); err != nil {
				return err
			}
		}
		roomID, userID, err := a.roomAndUser(ctx, room, user)
		if err != nil {
			return err
		}
		if err := do(ctx, roomID, userID); err != nil {
			return err
		}
		a.success(done, user, room)
		return nil
	})
	return cmd
}

func (a *app) roomAdd() *cobra.Command {
	return a.memberCommand("add", "Adicionar um utilizador a uma sala (owner/admin)",
		"", "Utilizador '%s' adicionado à sala '%s'.", a.client.AddMember)
}

func (a *app) roomRemove() *cobra.Command {
	return a.memberCommand("remove", "Remover um utilizador de uma sala",
		"Remover '%s' da sala '%s'?", "Utilizador '%s' removido da sala '%s'.", a.client.RemoveMember)
}

func (a *app) roomBan() *cobra.Command {
	return a.memberCommand("ban", "Banir um utilizador de uma sala",
		"Banir '%s' da sala '%s'?", "Utilizador '%s' banido da sala '%s'.", a.client.Ban)
}

func (a *app) roomUnban() *cobra.Command {
	return a.memberCommand("unban", "Remover ban de um utilizador",
		"", "Ban removido para '%s' na sala '%s'.", a.client.Unban)
}
