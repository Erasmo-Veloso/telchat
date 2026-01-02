import socket
import threading
import random

HOST = "127.0.0.1"
PORT = 6000

groups = {}
clients = {}

def generate_group_id():
    return str(random.randint(1000, 9999))

def broadcast(group_id, msg, sender=None):
    groups[group_id]["history"].append(msg)
    for c in groups[group_id]["clients"]:
        if c != sender:
            c.send(msg.encode())

def handle(client):
    username = client.recv(1024).decode().strip()
    clients[client] = {"user": username, "group": None}

    client.send(b"Bem-vindo! Use /create ou /join\n")

    while True:
        try:
            data = client.recv(1024).decode().strip()
            if not data:
                break

            if data.startswith("/"):
                process_command(client, data)
            else:
                group_id = clients[client]["group"]
                if group_id:
                    broadcast(group_id, f"{username}: {data}", client)
                else:
                    client.send(b"Entre num grupo primeiro.\n")
        except:
            break

    client.close()

def process_command(client, cmd):
    parts = cmd.split()
    username = clients[client]["user"]

    if parts[0] == "/create":
        password = parts[1] if len(parts) > 1 else None
        gid = generate_group_id()
        groups[gid] = {
            "password": password,
            "owner": username,
            "clients": [client],
            "history": []
        }
        clients[client]["group"] = gid
        client.send(f"Grupo criado: {gid}\n".encode())

    elif parts[0] == "/join":
        if len(parts) < 2:
            client.send(b"Uso: /join <id> [senha]\n")
            return

        gid = parts[1]
        pwd = parts[2] if len(parts) > 2 else None

        if gid not in groups:
            client.send(b"Grupo nao existe\n")
            return

        if groups[gid]["password"] and groups[gid]["password"] != pwd:
            client.send(b"Senha incorreta\n")
            return

        groups[gid]["clients"].append(client)
        clients[client]["group"] = gid

        for msg in groups[gid]["history"]:
            client.send((msg + "\n").encode())

        broadcast(gid, f"[{username} entrou]", client)

    elif parts[0] == "/leave":
        gid = clients[client]["group"]
        if gid:
            groups[gid]["clients"].remove(client)
            broadcast(gid, f"[{username} saiu]")
            clients[client]["group"] = None

    elif parts[0] == "/groups":
        for gid in groups:
            client.send(f"{gid}\n".encode())

    else:
        client.send(b"Comando desconhecido\n")

server = socket.socket()
server.bind((HOST, PORT))
server.listen()

print("Servidor rodando...")

while True:
    client, _ = server.accept()
    threading.Thread(target=handle, args=(client,), daemon=True).start()
