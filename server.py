import socket
import threading
import random
import redis
import time

# --- Configurações --- #
HOST = "127.0.0.1"
PORT = 6000

# --- Conexão Redis --- #
r = redis.Redis(host='localhost', port=6379, db=0, decode_responses=True)

# --- Estruturas em memória --- #
groups = {}   # gid -> {"owner": str, "mods": set, "banned": set, "clients": {}, "history": list}
clients = {}  # socket -> {"user": str, "group": str | None}

# --- Funções auxiliares --- #
def gen_group_id():
    return str(random.randint(1000, 9999))

def send(client, msg):
    try:
        client.send((msg + "\n").encode())
    except:
        pass

def role(gid, username):
    if username == groups[gid]["owner"]:
        return "owner"
    if username in groups[gid]["mods"]:
        return "mod"
    return "user"

# --- Redis helpers --- #
def save_group(gid):
    g = groups[gid]
    r.hset(f"group:{gid}", mapping={"owner": g["owner"]})
    r.delete(f"group:{gid}:mods")
    r.sadd(f"group:{gid}:mods", *g["mods"])
    r.delete(f"group:{gid}:banned")
    r.sadd(f"group:{gid}:banned", *g["banned"])
    r.delete(f"group:{gid}:history")
    if g["history"]:
        r.rpush(f"group:{gid}:history", *g["history"])

def load_group(gid):
    owner = r.hget(f"group:{gid}", "owner")
    mods = set(r.smembers(f"group:{gid}:mods"))
    banned = set(r.smembers(f"group:{gid}:banned"))
    history = r.lrange(f"group:{gid}:history", 0, -1)
    return {
        "owner": owner,
        "mods": mods,
        "banned": banned,
        "clients": {},
        "history": history
    }

def broadcast(gid, msg, exclude=None):
    # Histórico local
    groups[gid]["history"].append(msg)
    # Salvar no Redis
    r.rpush(f"group:{gid}:history", msg)
    # Publish/Subscribe
    r.publish(f"group:{gid}:channel", msg)
    # Enviar para clientes conectados neste servidor
    for c in groups[gid]["clients"]:
        if c != exclude:
            send(c, msg)

def listen_channel(gid, client):
    pubsub = r.pubsub()
    pubsub.subscribe(f"group:{gid}:channel")
    for message in pubsub.listen():
        if message['type'] == 'message':
            send(client, message['data'])

# --- Inicializar grupos do Redis --- #
for key in r.keys("group:*:owner"):
    gid = key.split(":")[1]
    groups[gid] = load_group(gid)
    print(f"Carregado grupo {gid} do Redis")

# --- Handler de clientes --- #
def handle(client):
    username = client.recv(1024).decode().strip()
    clients[client] = {"user": username, "group": None}
    send(client, "Bem-vindo! /create | /join <id>")

    while True:
        try:
            msg = client.recv(1024).decode().strip()
            if not msg:
                break
            if msg.startswith("/"):
                command(client, msg)
            else:
                gid = clients[client]["group"]
                if not gid:
                    send(client, "Entre num grupo primeiro.")
                else:
                    broadcast(gid, f"{username}: {msg}", client)
        except:
            break

    # Cleanup
    gid = clients[client]["group"]
    if gid and client in groups[gid]["clients"]:
        del groups[gid]["clients"][client]
        broadcast(gid, f"[{username} saiu]")
    client.close()

# --- Comandos --- #
def command(client, cmd):
    parts = cmd.split()
    username = clients[client]["user"]
    gid = clients[client]["group"]

    # --- CREATE --- #
    if parts[0] == "/create":
        gid = gen_group_id()
        groups[gid] = {
            "owner": username,
            "mods": set(),
            "banned": set(),
            "clients": {client: username},
            "history": []
        }
        clients[client]["group"] = gid
        save_group(gid)
        # Iniciar listener Pub/Sub
        threading.Thread(target=listen_channel, args=(gid, client), daemon=True).start()
        send(client, f"Grupo criado: {gid}")

    # --- JOIN --- #
    elif parts[0] == "/join":
        if len(parts) < 2:
            send(client, "Uso: /join <id>")
            return
        gid = parts[1]
        if gid not in groups:
            if r.exists(f"group:{gid}:owner"):
                groups[gid] = load_group(gid)
            else:
                send(client, "Grupo não existe.")
                return
        if username in groups[gid]["banned"]:
            send(client, "Você está banido deste grupo.")
            return

        groups[gid]["clients"][client] = username
        clients[client]["group"] = gid

        # Histórico recente
        for h in groups[gid]["history"][-20:]:
            send(client, h)

        broadcast(gid, f"[{username} entrou]", client)
        threading.Thread(target=listen_channel, args=(gid, client), daemon=True).start()
        save_group(gid)

    # --- LEAVE --- #
    elif parts[0] == "/leave":
        if gid and client in groups[gid]["clients"]:
            del groups[gid]["clients"][client]
            clients[client]["group"] = None
            broadcast(gid, f"[{username} saiu]")
            save_group(gid)

    # --- PROMOTE --- #
    elif parts[0] == "/promote":
        if not gid or role(gid, username) != "owner":
            send(client, "Apenas o owner pode promover.")
            return
        target = parts[1]
        groups[gid]["mods"].add(target)
        broadcast(gid, f"{target} agora é mod.")
        save_group(gid)

    # --- DEMOTE --- #
    elif parts[0] == "/demote":
        if not gid or role(gid, username) != "owner":
            send(client, "Apenas o owner pode rebaixar.")
            return
        target = parts[1]
        groups[gid]["mods"].discard(target)
        broadcast(gid, f"{target} não é mais mod.")
        save_group(gid)

    # --- KICK --- #
    elif parts[0] == "/kick":
        if not gid or role(gid, username) not in ("owner", "mod"):
            send(client, "Sem permissão.")
            return
        target = parts[1]
        for c, u in list(groups[gid]["clients"].items()):
            if u == target:
                del groups[gid]["clients"][c]
                clients[c]["group"] = None
                send(c, "Você foi removido do grupo.")
                broadcast(gid, f"{target} foi removido.")
                save_group(gid)

    # --- BAN --- #
    elif parts[0] == "/ban":
        if not gid or role(gid, username) not in ("owner", "mod"):
            send(client, "Sem permissão.")
            return
        target = parts[1]
        groups[gid]["banned"].add(target)
        broadcast(gid, f"{target} foi banido.")
        save_group(gid)

    # --- CLEAR --- #
    elif parts[0] == "/clear":
        if not gid or role(gid, username) != "owner":
            send(client, "Apenas o owner pode limpar.")
            return
        groups[gid]["history"].clear()
        broadcast(gid, "[Histórico apagado]")
        save_group(gid)

    else:
        send(client, "Comando desconhecido.")

# --- Servidor --- #
server = socket.socket()
server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
server.bind((HOST, PORT))
server.listen()
print("Servidor Redis rodando...")

while True:
    c, _ = server.accept()
    threading.Thread(target=handle, args=(c,), daemon=True).start()
