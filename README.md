# Xray Gateway Manager — прокси для YouTube на MikroTik

Настройте **выборочную маршрутизацию YouTube на MikroTik RouterOS 7** для Smart TV, компьютера или всей домашней сети. Роутер направляет отмеченные IPv4-соединения к адресам YouTube через Xray и VLESS. Остальной трафик продолжает идти через обычный WAN. Устанавливать приложение на телевизор не требуется.

[![Установить на MikroTik](docs/assets/install.svg)](docs/ROUTEROS.md) [![Настроить маршрутизацию](docs/assets/route.svg)](docs/ROUTEROS.md#routing) [![Скачать сборки](docs/assets/download.svg)](https://github.com/tarasnick1/xray-gateway-manager/releases/latest)

![Как MikroTik направляет YouTube через таблицу to-youtube и Xray, сохраняя основной маршрут WAN](docs/assets/routing-map.svg)

**Начните с одного устройства.** [Выберите TAR](docs/ROUTEROS.md#download), [подключите профиль VLESS](docs/ROUTEROS.md#config) и [проверьте шлюз](docs/ROUTEROS.md#gateway). Затем [настройте DNS](docs/ROUTEROS.md#dns) и [правила TCP и QUIC](docs/ROUTEROS.md#routing). После проверки видео на одном клиенте можно [подключить всю LAN](docs/ROUTEROS.md#lan).

**Исходный проект.** Шлюз основан на [romkazor/vless-hev-socks5-tunnel-mikrotik](https://github.com/romkazor/vless-hev-socks5-tunnel-mikrotik) ([исходный коммит](https://github.com/romkazor/vless-hev-socks5-tunnel-mikrotik/tree/e7fcb644ab5988555ba67201af3d477d7508e47e), [MIT](gateway/LICENSE.upstream)). Это самостоятельная сборка на базе исходного проекта. GitHub учитывает её как отдельный репозиторий. Здесь добавлены варианты ARMv5 и ARMv7, исправление приоритета маршрутов, тесты и панель на Go.

## Где взять прокси для MikroTik

Подойдёт совместимый сервер VLESS. Для прокси на роутере подготовьте `config.json` по [примеру](gateway/example/config.example.json). Локальная панель на Mac или NAS умеет загружать подписки ProtectConnect и проверять доступность YouTube.

[![Получить прокси в Telegram — ProtectNet VPN](docs/assets/proxy.svg)](https://t.me/ProtectNetVPN_bot?start=referral_249245365)

## Выберите установку

| Цель | Файлы релиза | Как проверить |
|---|---|---|
| hEX ARM без VFP или с ошибкой `Illegal instruction` | `xray-armv5.tar` | Лог `GATEWAY_READY`, ping и ARP |
| ARMv7 с VFPv3 и hard-float | `xray-armv7.tar` | Таблица 110 и клиентский TCP/UDP |
| Synology Intel / AMD | `xgm-panel-amd64.tar.gz` | `uname -m` показывает `x86_64` |
| Synology ARM64 | `xgm-panel-arm64.tar.gz` | `uname -m` показывает `aarch64` |

Для RouterOS дополнительно скачайте `config.example.json`, для NAS — `synology-compose.yaml`. Сверьте `SHA256SUMS`. В архивы не включены действующие профили провайдера. Пример нужно заполнить своими данными.

> Пользователям установленного xray-v5 стоит начать с [обновления и отката](docs/ROUTEROS.md#upgrade). В новой сборке правило veth выполняется после локальной доставки пакетов. Вводить исправление вручную после перезагрузки больше не требуется.

## Панель управления для Docker и Synology

[![Установить панель на Synology](docs/assets/synology.svg)](docs/SYNOLOGY.md)

[Панель по шагам со скриншотами](docs/PANEL.md) · [Архитектура](docs/ARCHITECTURE.md) · [Тестовый стенд Virtual DSM](lab/virtual-dsm/README.md)

![Списки YouTube и других сервисов в Xray Manager перед первой синхронизацией с MikroTik](docs/assets/services.png)

На скриншоте панель получила 192 домена YouTube. Динамические IPv4 появятся после DNS-запросов через роутер. Количество адресов зависит от сети и TTL.

### Что умеет панель

- Сверяет списки YouTube, Telegram, WhatsApp, Instagram и ChatGPT. Показывает изменения до отправки, поддерживает ручные исключения, предыдущий снимок и суточную синхронизацию.
- Загружает подписки ProtectConnect, тестирует узлы VLESS запросом HTTPS и переключает SOCKS5 на хосте панели после успешного теста.
- Показывает нагрузку процессора, прерывания и память RouterOS отдельно от метрик контейнера панели.
- На новой установке использует `admin` / `admin` и требует смены пароля до открытия функций управления.

- В сборке из исходников можно [создать сервис и управлять его правилами Mangle](docs/PANEL.md#service-routing), а также [передать профиль на xray-v5](docs/MIKROTIK-XRAY.md). Архивы панели v1.0.0 этих функций не содержат.

**Что включает проксирование.** «Авто» обновляет списки. Для нового сервиса откройте его карточку, отправьте список, выберите режим и подтвердите правила. Для первоначальной настройки нужны шлюз, действующая таблица и пара правил YouTube. Откройте **YouTube → Перенести правила в XGM**, чтобы сохранить шаблон и управлять этой парой из панели. Не удаляйте её перед переносом. Панель не создаёт таблицы, NAT и FastTrack. Выбор узла по умолчанию меняет только локальный SOCKS. Передачу файла нужно разрешить отдельно.

## Запуск из исходников

Нужны Go 1.26+, Python 3.9+, curl, Docker Engine с Buildx и Compose V2. Запускайте команды из корня клона. Используйте `amd64` для Intel/AMD или `arm64` для Apple Silicon.

```sh
git clone https://github.com/tarasnick1/xray-gateway-manager.git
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

## Частые вопросы

**Можно ли использовать proxy для YouTube только на телевизоре?** Да. Закрепите IP телевизора в DHCP и оставьте `src-address` с маской `/32`. Для подключения других устройств есть [отдельный шаг](docs/ROUTEROS.md#lan).

**Нужен ли Synology, чтобы запустить proxy для MikroTik?** Шлюз работает автономно на поддерживаемом ARM-роутере. Панель нужна для автоматизации списков, тестов подписки и мониторинга.

**Почему сайт открывается, а видео не загружается?** Проверьте `googlevideo.com`, счётчики UDP 443, FastTrack и DNS самого клиента. [Диагностика по симптомам](docs/ROUTEROS.md#diagnostics).

## Безопасность и зависимости

Храните `data/`, `config.json`, ссылки подписок, резервные копии и образы дисков вне Git. Не публикуйте доступ к панели, SOCKS5 или RouterOS REST в интернет. См. [меры защиты](SECURITY.md), [компоненты и лицензии](THIRD_PARTY.md) и [историю версий](CHANGELOG.md).
