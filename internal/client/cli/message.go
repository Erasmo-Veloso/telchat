package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

const maxMessages = 100 // most that the API returns at once

func (a *app) messageCommand() *cobra.Command {
	return group("message", "Enviar e gerir mensagens",
		examples(`message send backend "olá pessoal"`, "message list backend --limit 20", `message search backend "deploy"`),
		a.messageSend(), a.messageList(), a.messageSearch(), a.messageEdit(), a.messageDelete(),
	)
}

// messageID finds a message by the start of its id.
func (a *app) messageID(ctx context.Context, roomID, prefix string) (string, error) {
	if isUUID(prefix) {
		return prefix, nil
	}
	messages, err := a.client.Messages(ctx, roomID, api.MessageQuery{Limit: maxMessages})
	if err != nil {
		return "", err
	}
	var matches []string
	for _, m := range messages {
		if strings.HasPrefix(m.ID, strings.ToLower(prefix)) {
			matches = append(matches, m.ID)
		}
	}
	switch len(matches) {
	case 0:
		return "", failf("Mensagem não encontrada: %s", prefix)
	case 1:
		return matches[0], nil
	}
	return "", failf("ID ambíguo '%s' — corresponde a %d mensagens. Usa mais caracteres.", prefix, len(matches))
}

// roomAndMessage finds a room and a message in it.
func (a *app) roomAndMessage(ctx context.Context, room, message string) (roomID, messageID string, err error) {
	if roomID, err = a.roomID(ctx, room); err != nil {
		return "", "", err
	}
	messageID, err = a.messageID(ctx, roomID, message)
	return roomID, messageID, err
}

func (a *app) printMessages(title string, messages []api.Message) {
	var rows [][]string
	for _, m := range messages {
		rows = append(rows, []string{hourMinute(m.CreatedAt), or(api.ShortID(m.ID)), m.Sender(), m.Content})
	}
	a.printTable(title, []column{{"Hora", dim}, {"ID", dim}, {"Autor", highlight}, {"Mensagem", plain}}, rows)
}

// hourMinute extracts HH:MM from a timestamp like 2026-03-02T12:01:33Z.
func hourMinute(timestamp string) string {
	if len(timestamp) < 16 {
		return "??:??"
	}
	return timestamp[11:16]
}

func (a *app) messageSend() *cobra.Command {
	return &cobra.Command{
		Use: "send ROOM CONTENT", Short: "Enviar uma mensagem para uma sala",
		Example:           examples(`message send backend "Deploy feito"`, `message send geral "bom dia!"`),
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeArgs(a.completeRooms),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			roomID, err := a.roomID(ctx, args[0])
			if err != nil {
				return err
			}
			if _, err := a.client.SendMessage(ctx, roomID, args[1]); err != nil {
				return err
			}
			a.success("Mensagem enviada.")
			return nil
		}),
	}
}

func (a *app) messageList() *cobra.Command {
	var limit int
	var before string
	cmd := &cobra.Command{
		Use: "list ROOM", Short: "Listar mensagens de uma sala",
		Example:           examples("message list backend", "message list backend --limit 50", "message list backend --before <msg-id>"),
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeArgs(a.completeRooms),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			roomID, err := a.roomID(ctx, args[0])
			if err != nil {
				return err
			}
			if before != "" {
				if before, err = a.messageID(ctx, roomID, before); err != nil {
					return err
				}
			}
			messages, err := a.client.Messages(ctx, roomID, api.MessageQuery{Before: before, Limit: limit})
			if err != nil {
				return err
			}
			if len(messages) == 0 {
				fmt.Fprintln(a.out, "Nenhuma mensagem.")
				return nil
			}
			// The order and the hint below are those of the Python client, which
			// expected the API to return the newest messages first. See issue #2.
			last := messages[len(messages)-1]
			slices.Reverse(messages)
			a.printMessages("Mensagens — "+args[0], messages)
			if len(messages) == limit {
				fmt.Fprintf(a.out, "\n  💡 Para ver mais: %s message list %s --before %s\n", appName, args[0], api.ShortID(last.ID))
			}
			return nil
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 20, "Número de mensagens")
	cmd.Flags().StringVar(&before, "before", "", "Buscar mensagens antes deste ID (paginação)")
	return cmd
}

func (a *app) messageSearch() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use: "search ROOM QUERY", Short: "Pesquisar mensagens numa sala",
		Example:           examples(`message search backend "deploy"`, `message search geral "reunião" --limit 5`),
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeArgs(a.completeRooms),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			roomID, err := a.roomID(ctx, args[0])
			if err != nil {
				return err
			}
			messages, err := a.client.Messages(ctx, roomID, api.MessageQuery{Search: args[1], Limit: limit})
			if err != nil {
				return err
			}
			if len(messages) == 0 {
				fmt.Fprintln(a.out, "Nenhuma mensagem encontrada.")
				return nil
			}
			a.printMessages(fmt.Sprintf("Resultados para '%s'", args[1]), messages)
			return nil
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 20, "Máximo de resultados")
	return cmd
}

func (a *app) messageEdit() *cobra.Command {
	return &cobra.Command{
		Use: "edit ROOM MESSAGE CONTENT", Short: "Editar uma mensagem",
		Long:              "Editar uma mensagem.\n\nAceita IDs parciais (primeiros 8 caracteres).",
		Example:           examples(`message edit backend a1b2c3d4 "texto corrigido"`),
		Args:              cobra.ExactArgs(3),
		ValidArgsFunction: completeArgs(a.completeRooms),
		RunE: a.authed(func(ctx context.Context, args []string) error {
			roomID, messageID, err := a.roomAndMessage(ctx, args[0], args[1])
			if err != nil {
				return err
			}
			if err := a.client.EditMessage(ctx, roomID, messageID, args[2]); err != nil {
				return err
			}
			a.success("Mensagem editada.")
			return nil
		}),
	}
}

func (a *app) messageDelete() *cobra.Command {
	cmd := &cobra.Command{
		Use: "delete ROOM MESSAGE", Short: "Apagar uma mensagem",
		Long:              "Apagar uma mensagem.\n\nAceita IDs parciais (primeiros 8 caracteres).",
		Example:           examples("message delete backend a1b2c3d4", "message delete backend a1b2c3d4 -y"),
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completeArgs(a.completeRooms),
	}
	yes := yesFlag(cmd)
	cmd.RunE = a.authed(func(ctx context.Context, args []string) error {
		if !*yes {
			if err := a.in.confirm("Apagar mensagem '%s'?", args[1]); err != nil {
				return err
			}
		}
		roomID, messageID, err := a.roomAndMessage(ctx, args[0], args[1])
		if err != nil {
			return err
		}
		if err := a.client.DeleteMessage(ctx, roomID, messageID); err != nil {
			return err
		}
		a.success("Mensagem apagada.")
		return nil
	})
	return cmd
}
