package cli

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const completionTimeout = 3 * time.Second

type completer = func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective)

// completeArgs completes each argument with the function in its position.
func completeArgs(completers ...completer) completer {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) >= len(completers) {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return completers[len(args)](cmd, args, prefix)
	}
}

// completeRooms completes the names of the user's rooms.
func (a *app) completeRooms(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	return a.complete(prefix, func(ctx context.Context) (names []string) {
		rooms, _ := a.client.Rooms(ctx, "")
		for _, r := range rooms {
			names = append(names, r.Name+"\t"+r.Type)
		}
		return names
	})
}

// completeUsers completes usernames.
func (a *app) completeUsers(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	if prefix == "" {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return a.complete(prefix, func(ctx context.Context) (names []string) {
		users, _ := a.client.SearchUsers(ctx, prefix)
		for _, u := range users {
			names = append(names, u.Username)
		}
		return names
	})
}

// complete offers the names that start with prefix. Without a session or a
// server it offers nothing: errors would mess up the user's prompt.
func (a *app) complete(prefix string, list func(context.Context) []string) ([]string, cobra.ShellCompDirective) {
	if !a.client.LoggedIn() {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx, cancel := context.WithTimeout(context.Background(), completionTimeout)
	defer cancel()
	var matches []string
	for _, name := range list(ctx) {
		if strings.HasPrefix(name, prefix) && !strings.ContainsAny(name, "\n\r\x1b") {
			matches = append(matches, name)
		}
	}
	return matches, cobra.ShellCompDirectiveNoFileComp
}
