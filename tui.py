from prompt_toolkit import PromptSession
from prompt_toolkit.patch_stdout import patch_stdout
from client import ChatClient

username = input("Digite seu nickname: ")
client = ChatClient("127.0.0.1", 6000, username)

# Callback para exibir mensagem
def show(msg):
    print("\033[F\033[K" + msg)

client.on_message(show)

session = PromptSession()
with patch_stdout():
    while True:
        try:
            text = session.prompt(">> ")
            if text.strip():
                client.send(text)
        except KeyboardInterrupt:
            print("Saindo...")
            break
client.close()
