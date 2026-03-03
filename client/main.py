"""CLI entry-point for the chat TUI + CLI commands.

Usage:
    chat                                 open the TUI (auto-login if session persisted)
    chat --room NAME                     open the TUI directly in a room
    chat login -e EMAIL -p PASSWORD      authenticate and persist session
    chat logout                          revoke session
    chat whoami                          show current user
    chat room list | create | ...        room management
    chat user show | ...                 user management
    chat message send | list | ...       messaging
"""

from __future__ import annotations

import click

from client.app import ChatApp
from client.state.session import Session
from client.state.token_store import load_tokens

# Import command groups & commands
from client.cli.auth import login, logout, whoami, register
from client.cli.room import room
from client.cli.user import user
from client.cli.message import message


@click.group(invoke_without_command=True)
@click.option("--room", "room_name", default=None, help="Open TUI directly in a room")
@click.pass_context
def cli(ctx: click.Context, room_name: str | None) -> None:
    """Terminal chat client — TUI + CLI powered by Textual & Click."""
    if ctx.invoked_subcommand is not None:
        return  # a subcommand will handle it

    # No subcommand → launch TUI
    tokens = load_tokens()
    session: Session | None = None
    if tokens.get("access_token"):
        session = Session(
            access_token=tokens["access_token"],
            refresh_token=tokens.get("refresh_token"),
        )

    app = ChatApp(session=session, default_room=room_name)
    app.run()


# Register commands
cli.add_command(login)
cli.add_command(logout)
cli.add_command(whoami)
cli.add_command(register)
cli.add_command(room)
cli.add_command(user)
cli.add_command(message)


def main() -> None:
    cli()


if __name__ == "__main__":
    main()
