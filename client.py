import socket
import threading

HOST = "127.0.0.1"
PORT = 6000

username = input("Nome: ")

sock = socket.socket()
sock.connect((HOST, PORT))
sock.send(username.encode())

def receive():
    while True:
        try:
            print(sock.recv(1024).decode(), end="")
        except:
            break

threading.Thread(target=receive, daemon=True).start()

while True:
    msg = input()
    sock.send(msg.encode())
