# chat-turma

Cliente de chat de terminal para salas de aula — TUI interativa + CLI completo.

![Python 3.11+](https://img.shields.io/badge/python-3.11%2B-blue)
![License MIT](https://img.shields.io/badge/license-MIT-green)

## Instalação

```bash
pip install chat-turma
```

## Configuração

Define o endereço do servidor (o professor dará este URL):

```bash
# Linux / macOS
export CHAT_SERVER_URL=http://SEU-SERVIDOR:8000

# Windows PowerShell
$env:CHAT_SERVER_URL = "http://SEU-SERVIDOR:8000"

# Windows CMD
set CHAT_SERVER_URL=http://SEU-SERVIDOR:8000
```

> Se não definires, aponta para `http://localhost:8000` por omissão.

Para tornar permanente, adiciona ao teu `.bashrc`, `.zshrc`, ou perfil do PowerShell.

## Uso rápido

### 1. Criar conta

```bash
telchat register -u MEU_NOME -e meu@email.com
```

### 2. Fazer login

```bash
telchat login -e meu@email.com
```

### 3. Abrir a interface gráfica (TUI)

```bash
telchat
```

Ou diretamente numa sala:

```bash
telchat --room geral
```

### 4. Comandos CLI

```bash
telchat room list                           # listar salas
telchat room create minha-sala              # criar sala
telchat room info backend                   # detalhes de uma sala
telchat room leave geral                    # sair de uma sala

telchat message send geral "olá pessoal"   # enviar mensagem
telchat message list geral --limit 20      # ver mensagens
telchat message search geral "deploy"      # pesquisar

telchat user show                           # ver perfil
telchat user search joao                    # encontrar utilizador
telchat whoami                              # sessão atual
telchat logout                              # terminar sessão
```

### 5. Ajuda

```bash
telchat --help
telchat room --help
telchat message --help
telchat user --help
```

## Atalhos na TUI

| Tecla | Ação |
|-------|------|
| `Ctrl+Q` | Sair |
| `Esc` | Focar no campo de texto |
| `Alt+↑` / `Alt+↓` | Mudar de sala |
| `Ctrl+F` | Pesquisar salas |
| `Enter` | Enviar mensagem |

## Tab-completion (opcional)

Para ativar auto-complete no terminal:

```bash
# Bash
eval "$(_TELCHAT_COMPLETE=bash_source telchat)"

# Zsh
eval "$(_TELCHAT_COMPLETE=zsh_source telchat)"

# Fish
_TELCHAT_COMPLETE=fish_source telchat | source
```

## Requisitos

- Python 3.11 ou superior
- Terminal com suporte a cores (qualquer terminal moderno)
