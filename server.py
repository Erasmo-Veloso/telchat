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
    for c in groups[group_id]["clients"]:
        if c != sender:
            c.send((msg + "\n").encode())

def handle(client):
    username = client.recv(1024).decode().strip()
    clients[client] = {"user": username, "group": None}

    client.send(b"Bem-vindo! Use /create ou /join\n")

    while True:
        try:
            data = client.recv(1024).decode().strip()
            if not data:
                break

            if "/" in data:
                process_command(client, data)
                  # Echo command back to client
            else:
                group_id = clients[client]["group"]
                if group_id is None:
                    client.send(b"Entre num grupo primeiro.\n")
                else:
                    broadcast(group_id, f"{username}: {data}", client)

        except:
            break

    client.close()

def process_command(client, cmd):
    parts = cmd.split()
    username = clients[client]["user"]

    # CREATE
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
        client.send(f"Grupo criado e entrou: {gid}\n".encode())

    # JOIN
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

        client.send(f"Entrou no grupo {gid}\n".encode())
        broadcast(gid, f"[{username} entrou]", client)

    # LEAVE
    elif parts[0] == "/leave":
        gid = clients[client]["group"]
        if gid:
            groups[gid]["clients"].remove(client)
            clients[client]["group"] = None
            broadcast(gid, f"[{username} saiu]")

    # LIST GROUPS
    elif parts[0] == "/groups":
        if not groups:
            client.send(b"Nenhum grupo criado\n")
        for gid in groups:
            client.send((gid + "\n").encode())

    else:
        client.send(b"Comando desconhecido\n")

server = socket.socket()
server.bind((HOST, PORT))
server.listen()

print("Servidor rodando...")

while True:
    client, _ = server.accept()
    threading.Thread(target=handle, args=(client,), daemon=True).start()
