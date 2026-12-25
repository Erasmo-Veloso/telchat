# telchat

Chat de terminal em tempo real: TUI interativa + CLI completa, com servidor próprio. Escrito em Go.

- **`telchat`**: o cliente (este documento)
- **`telchat-server`**: o servidor ([backend/README.md](backend/README.md))

## Instalação

Requer Go 1.26 ou superior para compilar. O binário resultante não tem dependências.

```bash
go install github.com/Erasmo-Veloso/telchat/cmd/telchat@latest
```

Ou, a partir do código:

```bash
go build -o bin/ ./cmd/...
```

## Configuração

Define o endereço do servidor (por omissão, `http://localhost:8000`):

```bash
# Linux / macOS
export CHAT_SERVER_URL=http://SEU-SERVIDOR:8000

# Windows PowerShell
$env:CHAT_SERVER_URL = "http://SEU-SERVIDOR:8000"
```

## Uso rápido

```bash
telchat register -u MEU_NOME -e meu@email.com   # criar conta
telchat login -e meu@email.com                  # autenticar
telchat                                         # abrir a TUI
telchat --room geral                            # abrir a TUI numa sala
```

### Comandos

```bash
telchat room list                          # listar salas
telchat room create minha-sala             # criar sala (--private para privada)
telchat room info backend                  # detalhes de uma sala
telchat room add backend joao              # adicionar um utilizador
telchat room leave geral                   # sair de uma sala

telchat message send geral "olá pessoal"   # enviar mensagem
telchat message list geral --limit 20      # ver mensagens
telchat message search geral "deploy"      # pesquisar

telchat user show                          # ver perfil
telchat user search joao                   # encontrar utilizador
telchat whoami                             # sessão atual
telchat logout                             # terminar sessão
```

`telchat --help` e `telchat COMANDO --help` mostram todas as opções.

### Atalhos na TUI

| Tecla | Ação |
|-------|------|
| `Enter` | Enviar mensagem |
| `Alt+↑` / `Alt+↓` | Mudar de sala (ou clicar na sala) |
| `Ctrl+F` | Pesquisar salas |
| `Esc` | Voltar ao campo de texto |
| `PgUp` / `PgDn` | Percorrer as mensagens (ou roda do rato) |
| `Ctrl+Q` | Sair |

### Tab-completion

```bash
source <(telchat completion bash)       # Bash
source <(telchat completion zsh)        # Zsh
telchat completion fish | source        # Fish
```

## Desenvolvimento

```
cmd/telchat/          cliente
cmd/telchat-server/   servidor
internal/client/      API, WebSocket, CLI e TUI
internal/server/      HTTP, WebSocket, base de dados e migrations
backend/              Docker e configuração do servidor
```

```bash
go vet ./...
go test ./...
```

Os testes de integração do servidor só correm com PostgreSQL e Redis disponíveis. Cada teste usa um schema temporário:

```bash
docker compose -f backend/docker-compose.yml up -d postgres redis
TEST_DATABASE_URL=postgresql://chat:chat@localhost:5432/chat \
TEST_REDIS_URL=redis://localhost:6379/1 \
go test ./...
```

## Licença

[MIT](LICENSE)
