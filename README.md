# MikroTik FW/NAT Panel

Go + React ile RouterOS 7 REST üzerinden çoklu MikroTik yönetimi. Host’lar (`cp-1`, `app-2`…) kaynak olarak görünür; dst-nat kuralları comment konvansiyonuna göre (`cp-1 SSH`) üretilir.

## Özellikler

- Çoklu router envanteri (SQLite, şifreler AES-GCM)
- Host / port mapping CRUD
- Yeni cihazda **Yapılandır**: MGMT address-list, filter, masquerade bootstrap
- Docker ve Kubernetes desteği
- Tek binary (`embed` frontend)

## Gereksinimler

- Go 1.22+
- Node 20+
- MikroTik RouterOS 7 + REST (www / api grubu yetkili kullanıcı)

## Hızlı başlangıç (local)

```bash
cp .env.example .env
# PANEL_PASS ve PANEL_SECRET düzenle

make run
# http://localhost:8080
```

Veya ayrı ayrı:

```bash
cd web && npm install && npm run build
cp -R web/dist/. cmd/server/webdist/
export $(grep -v '^#' .env | xargs)
go run ./cmd/server
```

Geliştirmede UI için: backend `:8080`, frontend `cd web && npm run dev` (Vite proxy `/api`).

## Docker

```bash
cp .env.example .env
make up
make logs
make down
```

`.env` içindeki `PORT` host tarafındaki dış porttur (varsayılan `8080`). Container içi her zaman `:8080` dinler; örnek: `PORT=8181` → `8181:8080`.

Lokal `make run` için `HTTP_ADDR` kullanılır (Docker'dan bağımsız).

## Uzak sunucuya deploy

vcenter-auto-installer ile aynı model: `rsync` + uzakta `docker compose up`.

```bash
# İlk deploy (uzakta .env yoksa .env.example kopyalanır)
make deploy REMOTE=user@sunucu SSH_PORT=22

# Loglar
make remote-logs REMOTE=user@sunucu

# Durdur
make remote-down REMOTE=user@sunucu
```

Varsayılan uzak dizin: `/opt/mikrotik-fw-nat-panel` (`DIR=/home/...` ile değişir).

- Uzaktaki `.env` rsync ile **ezilmez** — sunucuda bir kez düzenleyin (`PANEL_PASS`, `PANEL_SECRET`).
- Uzak `data/` boşsa (henüz `panel.db` yok) lokal `./data` otomatik gönderilir.
- Uzakta data zaten varsa lokal data **gönderilmez** (üzerine yazılmaz).
- Sadece data göndermek için: `make deploy-data REMOTE=user@sunucu`
- Uzak sunucuda port için uzaktaki `.env` içinde `PORT=...` ayarlayın (rsync `.env`'i ezmez).

Sunucuda Docker ve **Docker Compose** kurulu olmalıdır (`docker compose` v2 veya `docker-compose` v1).

## Kubernetes

```bash
# Image’ı cluster’ın çekebileceği registry’ye push edin
docker build -t mikrotik-fw-nat-panel:latest .
# deploy/k8s/panel.yaml içindeki Secret değerlerini değiştirin
kubectl apply -f deploy/k8s/panel.yaml
```

Not: SQLite nedeniyle `replicas: 1` ve RWO PVC kullanılır.

## RouterOS hazırlığı

1. Kullanıcıya `read,write,api,rest-api` (veya yeterli grup) verin.
2. `www-ssl` / REST erişilebilir olsun (self-signed için panelde “Insecure TLS”).
3. Panelden router ekleyin: URL, WAN IP, WAN interface, MGMT CIDR.
4. Durum **Yapılandırılmalı** ise **Yapılandır** ile baseline uygulayın.
5. Hosts’tan sunucu ekleyin.

## Comment formatı

`{host} {service}` — örnek: `cp-1 SSH`, `tools HTTPS`

Baseline kurallar: `panel-baseline: ...`

## API özeti

| Method | Path | Açıklama |
|--------|------|----------|
| POST | `/api/login` | Panel girişi |
| GET | `/api/routers` | Router listesi |
| POST | `/api/routers/{id}/bootstrap` | Baseline dry-run/apply |
| GET | `/api/routers/{id}/hosts` | Host inventory |
| POST | `/api/routers/{id}/hosts` | Host + mapping oluştur |
| GET | `/api/health` | Health probe |

## Güvenlik

- Panel’i yalnızca MGMT ağından erişilir tutun.
- `PANEL_SECRET` en az 16 karakter; credential şifrelemesi için kullanılır.
- Prod’da mümkünse geçerli TLS sertifikası kullanın (`insecureTls: false`).
- `.env` ve `data/` asla commit edilmemeli (`.gitignore` ile dışlanır).
- İlk kurulumda `PANEL_PASS` ve `PANEL_SECRET` mutlaka değiştirilmeli (`.env.example` yalnızca yer tutucudur).
- `panel.db` router credential’ları (şifreli) içerir; backup’ları public paylaşılmamalı.
