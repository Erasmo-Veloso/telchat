import socket
import threading

HOST = "127.0.0.1"
PORT = 6000

username = input("Seu nome: ")

sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
sock.connect((HOST, PORT))

sock.send(f"[{username} entrou]\n".encode())

def receive():
    while True:
        try:
            print(sock.recv(1024).decode(), end="")
        except:
            break

threading.Thread(target=receive, daemon=True).start()

while True:
    msg = input()
    sock.send(f"{username}: {msg}\n".encode())
