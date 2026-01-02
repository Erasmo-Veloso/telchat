import socket
import threading

class ChatClient:
    def __init__(self, host, port, username):
        self.host = host
        self.port = port
        self.username = username
        self.sock = socket.socket()
        self.sock.connect((host, port))
        self.sock.send(username.encode())
        self.callbacks = []

        # Inicia thread de recepção
        threading.Thread(target=self.listen, daemon=True).start()

    def send(self, msg):
        self.sock.send(msg.encode())

    def listen(self):
        while True:
            try:
                msg = self.sock.recv(1024).decode().strip()
                if msg:
                    for cb in self.callbacks:
                        cb(msg)
            except:
                break

    def on_message(self, callback):
        """Adiciona callback quando uma mensagem chega"""
        self.callbacks.append(callback)

    def close(self):
        self.sock.close()
