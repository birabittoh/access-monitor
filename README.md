# SSH Access Monitor

Sistema di monitoraggio degli accessi SSH con notifiche Telegram in tempo reale.

## Funzionalità

- 📊 Monitora tutti gli accessi SSH accettati (password e publickey)
- 🔔 Invia notifiche Telegram per nuovi indirizzi IP
- 💾 Memorizza tutti gli accessi in database SQLite
- 🚫 Ignora automaticamente i duplicati
- 🌐 API REST per interrogare i dati

## Setup

### 1. Configurazione Telegram

1. Crea un bot con [@BotFather](https://t.me/botfather)
2. Ottieni il token del bot
3. Aggiungi il bot a un gruppo o usa la chat privata
4. Ottieni il chat ID usando [@userinfobot](https://t.me/userinfobot)

### 2. Configurazione Ambiente

Copia `.env.example` in `.env` e configura:

```bash
cp .env.example .env
nano .env
```

```env
SERVER_NAME=it-pom-o1239cs9
TELEGRAM_BOT_TOKEN=il_tuo_token_qui
TELEGRAM_CHAT_ID=il_tuo_chat_id_qui
```

### 3. Esecuzione con Docker

```bash
# Build e avvio
docker compose up -d

# Visualizza i log
docker compose logs -f

# Stop
docker compose down
```

### 4. Esecuzione Nativa (senza Docker)

Per eseguire senza Docker, configura sudo NOPASSWD per journalctl:

```bash
# Aggiungi al file /etc/sudoers.d/journalctl
echo "$USER ALL=(ALL) NOPASSWD: /usr/bin/journalctl" | sudo tee /etc/sudoers.d/journalctl
sudo chmod 0440 /etc/sudoers.d/journalctl
```

Poi esegui:

```bash
go mod download
go run main.go
```

## API Endpoints

### GET /api/accesses

Restituisce tutti gli accessi SSH registrati.

**Query parameters:**
- `limit`: Limita i risultati a 100 (opzionale)

**Esempio:**
```bash
curl http://localhost:8080/api/accesses?limit=100
```

**Response:**
```json
[
  {
    "id": 1,
    "timestamp": "2024-12-03T17:20:25Z",
    "method": "password",
    "username": "user",
    "ip": "5.59.249.72",
    "created_at": "2024-12-05T10:30:00Z"
  }
]
```

## Struttura Database

Tabella `ssh_accesses`:
- `id`: Primary key
- `timestamp`: Timestamp dell'accesso
- `method`: Metodo di autenticazione (password/publickey)
- `username`: Nome utente
- `ip`: Indirizzo IP
- `created_at`: Data di inserimento nel DB

**Unique index:** (timestamp, method, username, ip)

## Note

- Il programma controlla i log ogni 5 minuti
- Le notifiche vengono inviate solo per **nuovi** indirizzi IP
- I duplicati vengono automaticamente ignorati grazie all'indice unique
- Il database viene salvato in `./data/accesses.db`

## Notifiche Telegram

Quando viene rilevato un nuovo IP, riceverai un messaggio formattato:

```
⚠️ Warning! Access granted on SERVER_NAME

Method: password
Username: user
IP Address: 5.59.249.72
Time: 2024-12-05 10:30:00
```

## Troubleshooting

### Permessi journalctl

Se ricevi errori di permessi:

**Con Docker:** Il container usa `privileged: true` per accedere ai log di sistema

**Senza Docker:** Configura sudo NOPASSWD come descritto sopra, oppure aggiungi il tuo utente al gruppo systemd-journal:
```bash
sudo usermod -a -G systemd-journal $USER
```

### Database locked

Se il database risulta bloccato, assicurati che non ci siano altre istanze in esecuzione:
```bash
docker compose down
rm -f data/accesses.db-*
docker compose up -d
```
