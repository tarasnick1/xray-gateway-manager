# Xray Gateway Manager

IPv4-шлюз Xray для **MikroTik RouterOS** и панель на Go для **Docker / Synology**. Шлюз работает автономно. Панель обновляет DNS и списки IP через HTTPS REST, показывает нагрузку и управляет отдельным локальным прокси.

[Скачать релиз](https://github.com/tarasnick1/xray-gateway-manager/releases/latest) · [Установка на MikroTik](docs/ROUTEROS.md) · [Установка на Synology](docs/SYNOLOGY.md) · [Панель на Mac](docs/PANEL.md) · [Архитектура](docs/ARCHITECTURE.md)

## Выберите установку

| Цель | Файлы релиза | Как проверить |
|---|---|---|
| hEX ARM без VFP или с ошибкой `Illegal instruction` | `xray-armv5.tar` | Лог `GATEWAY_READY`, ping и ARP |
| ARMv7 с VFPv3 и hard-float | `xray-armv7.tar` | Таблица 110 и клиентский TCP/UDP |
| Synology Intel / AMD | `xgm-panel-amd64.tar.gz` | `uname -m` показывает `x86_64` |
| Synology ARM64 | `xgm-panel-arm64.tar.gz` | `uname -m` показывает `aarch64` |

Для RouterOS дополнительно скачайте `config.example.json`, для NAS — `synology-compose.yaml`. Сверьте `SHA256SUMS`. В архивы не включены действующие профили провайдера. Пример нужно заполнить своими данными.

> Пользователям установленного xray-v5 стоит начать с [обновления и отката](docs/ROUTEROS.md#upgrade). В новой сборке правило veth выполняется после локальной доставки пакетов. Вводить исправление вручную после перезагрузки больше не требуется.

## Что умеет панель

- Сверяет списки YouTube, Telegram, WhatsApp, Instagram и ChatGPT. Показывает изменения до отправки, поддерживает ручные исключения, предыдущий снимок и суточную синхронизацию.
- Загружает подписки ProtectConnect, тестирует узлы VLESS запросом HTTPS и переключает SOCKS5 на хосте панели после успешного теста.
- Показывает нагрузку процессора, прерывания и память RouterOS отдельно от метрик контейнера панели.
- На новой установке использует `admin` / `admin` и требует смены пароля до открытия функций управления.

**Граница управления.** Выбор узла в панели меняет прокси на NAS или Mac. Шлюз на MikroTik использует свой `config.json`. Панель не меняет его, маршруты, firewall mangle и NAT.

## Запуск из исходников

Нужны Go 1.26+, Python 3.9+, curl, Docker Engine с Buildx и Compose V2. Запускайте команды из корня клона. Используйте `amd64` для Intel/AMD или `arm64` для Apple Silicon.

```sh
git clone git@github.com:tarasnick1/xray-gateway-manager.git
cd xray-gateway-manager
./build.sh arm64
docker compose up -d --build
```

Откройте [локальную панель](http://127.0.0.1:8787/). Первый запуск создаёт `data/`. Порты панели 8787 и SOCKS5 10881 привязаны к loopback. На удалённом NAS используйте [SSH-туннель](docs/SYNOLOGY.md).

| Команда | Результат |
|---|---|
| `make check` | Тесты Go с детектором гонок, vet, проверка shell, JSON и Compose |
| `make gateway` | Два проверенных TAR для MikroTik |
| `make vm` | Сборка шлюзов и проверка в Linux QEMU без внешнего прокси |
| `make synology` | Два Docker-архива и Compose для NAS |
| `./deploy/synology/test.sh` | Импорт и запуск обеих архитектур, нужен Docker с эмуляцией второй архитектуры |
| `make package` | Сборка комплекта в `release/` и вычисление SHA-256 |

Скрипты скачивают привязанные к контрольным суммам файлы Xray, HEV и CA. Сборка ARM не требует запуска целевой архитектуры. Подробности тестов и ограничений — в [описании архитектуры](docs/ARCHITECTURE.md).

## Безопасность и зависимости

Храните `data/`, `config.json`, ссылки подписок, резервные копии и образы дисков вне Git. Не публикуйте доступ к панели, SOCKS5 или RouterOS REST в интернет. См. [меры защиты](SECURITY.md), [компоненты и лицензии](THIRD_PARTY.md) и [историю версий](CHANGELOG.md).
