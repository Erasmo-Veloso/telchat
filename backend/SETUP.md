# 🚀 Setup & Execução - Chat Backend

## Checklist Rápido

- [ ] Docker instalado
- [ ] Docker Compose instalado

---

## Opção 1: Docker Compose (Recomendado para Desenvolvimento)

**✅ Vantagens:**

- Sem dependências no SO
- PostgreSQL e Redis pré-configurados
- Ambiente consistente
- Setup em 1 comando

### Passos

```bash
# 1. Clone/navegue ao projeto
cd c:\Projectos\chat-mvp\backend

# 2. Inicie os serviços
docker-compose up

# Saída esperada:
# api_1       | Running on http://0.0.0.0:8000
# postgres_1  | database system is ready to accept connections
# redis_1     | Ready to accept connections
```

**Services rodando:**

- API: `http://localhost:8000`
- Swagger: `http://localhost:8000/docs`
- PostgreSQL: `localhost:5432` (user: `chat`, pass: `chat`)
- Redis: `localhost:6379`

### Comandos Úteis

```bash
# Ver logs em tempo real
docker-compose logs -f api

# Executar migrações manualmente
docker-compose exec api alembic upgrade head

# Executar shell dentro do container
docker-compose exec api /bin/sh

# Parar tudo
docker-compose down

# Limpar volumes (reset database)
docker-compose down -v
```

---

## 🔄 Workflow: Criar Novas Migrations

Sempre que modificar `src/app/models/models.py`:

```bash
docker-compose exec api alembic revision --autogenerate -m "Description da mudança"
docker-compose exec api alembic upgrade head
```

---

## 🧪 Testar API

### Listar endpoints

```bash
curl http://localhost:8000/docs
# Abre Swagger UI no navegador
```

### Health check

```bash
curl http://localhost:8000/health
# {"status":"ok","version":"1.0.0"}
```

### Registrar usuário

```bash
curl -X POST http://localhost:8000/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "username": "testuser",
    "email": "test@example.com",
    "password": "Password123!"
  }'

# Response:
# {
#   "access_token": "eyJ0...",
#   "refresh_token": "eyJ0...",
#   "token_type": "bearer"
# }
```

### Usar token para requisições autenticadas

```bash
export TOKEN="<access_token_da_resposta_anterior>"

curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8000/api/v1/rooms
```

---

## 🐛 Troubleshooting

### Docker não inicia

```bash
# Verificar se Docker está rodando
docker --version

# Verificar logs detalhados
docker-compose logs

# Rebuild da imagem (se houver mudanças no Dockerfile)
docker-compose build --no-cache
docker-compose up
```

### "Connection refused" ao conectar na API

```bash
# Verificar se containers estão rodando
docker-compose ps

# Se algum container não está rodando, reiniciar tudo
docker-compose restart

# Ver logs detalhados da API
docker-compose logs api
```

### Database já existe (erro na primeira execução)

```bash
# Resetar database e volumes (APENAS DESENVOLVIMENTO!)
docker-compose down -v
docker-compose up
```

### WebSocket connection fail

```bash
# Verificar se está passando token correto
# URL deve ser: ws://localhost:8000/ws/rooms/{room_id}?token={jwt_token}

# Ver logs WebSocket
docker-compose logs api | grep ws
```

---

## 📋 Estrutura de Pastas Criada

```
c:\Projectos\chat-mvp\backend/
├── alembic/                    # Database migrations
│   ├── versions/              # Migration files (criados automaticamente)
│   ├── env.py                 # Configuração do Alembic
│   └── script.py.mako
├── src/app/                   # Código da application
│   ├── api/v1/endpoints/      # API routes
│   ├── core/                  # Config, security, logging
│   ├── db/                    # Database & Redis config
│   ├── models/                # SQLAlchemy models
│   ├── schemas/               # Pydantic schemas
│   ├── services/              # Business logic (extensível)
│   ├── websocket/             # WebSocket handlers
│   └── main.py                # FastAPI app
├── Dockerfile                 # Docker image
├── docker-compose.yml         # Services orchestration
├── pyproject.toml             # Dependencies & project config
├── .env.example               # Environment template
└── README.md                  # Documentation
```

---

## 🎯 Próximos Passos

1. **Inicie os containers:**

   ```bash
   docker-compose up
   ```

2. **Aplique migrations (se necessário):**

   ```bash
   docker-compose exec api alembic upgrade head
   ```

3. **Testar endpoints via Swagger:**
   - Abra `http://localhost:8000/docs`
   - Click em "Authorize" e use um JWT válido
   - Teste os endpoints

4. **Monitorar logs em tempo real:**
   ```bash
   docker-compose logs -f api
   ```

---

## 📞 Suporte

- **API Docs:** http://localhost:8000/docs
- **ReDoc:** http://localhost:8000/redoc
- **Health:** http://localhost:8000/health

---

**Última atualização:** 2026-02-23
