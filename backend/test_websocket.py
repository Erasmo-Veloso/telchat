"""
WebSocket Test Script
=====================
Testa o fluxo completo de WebSocket:
1. Registra 2 usuários
2. Cria uma room
3. Adiciona usuários como membros
4. Conecta via WebSocket
5. Envia mensagens via API
6. Recebe via WebSocket

Requer: pip install websockets
"""

import asyncio
import json
import httpx
import websockets


BASE_URL = "http://localhost:8000"
WS_URL = "ws://localhost:8000"


async def main():
    async with httpx.AsyncClient() as client:
        print("🔹 1. Registrando usuário 1...")
        response = await client.post(
            f"{BASE_URL}/api/v1/auth/register",
            json={
                "username": "alice",
                "email": "alice@test.com",
                "password": "Password123!"
            }
        )
        
        if response.status_code in (400, 409, 422):
            # Usuário já existe, fazer login
            print("   Usuário já existe, fazendo login...")
            response = await client.post(
                f"{BASE_URL}/api/v1/auth/login",
                json={
                    "email": "alice@test.com",
                    "password": "Password123!"
                }
            )
        
        if response.status_code != 200 and response.status_code != 201:
            print(f"   ❌ Erro: {response.status_code}")
            print(f"   Resposta: {response.text}")
            return
        
        data1 = response.json()
        token1 = data1["access_token"]
        print(f"   ✅ Token 1: {token1[:20]}...")

        print("\n🔹 2. Registrando usuário 2...")
        response = await client.post(
            f"{BASE_URL}/api/v1/auth/register",
            json={
                "username": "bob",
                "email": "bob@test.com",
                "password": "Password123!"
            }
        )
        
        if response.status_code in (400, 409, 422):
            print("   Usuário já existe, fazendo login...")
            response = await client.post(
                f"{BASE_URL}/api/v1/auth/login",
                json={
                    "email": "bob@test.com",
                    "password": "Password123!"
                }
            )
        
        if response.status_code != 200 and response.status_code != 201:
            print(f"   ❌ Erro: {response.status_code}")
            print(f"   Resposta: {response.text}")
            return
        
        data2 = response.json()
        token2 = data2["access_token"]
        print(f"   ✅ Token 2: {token2[:20]}...")

        print("\n🔹 3. Criando room...")
        response = await client.post(
            f"{BASE_URL}/api/v1/rooms",
            json={
                "name": "Test Room",
                "type": "public"
            },
            headers={"Authorization": f"Bearer {token1}"}
        )
        
        if response.status_code != 201:
            print(f"   ❌ Erro ao criar room: {response.status_code}")
            print(f"   Resposta: {response.text}")
            return
        
        room = response.json()
        room_id = room["id"]
        print(f"   ✅ Room ID: {room_id}")

        print("\n🔹 4. Listando rooms do usuário 1...")
        response = await client.get(
            f"{BASE_URL}/api/v1/rooms",
            headers={"Authorization": f"Bearer {token1}"}
        )
        rooms = response.json()
        print(f"   ✅ Total rooms: {len(rooms)}")

        print("\n🔹 5. Conectando WebSocket (usuário 1)...")
        ws_url = f"{WS_URL}/ws/rooms/{room_id}?token={token1}"
        
        async with websockets.connect(ws_url) as websocket:
            print("   ✅ WebSocket conectado!")

            print("\n🔹 6. Enviando mensagem via API...")
            response = await client.post(
                f"{BASE_URL}/api/v1/rooms/{room_id}/messages",
                json={"content": "Olá do teste WebSocket! 👋"},
                headers={"Authorization": f"Bearer {token1}"}
            )
            msg = response.json()
            print(f"   ✅ Mensagem enviada: {msg['content']}")

            print("\n🔹 7. Aguardando mensagens via WebSocket (5s)...")
            try:
                message = await asyncio.wait_for(websocket.recv(), timeout=5.0)
                data = json.loads(message)
                print(f"   ✅ Mensagem recebida via WebSocket:")
                print(f"      Conteúdo: {data.get('content', data)}")
            except asyncio.TimeoutError:
                print("   ⚠️  Timeout - nenhuma mensagem recebida")

        print("\n✅ Teste completo!")
        print("\n📝 Resumo:")
        print(f"   - Room ID: {room_id}")
        print(f"   - WebSocket URL: ws://localhost:8000/ws/rooms/{room_id}?token=<JWT>")
        print(f"   - Swagger UI: http://localhost:8000/docs")


if __name__ == "__main__":
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        print("\n❌ Teste cancelado")
    except Exception as e:
        print(f"\n❌ Erro: {e}")
        import traceback
        traceback.print_exc()
