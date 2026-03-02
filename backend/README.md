# Chat MVP Backend

Backend para aplicação de chat em tempo real com WebSocket, autenticação JWT e suporte a múltiplas salas.

## 🏗️ Arquitetura

**Stack:**

- **FastAPI** - Web framework
- **PostgreSQL 16** - Database
- **Redis 7** - Cache e Pub/Sub
- **SQLAlchemy** - ORM async
- **Alembic** - Database migrations
- **JWT (python-jose)** - Autenticação
- **WebSocket** - Comunicação real-time
- **Pydantic** - Validação de dados
- **Bcrypt** - Hash de senhas

**Estrutura de diretórios:**

```
src/app/
├── main.py              # FastAPI app init
├── api/
│   └── v1/
│       ├── router.py    # Router aggregator
│       └── endpoints/   # API endpoints
├── core/
│   ├── config.py        # Configurações
│   ├── deps.py          # Dependências
│   ├── security.py      # JWT e hash
│   └── logging.py       # Logging estruturado
├── db/
│   ├── session.py       # SQLAlchemy setup
│   └── redis.py         # Redis conexão
├── models/
│   └── models.py        # SQLAlchemy models
├── schemas/             # Pydantic schemas
└── websocket/
    └── router.py        # WebSocket handler
```

## 🚀 Início Rápido

### Com Docker Compose (Recomendado)

```bash
# Build e start
docker-compose up -d

# Logs em tempo real
docker-compose logs -f api

# Parar
docker-compose down
```

A API está em `http://localhost:8000`

### Localmente (macOS/Linux)

**Pré-requisitos:**

- Python 3.13+
- PostgreSQL 16 rodando
- Redis 7 rodando

```bash
# Setup
python -m venv venv
source venv/bin/activate  # ou: venv\Scripts\activate (Windows)
pip install -e .

# Database setup
export DATABASE_URL="postgresql+asyncpg://chat:chat@localhost:5432/chat"
alembic upgrade head

# Run server
uvicorn app.main:app --reload
```

## 📊 Endpoints

### Auth

- `POST /api/v1/auth/register` - Registrar usuário
- `POST /api/v1/auth/login` - Login
- `POST /api/v1/auth/refresh` - Refresh token
- `POST /api/v1/auth/logout` - Logout

### Rooms

- `POST /api/v1/rooms` - Criar sala
- `GET /api/v1/rooms` - Listar salas do usuário
- `GET /api/v1/rooms/{room_id}` - Detalhes da sala
- `POST /api/v1/rooms/{room_id}/members/{user_id}` - Adicionar membro
- `DELETE /api/v1/rooms/{room_id}/members/{user_id}` - Remover membro

### Messages

- `GET /api/v1/rooms/{room_id}/messages` - Listar mensagens
- `POST /api/v1/rooms/{room_id}/messages` - Postar mensagem

### WebSocket

- `WS /ws/rooms/{room_id}?token=<jwt>` - Conexão WebSocket para room

## 🔐 Autenticação

Header obrigatório:

```
Authorization: Bearer <access_token>
```

Tokens JWT com expiração:

- **Access Token**: 15 minutos
- **Refresh Token**: 30 dias

## 🌍 Environment Variables

```env
ENV=development                          # development | production
DATABASE_URL=postgresql+asyncpg://...    # Connection string
REDIS_URL=redis://localhost:6379/0       # Redis connection
JWT_SECRET=change-me-in-production       # JWT signing key
JWT_ALGORITHM=HS256                      # JWT algorithm
ACCESS_TOKEN_EXPIRE_MINUTES=15           # Access token TTL
REFRESH_TOKEN_EXPIRE_DAYS=30             # Refresh token TTL
MAX_MESSAGE_SIZE_BYTES=4096              # Max message size
CORS_ORIGINS=*                           # CORS allowed origins
```

## 📝 Database Migrations

```bash
# Check status
alembic current
alembic history

# Create new migration (auto)
alembic revision --autogenerate -m "Description"

# Apply migrations
alembic upgrade head

# Rollback
alembic downgrade -1  # Descer 1 versão
alembic downgrade base  # Voltar ao início
```

## 🧪 Testing

```bash
# Run tests
pytest

# With coverage
pytest --cov=app

# Watch mode
pytest-watch
```

## 🔗 API Documentation

- Swagger UI: `http://localhost:8000/docs`
- ReDoc: `http://localhost:8000/redoc`
- Health check: `http://localhost:8000/health`

## 🔧 Troubleshooting

**"Connection refused" ao rodar localmente:**

```bash
# Verifique se PostgreSQL e Redis estão rodando
# macOS (com Homebrew):
brew services list

# Linux (systemd):
systemctl status postgresql redis-server
```

**Migrations fail:**

```bash
# Reset database (desenvolvimento apenas!)
alembic downgrade base
alembic upgrade head
```

**WebSocket auth fails:**

- Verifique se o token JWT é válido
- URL deve incluir `?token=<jwt>`

## 📦 Deployment

```bash
# Build image
docker build -t chat-api .

# Run container
docker run -p 8000:8000 \
  -e DATABASE_URL="..." \
  -e REDIS_URL="..." \
  -e JWT_SECRET="..." \
  chat-api
```

## 📄 License

MIT
