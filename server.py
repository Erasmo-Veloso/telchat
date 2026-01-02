import socket
import threading

HOST = "127.0.0.1"
PORT = 6000

clients = []

def broadcast(msg, sender):
    for c in clients:
        if c != sender:
            c.send(msg)

def handle(client):
    while True:
        try:
            msg = client.recv(1024)
            if not msg:
                break
            broadcast(msg, client)
        except:
            break
    clients.remove(client)
    client.close()

server = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
server.bind((HOST, PORT))
server.listen()

print(f"Servidor rodando em {HOST}:{PORT}")

while True:
    client, _ = server.accept()
    clients.append(client)
    threading.Thread(target=handle, args=(client,), daemon=True).start()
