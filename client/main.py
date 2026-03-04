"""CLI entry-point para o chat TUI + comandos CLI.

O nome do comando é definido em ``client.constants.APP_CMD``.
Para alterar, edita essa constante e o entry-point em pyproject.toml.
"""

from __future__ import annotations

import click

from client.constants import APP_CMD
from client.app import ChatApp
from client.state.session import Session
from client.state.token_store import load_tokens

# Import command groups & commands
from client.cli.auth import login, logout, whoami, register
from client.cli.room import room
from client.cli.user import user
from client.cli.message import message


@click.group(invoke_without_command=True, help=f"""Chat de terminal — TUI + CLI com Textual & Click.

\b
Sem subcomando abre a interface gráfica (TUI).
Use os subcomandos para gerir salas, utilizadores e mensagens.

\b
Exemplos:
  {APP_CMD}                         abrir a TUI
  {APP_CMD} --room backend          abrir a TUI na sala 'backend'
  {APP_CMD} login -e user@ex.com    autenticar
  {APP_CMD} room list               listar as tuas salas
  {APP_CMD} message send geral "olá"  enviar mensagem
""")
@click.option("--room", "room_name", default=None, help="Abrir a TUI diretamente numa sala")
@click.pass_context
def cli(ctx: click.Context, room_name: str | None) -> None:
    if ctx.invoked_subcommand is not None:
        return  # a subcommand will handle it

    # No subcommand → launch TUI (requires prior authentication)
    tokens = load_tokens()
    if not tokens.get("access_token"):
        click.secho("\u2716 Não autenticado. Faz login primeiro:", fg="red", err=True)
        click.echo(f"  {APP_CMD} login -e EMAIL", err=True)
        click.echo(f"  {APP_CMD} register -u USER -e EMAIL", err=True)
        raise SystemExit(1)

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
