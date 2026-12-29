# Прокси для YouTube на MikroTik RouterOS 7 — установка Xray и настройка маршрутизации

В этом руководстве настроим **proxy для MikroTik** с VLESS для одного телевизора, проверим доставку TCP и QUIC, затем распространим правила на остальные IPv4-клиенты. Для работы понадобятся поддержка контейнеров, профиль сервера и доступ к настройкам DNS и firewall.

[![Скачать готовые сборки Xray](assets/download.svg)](https://github.com/tarasnick1/xray-gateway-manager/releases/latest) [![Перейти к настройке маршрутизации](assets/route.svg)](#routing) [![Открыть инструкцию Synology](assets/synology.svg)](SYNOLOGY.md)

[Выбор ARM](#download) · [Подготовка и копия](#backup) · [Конфигурация VLESS](#config) · [Мост и veth](#bridge) · [Запуск](#gateway) · [DNS](#dns) · [Правила TCP и QUIC](#routing) · [Все устройства](#lan) · [REST API](#rest) · [Откат](#upgrade) · [Диагностика](#diagnostics)

![Путь видеотрафика от Smart TV через MikroTik и Xray и отдельный прямой маршрут в интернет](assets/routing-map.svg)

Механизм выбора работает по IP-адресам. Несколько сайтов могут использовать один адрес CDN. Совпадение с IP из списка не гарантирует принадлежность соединения только YouTube.

Эта инструкция рассчитана на **RouterOS 7.25.3, ARM 32-bit, IPv4**. Она проводит от чистого роутера до проверки одного клиента и затем всей LAN. Настраивайте из доверенной локальной сети в WinBox. Выполняйте блоки по одному. На действующем роутере сначала проверьте, какие объекты уже созданы.

> **Для действующего hEX с xray-v5** начните с [обновления](#upgrade). Повторно создавать мост, veth, DNS и таблицу маршрутизации не нужно. В старой версии ручная правка `ip rule` теряется при перезапуске. Образы из релиза применяют исправление при каждом запуске.

### Как пользоваться инструкцией

1. Подключитесь к роутеру из домашней сети. Откройте WebFig в браузере по настроенному адресу управления или войдите через WinBox. Оставьте действующее подключение к WinBox открытым на время работы.
2. Путь над снимком читается слева направо. Чтобы рассмотреть детали, нажмите на изображение. В WebFig нажмите **Advanced**, чтобы увидеть разделы в боковом меню. **Terminal** находится справа вверху. В WinBox аналогичный пункт называется **New Terminal**.
3. Выполняйте команды RouterOS по одной. В блоках с пометкой `sh` указан компьютер или оболочка контейнера. Строки с `add` создают объекты. Если уже выполнили команду, откройте существующую запись для сверки и не нажимайте **New** повторно.

**WebFig → верхняя панель → Advanced или Terminal**

![Верхняя панель WebFig с Safe Mode, Advanced и Terminal](assets/routeros/top.png)

Снимки WebFig сделаны на виртуальном роутере CHR 7.25.3. На нём видно расположение полей, но нет ARM-контейнера. Формы с примером заполнения сняты до сохранения. Для запуска нужны совместимый MikroTik и проверка по журналу из [шага 5](#gateway).

<a id="download"></a>

## 1. Что скачать

Сначала найдите **Architecture Name** и **Version**. Для этого руководства требуется значение `arm`. На скриншоте у виртуального роутера стоит `x86_64` — на таком устройстве остановитесь до загрузки ARM-образа. Выше на той же странице проверьте **Free HDD Space**.

**WebFig → Advanced → System → Resources → Architecture Name и Version**

![Архитектура и версия прошивки в нижней части Resources на тестовом CHR](assets/routeros/resources.png)

Откройте [последний релиз](https://github.com/tarasnick1/xray-gateway-manager/releases/latest). Скачайте **один** TAR шлюза, `SHA256SUMS` и `config.example.json`. Архивы `xgm-panel-*.tar.gz` предназначены для Docker на NAS.

**GitHub → tarasnick1/xray-gateway-manager → Releases → Latest → Assets**

![Файлы релиза с примером конфигурации, SHA256SUMS и двумя сборками для ARM](assets/routeros/release.png)

| Устройство | Файл |
|---|---|
| hEX, на котором обычный ARM-образ падал с `signal 4`, либо неизвестны возможности FPU | `xray-armv5.tar` |
| ARMv7 с аппаратным VFPv3 и совместимым ARM hard-float окружением | `xray-armv7.tar` |
| MIPS, MMIPS, SMIPS, TILE, ARM64 или x86 | Эти два файла для них не предназначены |

Имя hEX встречается у разных моделей. Сначала проверьте `architecture-name`. Одного вывода `uname -m = armv7l` недостаточно для выбора ARMv7. Начните с ARMv5 при сомнении. Примеры ниже используют ARMv5. Для ARMv7 замените имя файла при проверке и в `/container add`.

В **Finder → Программы → Утилиты → Терминал** перейдите в папку с файлами командой `cd ~/Downloads`, если браузер сохраняет их в «Загрузки». Сверяйте именно выбранные файлы. На Linux вместо `shasum -a 256 -c -` используйте `sha256sum -c -`.

```sh
grep -E '  (xray-armv5.tar|config.example.json)$' SHA256SUMS | shasum -a 256 -c -
```

Должно быть две строки `OK`. Сохраните TAR на компьютере для отката, на роутер загружайте без распаковки.

<a id="backup"></a>

## 2. Проверка роутера и резервная копия

Откройте **WebFig → Terminal** или **WinBox → New Terminal**. Первые команды показывают текущие настройки. Последняя сохраняет экспорт в файл `before-xgm.rsc`.

```routeros
/system resource print
/system package print
/system device-mode print
/file print
/disk print
/interface bridge print
/interface veth print detail
/ip address print
/ip firewall filter print
/ip firewall nat print
/ip firewall mangle print
/routing table print
/ip dns print
/ip dhcp-server network print
/export file=before-xgm
```

В **WinBox → Files** скачайте `before-xgm.rsc` на компьютер. В **Files → Backup** задайте имя и пароль, создайте резервную копию и скачайте файл `.backup`. Проверьте, что оба файла появились в папке загрузок. Отдельно сохраните конфигурацию Xray и прежний образ. Экспорт RouterOS не содержит файлов контейнера. Не публикуйте резервные копии. Для изменений сети используйте Safe Mode в WinBox или Ctrl+X в терминале. Применяйте небольшими шагами, подтвердите изменения перед плановой перезагрузкой.

В списке пакетов найдите строку **container**. На снимке есть только `routeros`, поэтому это пример устройства без нужного пакета.

**WebFig → Advanced → System → Packages → Packages**

![Список установленных пакетов RouterOS до установки container](assets/routeros/packages.png)

Установите пакет `container` из **[MikroTik Downloads](https://mikrotik.com/download) → Extra packages** для точной версии и архитектуры RouterOS, если его нет. Загрузите соответствующий NPK через Files, перезагрузите и проверьте `/system package print`. Если `container=no`, нужен физический доступ для подтверждения команды. Следуйте таймеру и подсказке устройства. Не удерживайте Reset при загрузке.

Проверьте строку **container** в выводе команды. При `yes` пропустите команду изменения режима. На стенде значение `no`.

**WebFig → Terminal → /system device-mode print**

![Вывод Device Mode, в котором параметр container имеет значение no](assets/routeros/device.png)

```routeros
/system device-mode update container=yes
```

После подтверждения и перезагрузки проверьте `/system device-mode print` и `/container print`. `fetch` для установки через Files не нужен. Выделите место одновременно под TAR, распакованные слои и временные файлы. Для постоянной работы предпочтителен отдельный диск ext4. В примере диск уже смонтирован как `disk1`. При использовании внутреннего хранилища уберите `disk1/` во всех путях, проверьте свободное место и сохранность файлов после перезагрузки. Не форматируйте диск с данными.

<a id="config"></a>

## 3. Адресный план и настройка прокси VLESS

Можно использовать свой сервер или совместимый профиль провайдера.

[![Получить прокси для YouTube в Telegram](assets/proxy.svg)](https://t.me/ProtectNetVPN_bot?start=referral_249245365)

### Адреса из примера

| Назначение | Пример |
|---|---|
| LAN, IP роутера | `bridge`, `192.168.88.1/24` |
| Тестовый клиент, NAS | `192.168.88.50`, `192.168.88.10` |
| Сеть контейнеров | `br-containers`, `172.30.90.1/24` |
| Интерфейс и IP шлюза | `veth-xray`, `172.30.90.2/24` |
| Имя контейнера и таблицы | `xray-gw`, `to-youtube` |

Адрес LAN и имя интерфейса найдёте в **WebFig → Advanced → IP → Addresses**. Замените LAN-интерфейс на фактический, например `br1`. Сети не должны пересекаться с LAN, VPN, WAN или Docker. При уже существующей сети сохраните её адреса и имена во всех командах. В командах RouterOS вводите только саму строку с ведущим `/`, без приглашения терминала.

Создайте на компьютере приватную копию примера. Впишите адрес, порт, UUID, SNI, Host и путь своего сервера. Образец рассчитан на VLESS поверх WebSocket с TLS и содержит заведомо фиктивный сервер. Для Reality или XHTTP замените весь outbound по данным провайдера. Подписка и URI `vless://` сами по себе не являются файлом Xray.

```sh
umask 077
cp config.example.json config.json
chmod 600 config.json
```

Откройте `config.json` в редакторе обычного текста. В примере строки 10–11 отвечают за сервер и идентификатор, 14–16 — за транспорт, TLS и путь. Значения с `example.org` и нулевой идентификатор замените данными профиля. Сохраните файл без дополнительного расширения `.txt`.

**GitHub → Code → gateway → example → config.example.json**

![Файл конфигурации VLESS с учебным сервером и разделами inbounds и outbounds](assets/routeros/config.png)

Сохраните один SOCKS inbound с `listen=127.0.0.1`, `port=1080`, `udp=true`. Не публикуйте SOCKS на LAN. В образе нет geoip.dat и geosite.dat. Внешний профиль с такими зависимостями потребует адаптации. Для проверки синтаксиса в Docker с поддержкой эмуляции ARM после редактирования можно выполнить

```sh
docker load -i xray-armv5.tar
docker run --rm --network none --platform linux/arm/v5 \
  -v "$PWD/config.json:/etc/xray/config.json:ro" \
  local/xgm-gateway:26.12.22-armv5 check
```

`Configuration OK` подтверждает корректность структуры. Подключение к серверу проверяется отдельно. В **WinBox → Files** создайте `disk1/xray-config`, загрузите туда только `config.json`. TAR поместите в `disk1/`. Если используется прежнее монтирование, положите файл в его существующий `src`.

Чтобы проверить файлы, откройте **Files**. На снимке показан начальный список. В результате должны быть видны `disk1/xray-armv5.tar` и `disk1/xray-config/config.json`. Если каталога `disk1` нет, вернитесь к [выбору хранилища](#backup).

**WebFig → Advanced → Files → File**

![Список файлов с колонками File Name и Type и кнопкой New](assets/routeros/file-menu.png)

<a id="bridge"></a>

## 4. Изолированный мост и выход в интернет

Здесь создаётся отдельная сеть между роутером и Xray. На мосту `br-containers` будет адрес `172.30.90.1`, а на виртуальном интерфейсе контейнера — `172.30.90.2`. Если заполняете форму по снимку только для ознакомления, закройте её кнопкой **Cancel** перед вводом команд.

**WebFig → Advanced → Bridge → Bridge → New → General → Name**

![Имя отдельного моста br-containers в форме New Interface](assets/routeros/bridge.png)

Только при отсутствии этих объектов выполните

```routeros
/interface bridge add name=br-containers comment="XGM gateway"
/ip address add address=172.30.90.1/24 interface=br-containers comment="XGM bridge"
/interface veth add name=veth-xray address=172.30.90.2/24 gateway=172.30.90.1
/interface bridge port add bridge=br-containers interface=veth-xray
/interface bridge port print where interface=veth-xray
/interface list member print where list=WAN
/ip firewall nat print where chain=srcnat
```

В **IP → Addresses** проверьте адрес моста. В **Bridge → Ports** найдите строку с `Interface = veth-xray` и `Bridge = br-containers`. Затем откройте вкладку **NAT** и проверьте существующие правила. На стенде вкладка пуста, на домашнем роутере обычно уже есть правила.

**WebFig → Advanced → IP → Firewall → NAT**

![Вкладка NAT и кнопка добавления правила в IP Firewall](assets/routeros/nat.png)

Обычный `masquerade out-interface-list=WAN` без ограничения источника уже обслуживает контейнер, если реальный выход входит в WAN. Если подходящего правила нет и WAN настроен, добавьте только для подсети контейнера

```routeros
/ip firewall nat add chain=srcnat src-address=172.30.90.0/24 out-interface-list=WAN action=masquerade comment="XGM container WAN"
```

Для PPPoE без списка WAN укажите `out-interface=pppoe-out1` вместо `out-interface-list=WAN` с реальным именем. Проверьте порядок NAT и фильтрации. При строгом forward разрешите из LAN только нужные потоки в `br-containers` и от `172.30.90.2` к настроенным DNS и серверу через WAN. Обратные пакеты должны проходить по established,related. Запретите новые подключения из контейнера к управляющим портам роутера и в доверенные сети. Не добавляйте общий `accept forward` и не объединяйте мост контейнера с LAN.

<a id="gateway"></a>

## 5. Импорт и запуск

### 5.1. Подключите файл конфигурации

В **WinBox → Containers → Mounts** откройте список монтирований. Либо выполните команды ниже в **WinBox → New Terminal**. Сверьте источник на диске и каталог внутри контейнера. Параметр `mode=ro` означает доступ только для чтения.

```routeros
/container mounts print detail
/file print where name~"xray"
```

Если списка `xray-config` нет, создайте его один раз

```routeros
/container mounts add list=xray-config src=disk1/xray-config dst=/etc/xray mode=ro
```

### 5.2. Импортируйте TAR и дождитесь распаковки

Откройте **WinBox → New Terminal**. После импорта состояние появится в **WinBox → Containers**. На чистой установке выберите новый пустой root-dir. Дождитесь окончания распаковки, когда флаг `E` сменится на `S` без ошибки.

```routeros
/container add name=xray-gw file=disk1/xray-armv5.tar interface=veth-xray root-dir=disk1/xray-gw-root mountlists=xray-config dns=9.9.9.9 logging=yes start-on-boot=no comment="XGM gateway"
/container print detail
```

### 5.3. Запустите контейнер и проверьте журнал

После появления `S` выполните команды ниже. При ошибке распаковки сначала проверьте имя TAR и свободное место. Пока не включайте маршрутизацию.

```routeros
/container start [find where name="xray-gw"]
/container print detail
/log print where topics~"container"
/ping 172.30.90.2 count=5
/ip arp print detail where address=172.30.90.2
```

В окне **WebFig → Advanced → Log** можно пользоваться переключателем **Filter**. Чтобы сразу отобрать сообщения контейнеров, введите команду из блока выше в терминале.

**WebFig → Terminal → /log print where topics~"container"**

![Ввод команды отбора сообщений контейнеров RouterOS](assets/routeros/read-log.png)

Пример строк успешного запуска с hEX. В старой установке контейнер назывался `xray-v5`. В новой слева будет имя `xray-gw`.

```text
xray-v5: SOCKS ready on 127.0.0.1:1080
xray-v5: GATEWAY_READY veth-xray -> tun0 -> Xray (IPv4)
```

### 5.4. Проверьте связь с контейнером

Для проверки без терминала укажите в **Ping To** IP контейнера, нажмите **+** у **Packet Count**, введите `5` и нажмите **Start**. Ожидаются пять ответов. При тайм-аутах проверьте [мост и порт](#bridge), затем откройте **IP → ARP** и найдите IP контейнера.

**WebFig → Advanced → Tools → Ping → General**

![Параметры проверки адреса 172.30.90.2 пятью пакетами](assets/routeros/ping.png)

Переходите дальше, если видны флаг `R`, обе строки готовности и MAC-адрес в ARP со статусом `reachable` либо `stale`. Войдите в контейнер из терминала RouterOS.

```routeros
/container shell xray-gw
```

Только в оболочке Linux с приглашением `/ #` выполните

```sh
ip addr
ip rule
ip route show table 110
ping -c 3 172.30.90.1
ping -c 3 9.9.9.9
exit
```

В RouterOS 7.25.3 ожидаемый порядок — `local` с приоритетом 200, `iif veth-xray lookup 110` с 1000, затем `main`. В таблице 110 должен быть `default dev tun0`. Ping проверяет связь контейнера с внешней сетью. Для проверки прохода через Xray нужен клиентский запрос.

<a id="dns"></a>

## 6. Как добавить домены YouTube в DNS и address-list MikroTik

Клиенты должны использовать DNS роутера. Проверьте DHCP и настройки телевизора. Если требуется `allow-remote-requests=yes`, сначала ограничьте входящие DNS-запросы TCP/UDP 53 доверенными сетями и заблокируйте внешние обращения со всех WAN, включая IPv6. Проверьте порядок правил перед включением. Не открывайте публичный резолвер.

```routeros
/ip dns print
/ip dns static print detail where address-list="youtube"
/ip firewall address-list print count-only where list="youtube"
```

Если DNS-защита уже настроена, но DNS-клиенты отключены, выполните `/ip dns set allow-remote-requests=yes`. Выберите один из способов наполнения списка.

### Способ А. Через панель

Настройте [HTTPS REST](#rest), откройте «Списки сервисов → YouTube → Сравнить с RouterOS». Просмотрите изменения, примените, затем при необходимости включите «Авто». Кнопка «Обновить IP» запрашивает контрольные имена и считывает динамические адреса.

В разделе «Домены и IP» выберите YouTube и найдите `googlevideo`. Этот домен нужен для загрузки видео. Наличие домена в панели и наличие действующего адреса в RouterOS проверяются отдельно.

**Xray Manager → Домены и IP → YouTube → Поиск → googlevideo**

![Поиск googlevideo.com в списке доменов YouTube](assets/googlevideo.png)

При сверке проверьте, какие записи созданы вручную. На тестовом CHR панель нашла 191 совпадение и сохранила существующее правило для `youtube.com`. Подтверждайте только ожидаемые изменения.

**Xray Manager → Списки сервисов → YouTube → Сравнить с RouterOS**

![Предпросмотр синхронизации с XGM-Lab, где сохраняется ручное правило youtube.com](assets/youtube-sync.png)

### Способ Б. Вручную

На пустом списке добавьте записи ниже. Замените `9.9.9.9` на доступный DNS при необходимости. Существующие одноимённые правила проверьте до добавления.

```routeros
/ip dns static add name=youtube.com type=FWD forward-to=9.9.9.9 match-subdomain=yes address-list=youtube comment="XGM manual DNS"
/ip dns static add name=googlevideo.com type=FWD forward-to=9.9.9.9 match-subdomain=yes address-list=youtube comment="XGM manual DNS"
/ip dns static add name=ytimg.com type=FWD forward-to=9.9.9.9 match-subdomain=yes address-list=youtube comment="XGM manual DNS"
/ip dns static add name=youtubei.googleapis.com type=FWD forward-to=9.9.9.9 match-subdomain=yes address-list=youtube comment="XGM manual DNS"
/ip dns static add name=youtube.googleapis.com type=FWD forward-to=9.9.9.9 match-subdomain=yes address-list=youtube comment="XGM manual DNS"
/ip dns static add name=youtu.be type=FWD forward-to=9.9.9.9 match-subdomain=yes address-list=youtube comment="XGM manual DNS"
/ip dns static add name=youtube-nocookie.com type=FWD forward-to=9.9.9.9 match-subdomain=yes address-list=youtube comment="XGM manual DNS"
```

В WebFig откройте **IP → DNS → Static**. В примере строка `youtube.com` с комментарием WinBox добавлена вручную, а записи с префиксом `xgm:` созданы панелью. В колонке Type проверьте `FWD`.

**WebFig → Advanced → IP → DNS → Static**

![RouterOS WebFig на тестовом CHR с правилами DNS Static и ручной записью youtube.com](assets/webfig-dns.png)

### Проверка после любого из двух способов

Запросите `nslookup www.youtube.com 192.168.88.1` с клиента. Проверьте появление IP в списке. Записи зависят от запросов и TTL. Собственный DoH/DoT клиента может обойти DNS роутера. Общие адреса CDN могут захватить и посторонние сайты. Данный маршрут не управляет IPv6.

Откройте **Address Lists**. Включите **Filter**, в поле **List** выберите `youtube`. Смотрите на столбец **Address**. На снимке показано расположение вкладки, строки другого сервиса для проверки YouTube не учитывайте. Если нужных строк нет, сначала разберитесь с DNS.

**WebFig → Advanced → IP → Firewall → Address Lists → Filter**

![Вкладка Address Lists с колонками List и Address](assets/routeros/address-list.png)

<a id="routing"></a>

## 7. Маршрутизация YouTube через Xray для одного клиента

Закрепите адрес телевизора в **IP → DHCP Server → Leases** через Make Static или используйте существующий статический IP. В примере это `192.168.88.50`. Возьмите адрес устройства, с которого действительно будете смотреть видео.

Найдите телевизор по имени или MAC-адресу из настроек сети телевизора. Запишите IP из столбца **Address**. На стенде нет клиентов DHCP. Если у вас список тоже пуст, уточните, какое устройство выдаёт IP-адреса.

**WebFig → Advanced → IP → DHCP Server → Leases**

![Вкладка Leases для поиска адреса телевизора](assets/routeros/leases.png)

### Таблица маршрутизации и правила mangle

Убедитесь, что нужных маршрутов и правил ещё нет. **FastTrack обрабатывает основную таблицу.** При активном FastTrack исключите из него выбранные соединения в обе стороны. Для короткого теста в Safe Mode можно временно отключить конкретные активные правила FastTrack через WinBox, предварительно записав их состояние. Существующие соединения могут сохранить прежний путь. Запускайте новое воспроизведение после изменения правил. Не очищайте целиком таблицу соединений.

```routeros
/ip firewall filter print detail where action=fasttrack-connection
/routing table print
/ip route print detail where routing-table=to-youtube
/ip firewall mangle print detail
```

Создавайте только отсутствующие объекты. Маршрут по умолчанию добавляется исключительно в `to-youtube`. Для существующего маршрута `YouTube via Xray` с тем же шлюзом оставьте его на месте. На уже настроенной LAN не дублируйте mangle.

```routeros
/routing table add name=to-youtube fib
/ip route add dst-address=0.0.0.0/0 gateway=172.30.90.2@main routing-table=to-youtube distance=1 comment="XGM YouTube route"
/ip firewall mangle add chain=prerouting in-interface=bridge src-address=192.168.88.50/32 dst-address-list=youtube dst-address-type=!local protocol=tcp dst-port=80,443 action=mark-routing new-routing-mark=to-youtube passthrough=no comment="XGM YouTube TCP" disabled=yes
/ip firewall mangle add chain=prerouting in-interface=bridge src-address=192.168.88.50/32 dst-address-list=youtube dst-address-type=!local protocol=udp dst-port=443 action=mark-routing new-routing-mark=to-youtube passthrough=no comment="XGM YouTube QUIC" disabled=yes
/ip route print detail where routing-table=to-youtube
```

### Сверьте таблицу и маршрут

В таблице `to-youtube` должен быть установлен флажок **FIB**. Откройте уже созданную запись. На снимках ниже показаны поля на этапе ввода.

**WebFig → Advanced → Routing → Tables → New → Name и FIB**

![Имя таблицы to-youtube и включённый флажок FIB](assets/routeros/table.png)

Найдите строку с комментарием `XGM YouTube route`. Проверьте **Dst. Address** и **Gateway**. Ниже в форме обязательно проверьте **Routing Table = to-youtube**. Если там указано `main`, не сохраняйте такой маршрут.

**WebFig → Advanced → IP → Routes → New → General**

![Назначение 0.0.0.0/0 и шлюз 172.30.90.2@main в форме маршрута](assets/routeros/route.png)

### Как сверить настройки в WebFig

Откройте **IP → Firewall → Mangle**. Если уже выполнили команды, откройте созданное правило. Не создавайте дубликат. На скриншоте показана часть вкладки General до выбора LAN-интерфейса. Флажок Enabled снят на время настройки.

**WebFig → Advanced → IP → Firewall → Mangle → New → General (TCP)**

![Форма Mangle в RouterOS с адресом телевизора, списком youtube и TCP-портами 80 и 443](assets/webfig-mangle.png)

Во втором правиле сверьте **Protocol = udp** и **Dst. Port = 443**. Кнопка **+** раскрывает необязательное поле. Флажок **Enabled** оставьте снятым до проверки обоих правил.

**WebFig → Advanced → IP → Firewall → Mangle → New → General (QUIC)**

![Настройка UDP на порт 443 для одного телевизора и списка youtube](assets/routeros/quic.png)

| Поле WebFig | Правило TCP | Правило QUIC |
|---|---|---|
| Chain | `prerouting` | `prerouting` |
| Src. Address | `192.168.88.50/32` | `192.168.88.50/32` |
| In. Interface | LAN-мост `bridge` | LAN-мост `bridge` |
| Dst. Address List | `youtube` | `youtube` |
| Dst. Address Type | инверсия `local` | инверсия `local` |
| Protocol / Dst. Port | `tcp` / `80,443` | `udp` / `443` |
| Action / New Routing Mark | `mark-routing` / `to-youtube` | `mark-routing` / `to-youtube` |
| Passthrough | выключен | выключен |

### Проверка трафика и нагрузки

Ожидается активный маршрут с `immediate-gw=172.30.90.2%br-containers`. Проверьте, что более ранние правила prerouting не завершают обработку и не конфликтуют с IPsec, PCC и другими VPN. Ограничение `in-interface=bridge` не даёт отправить собственный трафик Xray обратно в туннель. Включайте поэтапно

```routeros
/ip firewall mangle enable [find where comment="XGM YouTube TCP"]
/ip firewall mangle enable [find where comment="XGM YouTube QUIC"]
/ip firewall mangle print stats where comment~"^XGM YouTube"
/interface monitor-traffic veth-xray once
/system resource cpu print
```

Откройте видео на тестовом устройстве, повторите последние три команды. Должны расти счётчики TCP или QUIC и проходить трафик через veth. Убедитесь, что другие сайты работают как раньше. Если UDP у провайдера недоступен, выключение маркировки QUIC отправит UDP в основной маршрут. Для проверки TCP используйте клиент с выключенным QUIC. Счётчики доказывают выбор пути на маршрутизаторе, но сами по себе не подтверждают доступность удалённого сервера.

Сравните значения **PACKETS** и **BYTES** до и после запуска нового видео. Если оба счётчика стоят на нуле, проверьте адрес телевизора, DNS и FastTrack. Рост только одного счётчика допустим.

**WebFig → Terminal → /ip firewall mangle print stats**

![Команда просмотра счётчиков правил XGM YouTube](assets/routeros/counters.png)

В «Обзоре» сравните загрузку ядер и память до воспроизведения и во время него. На скриншоте слева — тестовый RouterOS CHR, справа — контейнер панели. По этим данным нельзя оценить пропускную способность hEX.

**Xray Manager → Обзор → графики нагрузки**

![Графики нагрузки CPU и памяти RouterOS и контейнера панели Xray](assets/resources.png)

<a id="lan"></a>

### Как направить YouTube через прокси для всех устройств LAN

Если нужен только телевизор, оставьте оба правила с `/32` и включите автозапуск контейнера последней командой. Для всей подсети убедитесь, что оба правила относятся к нужному LAN-мосту.

После проверки замените адрес одного клиента подсетью LAN и включите автозапуск

```routeros
/ip firewall mangle set [find where comment="XGM YouTube TCP"] src-address=192.168.88.0/24
/ip firewall mangle set [find where comment="XGM YouTube QUIC"] src-address=192.168.88.0/24
/container set [find where name="xray-gw"] start-on-boot=yes
```

Проверьте поле **Src. Address** отдельно в TCP и QUIC. На снимке показано значение для всей подсети. При изменении существующего правила откройте его по комментарию и не добавляйте копию.

**WebFig → Advanced → IP → Firewall → Mangle → XGM YouTube QUIC → General → Src. Address**

![Поле источника после замены одного клиента подсетью 192.168.88.0/24](assets/routeros/lan.png)

Для гостевых VLAN и других сервисов создайте отдельные правила с подходящими интерфейсами, списками и портами. Исключения FastTrack сохраните для всех задействованных клиентов. При остановке контейнера маркированные соединения могут пропасть. Автоматического переключения в WAN нет.

<a id="rest"></a>

## 8. Связь панели с RouterOS по HTTPS

Панель можно запустить на [Synology](SYNOLOGY.md) или [Mac](PANEL.md). Шлюз работает и без неё. Пример использует IP NAS `192.168.88.10` и IP роутера `192.168.88.1`. Учитывайте фактический адрес источника после NAT.

### Подготовьте HTTPS

В WinBox проверьте дату, NTP, IP → Services → www-ssl и существующие сертификаты. Если сервис уже настроен, не затирайте привязки и ограничения доступа. На новой установке создайте сертификат с закрытым ключом и SAN адреса роутера. Ниже показан отдельный локальный CA. Если шаблон xgm-tls уже есть, не создавайте его повторно. При занятом reverse-proxy порте 443 выберите свободный порт, например 8443, и укажите его также в адресе панели и правилах input.

```routeros
/certificate add name=xgm-ca common-name=xgm-ca key-usage=key-cert-sign,crl-sign days-valid=3650
/certificate sign xgm-ca
/certificate add name=xgm-tls common-name=xgm-router subject-alt-name=IP:192.168.88.1 key-usage=digital-signature,key-encipherment,tls-server days-valid=365
/certificate sign xgm-tls ca=xgm-ca
/certificate print detail where name="xgm-tls"
/ip service print detail where name="www-ssl"
```

Дождитесь выпуска сертификата. Только для ранее неиспользуемого www-ssl выполните следующую команду. Она заменяет список разрешённых адресов сервиса. Оставьте доступ к WinBox. Ограничьте порт 443 в input доверенным адресом NAS. Не открывайте его со стороны WAN.

```routeros
/ip service set [find where name="www-ssl"] disabled=no certificate=xgm-tls port=443 tls-version=only-1.2 address=192.168.88.10/32
/user group add name=xgm-sync policy=read,write,api,rest-api
```

Проверьте **Available From**, **Certificate** и **TLS Version**. При работе через WebFig ограничение **Available From** может прервать текущий сеанс. Сохраните независимый доступ через WinBox.

**WebFig → Advanced → IP → Services → www-ssl**

![Порт 443, ограничение адресом NAS и сертификат xgm-tls](assets/routeros/ssl-example.png)

### Создайте пользователя для панели

В System → Users создайте пользователя `xgm` с уникальным длинным паролем, группой `xgm-sync` и Allowed Address `192.168.88.10/32`. Право write широкое, оно распространяется на конфигурацию RouterOS. Используйте отдельную учётную запись. Разрешите DNS NAS → роутер по UDP/TCP 53 для контрольных запросов. Не используйте admin роутера.

На стенде ранее созданная группа называется `xgm`. При выполнении команд выше в поле **Group** выберите `xgm-sync`. В поле **Allowed Address** укажите IP компьютера или NAS, с которого роутер получает запросы.

**WebFig → Advanced → System → Users → Users → New**

![Форма пользователя REST с ограничением по адресу NAS и пустыми полями пароля](assets/routeros/user.png)

### Проверьте сертификат и подключение

Откройте **WinBox → System → Certificates → xgm-tls**. Сверьте SHA-256 сертификата по доверенному каналу. Если в WinBox показан только короткий отпечаток, экспортируйте публичный сертификат без ключа из WinBox, скачайте его на Mac и выполните `openssl x509 -in xgm-tls.crt -noout -fingerprint -sha256`. Для DER добавьте `-inform DER`. Нужны 64 шестнадцатеричных знака. Не копируйте префикс `SHA256 Fingerprint=`.

В «Подключении» укажите `https://192.168.88.1` без `/rest` и завершающего слеша, логин, пароль и проверенный отпечаток. Сохраните. При смене подключения автоотправка отключается, нужно заново сверить списки. При перевыпуске сертификата обновите отпечаток и пароль в панели. При HTTP 403 проверьте rest-api и доступность REST по HTTPS для вашей версии.

**Xray Manager → Управление → Подключение → Проверить и сохранить**

![Форма подключения к RouterOS с полями адреса, логина, пароля и SHA-256](assets/panel/router.png)

После подключения откройте [Списки сервисов → YouTube](PANEL.md#lists). Перед отправкой проверьте имя роутера в шапке панели.

Панель пишет свои записи с комментарием `xgm:<сервис>`. Не присваивайте такой комментарий ручным правилам. Для [управления Mangle](PANEL.md#service-routing) зарезервированы комментарии `xgm:route:<код>:tcp` и `xgm:route:<код>:udp`. Не копируйте их в ручные правила. Перенесите пару YouTube через карточку сервиса. После этого для обслуживания ищите её по новым комментариям `xgm:route:youtube:tcp` и `xgm:route:youtube:udp`, а не по старым названиям. Перед работами временно выключите «Авто» для соответствующих сервисов. Для списков и Mangle не нужны дополнительные файловые права. [Передача профиля](MIKROTIK-XRAY.md) включается отдельно.

<a id="upgrade"></a>

## 9. Обновление существующего xray-v5 и откат

Перед остановкой проверьте названия правил. Команда на снимке показывает правила с `YouTube` в комментарии. Если вы использовали другие названия, посмотрите полный список через `/ip firewall mangle print detail`.

**WebFig → Terminal → /ip firewall mangle print detail**

![Просмотр правил по комментарию перед обновлением](assets/routeros/preflight.png)

1. Запишите вывод `/container print detail`, `/container mounts print detail` и `/ip firewall mangle print detail`. Сохраните прежний TAR и `config.json` отдельно. Проверьте свободное место. На действующем устройстве сохраните текущие имена, сеть и монтирование. Внутренний каталог `/xray-config` можно оставить на месте.
2. Отключите только правила, которые направляют трафик в этот шлюз. Для исходного варианта с именами `YouTube Xray TCP` и `YouTube Xray QUIC` используйте команды ниже. Для новой схемы смотрите следующий блок. Во время обхода выбранный трафик пойдёт напрямую через основной маршрут. Если это недопустимо, временно отключите клиентов перед работами.

```routeros
/ip firewall mangle disable [find where comment="YouTube Xray TCP"]
/ip firewall mangle disable [find where comment="YouTube Xray QUIC"]
/container stop [find where name="xray-v5"]
/container print detail
```

3. Дождитесь `S`. Одна veth не предназначена для двух экземпляров. Только после проверки резервных копий, независимого монтирования и имени удалите старый экземпляр через WinBox → Containers. Это может удалить его root-dir. Сохраните мост, veth, mount list, таблицу и конфигурацию. Если TAR старой версии имеет то же имя, загружайте новый под другим именем и укажите его в `file=`.
4. Повторите шаги 5 и 7 с фактическими адресами, новым пустым root-dir и прежним `mountlists=xray-config`. Ручная коррекция `ip rule` новой версии не требуется. Включите только ранее активные правила после ping и проверки ARP. Проверьте ещё раз после плановой перезагрузки.

В графическом интерфейсе выделите только свои два правила и нажмите **Disable**. На снимке показана панель действий без выбранных строк. **Remove** удаляет записи и для временного отключения не нужен.

**WebFig → Advanced → IP → Firewall → Mangle → выбрать правила → Disable**

![Панель действий на вкладке Mangle с кнопками Enable и Disable](assets/routeros/mangle-list.png)

**Быстрый откат для новых правил** выполняется в таком порядке

```routeros
/ip firewall mangle disable [find where comment="XGM YouTube TCP"]
/ip firewall mangle disable [find where comment="XGM YouTube QUIC"]
/ip route disable [find where comment="XGM YouTube route"]
/container set [find where name="xray-gw"] start-on-boot=no
/container stop [find where name="xray-gw"]
```

Верните исходное состояние FastTrack, DNS и DHCP, если их меняли. Для возврата версии импортируйте сохранённый TAR в чистый root-dir и подключите прежний конфиг. При возврате к первой сборке с `pref 1` восстановите рабочий приоритет 1000 внутри контейнера перед включением трафика. Не удаляйте все правила, маршруты или списки по общему шаблону.

<a id="diagnostics"></a>

## Диагностика

Для поиска ошибки откройте **Log**, включите **Filter** и найдите записи с именем своего контейнера. Смотрите только сообщения после последней попытки запуска.

**WebFig → Advanced → Log → Filter**

![Переключатель Filter в журнале событий RouterOS](assets/routeros/log-tools.png)

| Симптом | Что проверить |
|---|---|
| `signal 4 (Illegal instruction)` даже при запуске shell | Проверьте архитектуру RouterOS. Для совместимой ARM-модели используйте ARMv5, включая базовый BusyBox. |
| `mount /etc/xray/config.json read-only` | В Files должен быть файл, а не вложенный каталог. Проверьте `src`, `dst=/etc/xray` и `mode=ro`. |
| ARP incomplete, ping не идёт | Проверьте `/interface bridge port print where interface=veth-xray`, маски, VLAN и порядок `ip rule`. |
| Нет `tun0` или `GATEWAY_READY` | Проверьте логи, наличие `/dev/net/tun`, возможности ядра и версию пакета. Не включайте privileged без разбора причины. |
| Список пуст или mangle показывает нули | Проверьте DNS телевизора, кэш, DoH, IPv6, фактический входной интерфейс, src-address и FastTrack. |
| IP в списке есть, видео не играет | Проверьте исходящий NAT контейнера, время TLS, профиль сервера и поддержку UDP. Сравните TCP и QUIC раздельно. |
| `fetch not allowed by device-mode` | Используйте Files для загрузки и браузер LAN-клиента для теста. |
| После перезапуска нет связи | Проверьте `start-on-boot`, наличие диска и приоритет `1000`. |

Официальные справочники MikroTik могут описывать более новую версию. Сверяйте поля через F1 на вашем устройстве. См. [Containers](https://manual.mikrotik.com/docs/containers/), [справочник команд](https://manual.mikrotik.com/docs/cli-reference/container/), [DNS](https://manual.mikrotik.com/docs/network-management/dns/), [обработку маршрутов](https://manual.mikrotik.com/docs/user-guides/routing-and-networking-protocols/routing-decision/) и [REST API](https://manual.mikrotik.com/docs/developer-guides/rest-api/).

## Исходный проект

Шлюз основан на [romkazor/vless-hev-socks5-tunnel-mikrotik](https://github.com/romkazor/vless-hev-socks5-tunnel-mikrotik). См. [исходную лицензию](../gateway/LICENSE.upstream) и [архитектуру текущей версии](ARCHITECTURE.md).
