# telchat-server

API REST e WebSocket do telchat. Usa PostgreSQL para os dados e Redis Pub/Sub para distribuir as mensagens em tempo real.

## Início rápido

### Com Docker Compose

```bash
cd backend
docker compose up -d --build
docker compose logs -f api
```

A API fica em `http://localhost:8000`. Para apagar também os dados: `docker compose down -v`.

### Localmente

Requer Go 1.26+, PostgreSQL 16 e Redis 7.

```bash
cd backend
cp .env.example .env        # e ajustar
go run ../cmd/telchat-server
```

O servidor lê a configuração do ambiente e do ficheiro `.env` no diretório atual. O endereço muda-se com `-addr` (por omissão `:8000`).

## Configuração

| Variável | Por omissão | |
|---|---|---|
| `ENV` | `development` | Apenas informativo |
| `DATABASE_URL` | `postgresql://chat:chat@localhost:5432/chat` | Também aceita `postgresql+asyncpg://` |
| `REDIS_URL` | `redis://localhost:6379/0` | |
| `JWT_SECRET` | `change-me-in-production` | **Obrigatório mudar em produção** |
| `JWT_ALGORITHM` | `HS256` | `HS256`, `HS384` ou `HS512` |
| `ACCESS_TOKEN_EXPIRE_MINUTES` | `15` | |
| `REFRESH_TOKEN_EXPIRE_DAYS` | `30` | |
| `MAX_MESSAGE_SIZE_BYTES` | `4096` | |
| `CORS_ORIGINS` | `*` | Lista separada por vírgulas ou array JSON |

## Migrations

São aplicadas automaticamente no arranque. Estão em `internal/server/migrations/`, com nomes `NNNN_<revisão>.sql`; para criar uma nova, basta acrescentar um ficheiro com o número seguinte.

A revisão atual fica na tabela `alembic_version`, a mesma que o antigo backend em Python usava, pelo que as bases de dados criadas por ele continuam a funcionar sem alterações.

## Endpoints

Todos sob `/api/v1`, com o cabeçalho `Authorization: Bearer <access_token>`, exceto `register`, `login` e `refresh`.

| | |
|---|---|
| `POST /auth/register`, `/auth/login`, `/auth/refresh`, `/auth/logout` | Sessões |
| `GET /auth/me` | Perfil e salas do utilizador |
| `GET /users?search=`, `GET /users/{id}` | Procurar utilizadores |
| `PATCH /users/me`, `PATCH /users/me/password` | Alterar o perfil |
| `GET /users/admin/all`, `PATCH /users/{id}/activate`, `…/deactivate` | Administração |
| `POST /rooms`, `GET /rooms`, `GET /rooms/{id}`, `DELETE /rooms/{id}` | Salas |
| `GET /rooms/{id}/members` | Membros |
| `POST`, `DELETE /rooms/{id}/members/{user_id}` | Adicionar, remover |
| `POST`, `DELETE /rooms/{id}/members/{user_id}/ban` | Banir, remover ban |
| `GET`, `POST /rooms/{id}/messages` | Listar (`search`, `before`, `limit`), enviar |
| `PATCH`, `DELETE /rooms/{id}/messages/{message_id}` | Editar, apagar |

Fora de `/api/v1`: `GET /health`, documentação em `/docs` e `/redoc`, e a especificação em `/openapi.json`. Esta é um ficheiro mantido à mão (`internal/server/openapi.json`): deve ser atualizado quando a API mudar.

### WebSocket

`/ws/rooms/{id}?token=<access_token>` envia os eventos de uma sala aos seus membros:

```jsonc
{"id": "…", "room_id": "…", "user_id": "…", "username": "…", "content": "…", "created_at": "…"}  // nova mensagem
{"type": "message_updated", "id": "…", "room_id": "…", "content": "…", "updated_at": "…"}
{"type": "message_deleted", "id": "…", "room_id": "…"}
```
