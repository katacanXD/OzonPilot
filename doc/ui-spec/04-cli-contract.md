# 04. Контракт UI ↔ Go CLI

**Версия контракта:** 1
**Версия документа:** 1.0 (черновик) · 10.11.2026
**Связанные документы:** [03-architecture.md](03-architecture.md) · [schemas/run-result.schema.json](schemas/run-result.schema.json) · [schemas/events.schema.json](schemas/events.schema.json)

---

## 1. Зачем нужен контракт

Сейчас `OzonPilot.exe` — человеко-ориентированный CLI:

- пишет логи в stderr в формате `log/slog`;
- не отдаёт машиночитаемый результат;
- сохраняет Excel рядом с exe;
- при отсутствии/неверных ключах **читает stdin** и может ждать ввода;
- при смене `-clusters` **перезаписывает `config.yaml`**.

Для GUI этого мало:

- прогресс приходится угадывать по русским строкам лога;
- ошибку нельзя надёжно классифицировать;
- превью пришлось бы парсить из `.xlsx` без стилей;
- процесс может зависнуть на stdin;
- UI не должен менять сохранённые кластеры пользователя без его желания.

Контракт v1 добавляет ровно то, чего не хватает, **не меняя расчёт**. Все новые флаги опциональны: старые сценарии CLI продолжают работать.

---

## 2. Что уже есть (не меняем)

| Возможность | Поведение |
|:---|:---|
| Флаги | `-prodazhi`, `-postavka`, `-clusters`, `-placement-file`, `-report-timeout`, `-file`, `-reset-keys`, `-debug`, `-ask-stock`, `-debug-offer` |
| Конфиг | `%APPDATA%\CLIForOZON\config.yaml`, Viper, ключи `client_id`, `api_key`, `prodazhi`, `postavka`, `clusters`, `stock_url`, `stock_prompted` |
| Логи | stderr, `log/slog` text handler: `time=... level=INFO msg="..." key=value` |
| Excel | `<exe dir>\reports\ozon_supply_YYYY-MM-DD_HH-MM-SS.xlsx`, листы «Поставки», «Общая информация», «Легенда» |
| Exit code | `0` — успех, `1` — любая фатальная ошибка |
| Авторизация | интерактивный ввод при пустых ключах; 401/403 → очистка и повторный ввод до 3 раз |
| Offline | `-file <json>` — без сети и ключей |

Всё это должно сохраниться. Контракт — **надстройка**, а не замена.

---

## 3. Новые флаги

| Флаг | Тип | По умолчанию | Pri | Поведение |
|:---|:---|:---:|:---:|:---|
| `-events` | string: `off`/`json` | `off` | P0 | `json` — писать NDJSON-события в **stdout**, по одному объекту на строку, с flush после каждой строки. `off` — ничего не писать (текущее поведение). Неизвестное значение → `INVALID_ARGS`. |
| `-result-json` | string (path) | `""` | P0 | После завершения (успех **или** ошибка) записать машиночитаемый результат в указанный файл. Родительские папки создавать. Запись атомарная. Пусто — не писать. |
| `-reports-dir` | string (path) | `<exe dir>/reports` | P0 | Куда сохранять `.xlsx`. Создавать папку при необходимости. Пусто — текущее поведение. Относительный путь разрешать от cwd. |
| `-no-input` | bool | `false` | P0 | Никогда не читать stdin. Пустые ключи → `AUTH_MISSING`; 401/403 → `AUTH_INVALID` без повторного ввода; вопрос про таблицу наличия не задавать. |
| `-no-save-config` | bool | `false` | P0 | Не писать в `config.yaml` вообще: ни ключи, ни `-clusters`, ни `stock_prompted`. Если файла нет — не создавать дефолтный. Чтение разрешено. |
| `-check-keys` | bool | `false` | P0 | Проверить ключи из конфига один раз и выйти: `0` — валидны, `1` — нет. Не создавать отчёты, не требовать `-reports-dir`. Подразумевает `-no-input`. |
| `-version` | bool | `false` | P0 | Напечатать `ozonpilot <version> contract=1` в stdout и выйти `0`. |

### 3.1. Почему stdout для событий

- stderr уже занят человеческими логами; смешивать NDJSON и `slog` — плохо.
- stdout сейчас практически пуст: консольная таблица отключена, промпты в `-no-input` не пишутся.
- UI читает оба потока: stdout → события, stderr → лог.

Если в будущем появится другой stdout-вывод, он должен быть отключён при `-events=json`.

### 3.2. Почему `-no-save-config`

Сейчас `main.go` после успешной авторизации и при смене `-clusters` вызывает `SaveConfig`. Для UI это нежелательный side effect: пользователь выбрал кластеры **на один запуск**, а они стали значениями по умолчанию. `-no-save-config` делает конфиг read-only на время запуска; UI сам решает, когда сохранять настройки.

### 3.3. Почему `-no-input`

`stdinIsTerminal()` в Go отключает вопрос про таблицу наличия в пайпе, но `ValidateOrPromptKeys` всё равно читает stdin при пустых/неверных ключах. Если UI оставит stdin открытым, процесс повиснет. `-no-input` — жёсткая гарантия: **ни одного чтения stdin**.

### 3.4. Семантика `-prodazhi` и `-postavka`

Оба флага принимают:

- целое число дней `> 0` (`"28"`, `"45"`);
- `mounth`, `month`, `месяц` — календарный месяц назад;
- `quarter`, `квартал` — три календарных месяца назад.

Алгоритм (реализация — `config.ParseDaysValue`, источник истины — код):

1. `end = сегодня` (только дата, локальная зона).
2. Для месяца: `start = addMonthsClamped(end, -1) + 1 день`.
3. Для квартала: `start = addMonthsClamped(end, -3) + 1 день`.
4. `days = количество дней от start до end включительно`.
5. `addMonthsClamped` сохраняет день месяца; если в целевом месяце такого дня нет (31 марта − 1 месяц), берётся последний день (28/29 февраля).

Примеры:

| Сегодня | Значение | Дней | Диапазон |
|:---|:---|:---:|:---|
| 10.11.2026 | `mounth` | **31** | 11.10.2026 – 10.11.2026 |
| 10.11.2026 | `quarter` | **92** | 11.08.2026 – 10.11.2026 |
| 22.10.2026 | `mounth` | **30** | 23.09.2026 – 22.10.2026 |

Правила для UI:

- Если выбран пресет «Месяц»/«Квартал», в команду уходит **сырое слово** (`mounth`/`quarter`), а не вычисленное число. Иначе на границе месяца окно разойдётся с CLI.
- UI **может** посчитать дни/диапазон для подписи тем же алгоритмом. Это только подпись; если она разойдётся с Go, права Go (в `result.json.params.window_days` будет фактическое число).
- В `config.yaml` (`prodazhi`/`postavka`) хранится только целое. При «Сохранить как значения по умолчанию» для пресета «Месяц» сохраняется **сегодняшняя развёрнутая длина** (например, 31). Это фиксирует число, а не правило; подпишите в UI «сохранено как 31 день».
- `-report-timeout` — целое число **минут**, `> 0`. В offline-режиме не используется, но может быть передан (Go игнорирует).

---

## 4. Точные команды

### 4.1. Online-расчёт

```text
OzonPilot.exe \
  -prodazhi 28 \
  -postavka 25 \
  -clusters "Москва,Санкт-Петербург" \
  -placement-file "C:\Users\Иван\Downloads\Стоимость размещения по товарам.xlsx" \
  -report-timeout 5 \
  -debug \
  -reports-dir "C:\Users\Иван\AppData\Local\OzonPilot\reports" \
  -result-json "C:\Users\Иван\AppData\Local\Temp\OzonPilot\run-2026-11-10T20-14-02\result.json" \
  -events=json \
  -no-input \
  -no-save-config
```

Правила:

- `-placement-file` — только если выбран.
- `-debug` — только если включён.
- `-clusters` — `all` или список через запятую **без пробелов** вокруг запятых. Имена нормализует Go.
- `-result-json` — путь в temp-папке запуска; UI после успеха копирует его рядом с xlsx.
- `-events=json` — один аргумент, не `-events json` (хотя `flag` поймёт и так; для тестов фиксируем форму).
- **Канонический порядок** (для snapshot-тестов; Go порядок не важен):
  `-prodazhi`, `-postavka`, `-clusters`, [`-placement-file`], [`-file`], `-report-timeout`, [`-debug`], `-reports-dir`, `-result-json`, `-events=json`, `-no-input`, `-no-save-config`.
- `-report-timeout` передаётся и в offline (Go игнорирует); так меньше ветвлений в builder.

### 4.2. Offline-расчёт

```text
OzonPilot.exe \
  -prodazhi 28 \
  -postavka 25 \
  -clusters "Москва,Санкт-Петербург" \
  -file "C:\...\example-offline.json" \
  -report-timeout 5 \
  -reports-dir "..." \
  -result-json "..." \
  -events=json \
  -no-input \
  -no-save-config
```

- Ключи не нужны; `-no-save-config` гарантирует, что конфиг не тронется.
- `-placement-file` можно передать вместе с `-file` — Go применит его к строкам.
- `-report-timeout` не нужен; если передан — не влияет.

### 4.3. Проверка ключей

```text
OzonPilot.exe \
  -check-keys \
  -no-input \
  -no-save-config \
  -result-json "C:\...\check-keys.json" \
  -events=json
```

- Не создаёт `reports`, не пишет Excel.
- `result.json.ok = true` при 200; иначе `ok:false` с `AUTH_INVALID`/`AUTH_NETWORK`.
- Если ключей нет — `AUTH_MISSING`, без запроса ввода.
- При успехе `report`, `summary`, `columns`, `rows` — `null`: это не отчёт, а проверка. Схема допускает `ok:true` без отчёта только для `mode:"check_keys"`.

```json
{
  "contract": 1,
  "ok": true,
  "generated_at": "2026-11-10T20:05:00+03:00",
  "app": { "name": "OzonPilot", "version": "1.0.0", "go_version": "go1.26" },
  "params": { "mode": "check_keys" },
  "report": null,
  "summary": null,
  "columns": null,
  "rows": null,
  "info": null,
  "error": null
}
```

**Если `-check-keys` ещё не реализован в Go**, UI может проверить ключи сам из Rust (это допустимый временный fallback):

```http
POST https://api-seller.ozon.ru/v3/product/list
Client-Id: <client_id>
Api-Key: <api_key>
Content-Type: application/json

{"filter":{"visibility":"ALL"},"limit":1}
```

- `200` → ключи валидны;
- `401`/`403` → `AUTH_INVALID`;
- `429`/`5xx` → `AUTH_UNAVAILABLE`;
- сетевая ошибка/таймаут → `AUTH_NETWORK`;
- другой статус → `INTERNAL` с текстом.

Таймаут — 10 секунд. Ключи не логировать. После реализации `-check-keys` этот путь удалить, чтобы не дублировать авторизацию. **В релизе и приёмке P0 используется только Go `-check-keys`; HTTP из Rust — временный dev-путь.**

### 4.4. Версия

```text
OzonPilot.exe -version
# ozonpilot 1.0.0 contract=1
```

---

## 5. NDJSON-события

### 5.1. Формат

- UTF-8, без BOM.
- Один JSON-объект на строку, `\n` в конце.
- Обязательные поля: `v`, `ts`, `event`.
- `v` = `1`.
- `ts` — RFC 3339 с локальным смещением, например `2026-11-10T20:14:02+03:00`.
- Лишние поля допустимы; UI игнорирует неизвестные.
- При `-events=json` события идут в stdout; логи — в stderr.
- Flush после каждой строки, иначе UI не увидит прогресс вовремя.

### 5.2. Типы событий

| `event` | Обязательные поля | Когда |
|:---|:---|:---|
| `run_started` | `params` | Сразу после разбора флагов и конфига, до авторизации |
| `phase` | `phase`, `message` | Начало этапа; можно повторять с уточнением |
| `warning` | `message` | Некритичная проблема (отчёт о размещении, таблица наличия, FBS-история) |
| `artifact` | `kind`, `path` | Создан файл: `excel`, `result_json` |
| `error` | `code`, `message` | Фатальная ошибка; после него процесс завершится с exit 1 |
| `run_finished` | `ok`, `duration_ms` | Последнее событие; `ok` совпадает с exit code 0/1 |
| `progress` (P1) | `phase`, `current`, `total` | Прогресс внутри этапа; `total` может быть `null` |

`run_finished` при отмене не отправляется: UI убивает процесс. Если Go получил сигнал завершения — это не его сценарий.

### 5.3. Фазы

| `phase` | Что означает | В UI |
|:---|:---|:---|
| `config` | Чтение/валидация конфига и аргументов | «Настройки» |
| `auth` | Проверка ключей | «Авторизация Ozon» |
| `placement` | Отчёт о размещении (файл или API) | «Загрузка данных Ozon» |
| `stock` | Google-таблица наличия | «Загрузка данных Ozon» |
| `catalog` | `/v3/product/list` | «Загрузка данных Ozon» |
| `sku` | `/v3/product/info/list` | «Загрузка данных Ozon» |
| `fbo_stocks` | `/v1/analytics/stocks` | «Загрузка данных Ozon» |
| `fbs_stocks` | `/v4/product/info/stocks` | «Загрузка данных Ozon» |
| `sales` | История отправлений FBO/FBS | «Загрузка данных Ozon» |
| `calculate` | `CalculateProductRow` | «Расчёт поставок» |
| `excel` | `ExportToExcel` | «Формирование Excel» |
| `done` | Всё готово | «Готово» |

Неизвестную фазу UI показывает как подпункт текущего этапа, не ломается.

### 5.4. Пример

```json
{"v":1,"ts":"2026-11-10T20:14:02+03:00","event":"run_started","params":{"mode":"online","window_days":28,"window_raw":"28","target_days":25,"target_raw":"25","clusters":["Москва","Санкт-Петербург"],"clusters_all":false,"placement_file":"C:\\...\\placement.xlsx","offline_file":null,"report_timeout_min":5,"debug":false}}
{"v":1,"ts":"2026-11-10T20:14:02+03:00","event":"phase","phase":"auth","message":"Проверка ключей Ozon"}
{"v":1,"ts":"2026-11-10T20:14:05+03:00","event":"phase","phase":"catalog","message":"Загрузка полного каталога товаров"}
{"v":1,"ts":"2026-11-10T20:14:20+03:00","event":"phase","phase":"fbo_stocks","message":"Загрузка остатков FBO по кластерам"}
{"v":1,"ts":"2026-11-10T20:15:10+03:00","event":"warning","message":"Не удалось автоматически получить отчёт о стоимости размещения: timeout"}
{"v":1,"ts":"2026-11-10T20:15:12+03:00","event":"phase","phase":"excel","message":"Формирование Excel-отчёта"}
{"v":1,"ts":"2026-11-10T20:15:14+03:00","event":"artifact","kind":"excel","path":"C:\\Users\\Иван\\AppData\\Local\\OzonPilot\\reports\\ozon_supply_2026-11-10_20-14-02.xlsx"}
{"v":1,"ts":"2026-11-10T20:15:14+03:00","event":"run_finished","ok":true,"duration_ms":72000}
```

Полный пример — [examples/events.ndjson](examples/events.ndjson).

### 5.5. `progress` (P1)

```json
{"v":1,"ts":"...","event":"progress","phase":"fbo_stocks","current":300,"total":812,"unit":"sku","message":"Остатки FBO: 300 из 812 SKU"}
```

- `total` может быть `null`, если неизвестен.
- Не эмитить чаще 2 раз в секунду.
- UI не обязан показывать проценты; если `total` нет — индикатор без числа.

---

## 6. `result.json`

### 6.1. Общие правила

- Пишется, если передан `-result-json`, **и при успехе, и при ошибке**.
- Пишется после `ExportToExcel` и до `run_finished`.
- Атомарная запись: temp + rename.
- Родительские папки создаются.
- Если запись не удалась — ошибка в stderr, exit code не меняется (но UI останется без превью; это видно по логу).
- Не содержит ключей, заголовков запросов и тел ответов Ozon.
- `contract: 1`.

### 6.2. Успех

```json
{
  "contract": 1,
  "ok": true,
  "generated_at": "2026-11-10T20:15:14+03:00",
  "app": { "name": "OzonPilot", "version": "1.0.0", "go_version": "go1.26" },
  "params": {
    "mode": "online",
    "window_days": 28,
    "window_raw": "28",
    "target_days": 25,
    "target_raw": "25",
    "clusters": ["Москва", "Санкт-Петербург"],
    "clusters_all": false,
    "placement_file": "C:\\...\\placement.xlsx",
    "offline_file": null,
    "report_timeout_min": 5,
    "debug": false
  },
  "report": {
    "path": "C:\\...\\reports\\ozon_supply_2026-11-10_20-14-02.xlsx",
    "file_name": "ozon_supply_2026-11-10_20-14-02.xlsx",
    "sheets": ["Поставки", "Общая информация", "Легенда"]
  },
  "summary": {
    "rows": 407,
    "out_of_stock": 26,
    "needs_fbo": 246,
    "needs_fbs": 94,
    "ok": 41,
    "total_fbo_stock": 12345,
    "paid_storage_items": 200,
    "storage_spent": 32244,
    "storage_spent_without_fbo": 5312,
    "ozon_forecast_28": 0,
    "ozon_forecast_month": 0,
    "storage_estimate_30": 51234.5,
    "has_ozon_forecast": false,
    "placement_loaded": true,
    "stock_loaded": true
  },
  "columns": [ ... ],
  "rows": [ ... ],
  "info": [ ... ],
  "notes": { "placement": "", "stock": "" },
  "error": null
}
```

### 6.3. Ошибка

```json
{
  "contract": 1,
  "ok": false,
  "generated_at": "2026-11-10T20:14:04+03:00",
  "app": { "name": "OzonPilot", "version": "1.0.0", "go_version": "go1.26" },
  "params": { "mode": "online" },
  "report": null,
  "summary": null,
  "columns": null,
  "rows": null,
  "info": null,
  "notes": null,
  "error": {
    "code": "AUTH_INVALID",
    "message": "Ozon отклонил ключи (401/403)",
    "detail": "unexpected API status code: 401",
    "phase": "auth"
  }
}
```

### 6.4. `params`

| Поле | Тип | Комментарий |
|:---|:---|:---|
| `mode` | `"online" \| "offline" \| "check_keys"` | Режим |
| `window_days` | int \| null | Развёрнутое окно продаж |
| `window_raw` | string \| null | Что передали: `"28"`, `"mounth"`, `"quarter"`. Историческое написание `mounth`; Go также принимает `month` и `месяц`. |
| `target_days` | int \| null | Развёрнутый горизонт поставки: столько дней спроса закрывает поставка, страхового запаса сверху нет |
| `target_raw` | string \| null | То же |
| `clusters` | string[] | Нормализованные кластеры; для `all` — обнаруженные |
| `clusters_all` | bool | Был ли `-clusters all` |
| `placement_file` | string \| null | Абсолютный путь или null |
| `offline_file` | string \| null | Абсолютный путь или null |
| `report_timeout_min` | int \| null | Всегда число для online/offline; `null` только для `check_keys` |
| `debug` | bool | Был ли `-debug` |

### 6.5. `columns`

Колонки идут **в том же порядке**, что в Excel-листе «Поставки» (строка 2). Это позволяет UI не знать layout.

```json
{
  "id": "cluster:0:sales",
  "title": "Продажи за 28 дней FBS и FBO",
  "group": "Москва",
  "kind": "int",
  "format": "#,##0",
  "cluster": "Москва"
}
```

| Поле | Тип | Комментарий |
|:---|:---|:---|
| `id` | string | Стабильный идентификатор в пределах отчёта |
| `title` | string | Точный заголовок из Excel |
| `group` | string \| null | «Хранение», «Продажи», «Остаток», имя кластера, «Оценка» или null |
| `kind` | `"text" \| "int" \| "money" \| "auto"` | Подсказка для форматирования; `auto` — значение может быть числом или строкой |
| `format` | string \| null | `#,##0` / `#,##0.00` / null |
| `cluster` | string \| null | Имя кластера для тройки колонок |

**Правила ID:**

- `offer_id`
- `external_stock` (если включена колонка наличия)
- `fbs_stock`
- `placement`
- `storage_cost`
- `forecast_28` (если есть прогноз Ozon)
- `forecast_month` (если есть прогноз Ozon)
- `storage_estimate` (если прогноза Ozon нет)
- `total_sales`
- `total_fbo_stock`
- `cluster:<index>:sales`, `cluster:<index>:stock`, `cluster:<index>:supply` (index с 0)
- `status`

**Правила групп:**

- `storage_cost`…`forecast_*`/`storage_estimate` → `"Хранение"`.
- `total_sales` → `"Продажи"`.
- `total_fbo_stock` → `"Остаток"`.
- тройки кластера → имя кластера.
- `status` → `"Оценка"`.
- `offer_id`, `external_stock`, `fbs_stock` → `null`.

### 6.6. `rows`

Массив строк; каждая строка — массив значений **той же длины**, что `columns`.

```json
["FILTER-AIR-01", 5, 2, "Платно", 1250.4, 1947, 3745, 76, 10, 20, 4, 32, 10, 0, 11, "NEEDS_FBO"]
```

Правила:

- `string` — текст (артикул, размещение, статус, текстовое наличие).
- `number` — число (штуки, деньги).
- `null` — отсутствует (например, нет строки в таблице наличия).
- `0` — это ноль, а не «нет данных». Не путать.
- Порядок строк — тот же, что в Excel (после `sortRows`: приоритет, поставка, продажи, артикул).
- Деньги — числа с плавающей точкой; UI форматирует.
- `placement` — как в Excel: `"-"`, если размещения нет (товара нет на FBO или данных нет). UI показывает `-`/`—` как есть.
- `status` — всегда строка одного из четырёх значений.

### 6.7. `summary`

| Поле | Как считается |
|:---|:---|
| `rows` | `len(rows)` |
| `out_of_stock` | `OverallStatus == OUT_OF_STOCK` |
| `needs_fbo` | `OverallStatus == NEEDS_FBO` |
| `needs_fbs` | `OverallStatus == NEEDS_FBS` |
| `ok` | `OverallStatus == OK` |
| `total_fbo_stock` | сумма `TotalFBOStock` |
| `paid_storage_items` | количество `PlacementInfo` = «Платно» |
| `storage_spent` | сумма `StorageCost` |
| `storage_spent_without_fbo` | сумма `StorageCost` при `TotalFBOStock == 0` |
| `ozon_forecast_28` | сумма `OzonStorageForecast28` |
| `ozon_forecast_month` | сумма `OzonStorageForecastMonth` |
| `storage_estimate_30` | сумма `StorageForecast` |
| `has_ozon_forecast` | хотя бы у одной строки `HasOzonStorageForecast` |
| `placement_loaded` | top-level `notes.placement == ""` |
| `stock_loaded` | top-level `notes.stock == ""` |

### 6.8. `info`

Готовые строки для вкладки «Общая информация» — те же, что на листе Excel, в том же порядке. UI не собирает их сам.

```json
[
  { "label": "Дата и время отчёта", "value": "10.11.2026 20:14" },
  { "label": "Позиций в отчёте", "value": "407" },
  { "label": "Кластеры в отчёте", "value": "Москва, Санкт-Петербург" },
  { "label": "Окно продаж", "value": "28 дней (14.10.2026 – 10.11.2026)" }
]
```

Полный порядок и условия (реализация — `buildSummaryItems`):

| # | `label` | Когда | `value` |
|:---:|:---|:---|:---|
| 1 | `Дата и время отчёта` | всегда | `ДД.ММ.ГГГГ ЧЧ:ММ` |
| 2 | `Позиций в отчёте` | всегда | `len(rows)` |
| 3 | `Кластеры в отчёте` | всегда | через `, ` |
| 4 | `Окно продаж` | всегда | `N дней (ДД.ММ.ГГГГ – ДД.ММ.ГГГГ)` |
| 5 | `Остаток FBO по всем складам, шт` | всегда | сумма |
| 6 | `Платное хранение, шт` | всегда | сумма |
| 7 | `Списано за хранение, ₽` | всегда | `formatRub` |
| 8 | `из них без остатка на FBO, ₽` | только если `soldOutSpent > 0` | `formatRub` |
| 9 | `Прогноз Ozon на 28 дн., ₽` | если `hasOzonForecast` | `formatRub` |
| 10 | `Прогноз Ozon до конца месяца, ₽` | если `hasOzonForecast` | `formatRub` |
| 9' | `Оценка хранения за 30 дн., ₽` | если **нет** `hasOzonForecast` | `formatRub` |
| 11 | `Закончилось (OUT_OF_STOCK), шт` | всегда | число |
| 12 | `Данные о размещении` | всегда | `получены из Ozon` или `ВНИМАНИЕ: <notes.placement>` |
| 13 | `Наличие "Офис"` | если колонка наличия включена | `загружено из Google-таблицы` |
| 14 | `Наличие "Офис"` | если `notes.stock != ""` | `ВНИМАНИЕ: <notes.stock>` |

Пункты 9/9' взаимоисключающие. Пункты 13/14 могут появиться одновременно (две строки с одним label) — это повторяет Excel.

### 6.9. `report`

| Поле | Комментарий |
|:---|:---|
| `path` | Абсолютный путь к `.xlsx` |
| `file_name` | Имя файла |
| `sheets` | `["Поставки","Общая информация","Легенда"]` |

### 6.10. `error`

| Поле | Комментарий |
|:---|:---|
| `code` | Стабильный код из §9 |
| `message` | Короткое человеческое сообщение |
| `detail` | Технические детали (текст ошибки Go), может быть пустым |
| `phase` | Фаза, где произошло |

---

## 7. Конфиг

### 7.1. Схема

```yaml
client_id: "12345"
api_key: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
prodazhi: 28
postavka: 25
clusters: "Москва"
stock_url: "https://docs.google.com/spreadsheets/d/<ID>/export?format=csv&gid=<GID>"
stock_prompted: true
```

| Ключ | Тип | Обяз. | Правила |
|:---|:---|:---:|:---|
| `client_id` | string | да (online) | В кавычках; ведущие нули сохраняются |
| `api_key` | string | да (online) | В кавычках; не логируется |
| `prodazhi` | int | нет | > 0; по умолчанию 28 |
| `postavka` | int | нет | > 0; по умолчанию 25 |
| `clusters` | string | нет | Через запятую без пробелов; `all` допустим; по умолчанию «Москва» |
| `stock_url` | string | нет | Пусто или URL Google Sheets/CSV |
| `stock_prompted` | bool | нет | `true` — вопрос больше не задавать; внутреннее поле UI |

### 7.2. Правила для UI

- Писать YAML может только UI (в online-режиме Go с `-no-save-config` не пишет).
- Неизвестные ключи сохранять.
- `client_id`/`api_key` — всегда строки в кавычках.
- `prodazhi`/`postavka` — целые; `mounth`/`quarter` в конфиг не пишутся (Viper ждёт int). Если пользователь выбрал «Месяц» и сохраняет как default, сохраните **сегодняшнюю развёрнутую длину**; в подписи объясните, что это фиксированное число дней.
- `clusters`: `all` → строка `"all"`; иначе `join(",")` без пробелов. UI split/trim/dedupe при чтении; пустой список без `all` не сохраняется.
- `stock_prompted` — внутреннее поле: UI выставляет `true` при любом сохранении, пользователь его не редактирует. Вернуть вопрос можно CLI-флагом `-ask-stock`.
- Атомарная запись + backup; см. [03-architecture.md](03-architecture.md#73-сохранение).
- Если файл изменился с момента чтения — не перезаписывать без подтверждения.

### 7.3. Путь

Go: `os.UserConfigDir()/CLIForOZON/config.yaml`.
Windows: `%APPDATA%\CLIForOZON\config.yaml`.
Unix: `~/.config/CLIForOZON/config.yaml`.

UI обязан использовать тот же путь. `app_config_dir()` Tauri — **другой** путь, не использовать.

---

## 8. Exit codes

| Код | Значение | Когда |
|:---:|:---|:---|
| `0` | Успех | Отчёт создан (или `-check-keys` успешен, или `-version`) |
| `1` | Фатальная ошибка | Конфиг, авторизация, данные, Excel, аргументы |
| `2` | Ошибка разбора флагов | Стандартное поведение `flag`; UI не должен до этого доводить |

Контракт **не добавляет** новых exit codes, чтобы не ломать существующие скрипты. Классификация — по `error.code` в `result.json`; если его нет — по тексту stderr.

---

## 9. Коды ошибок

### 9.1. Коды Go

| Код | Когда | `phase` | Что делать UI |
|:---|:---|:---|:---|
| `CONFIG_READ` | Не удалось прочитать `config.yaml` | `config` | Открыть папку, проверить права |
| `CONFIG_INVALID` | YAML битый / неверные типы | `config` | Backup + новый конфиг |
| `AUTH_MISSING` | Нет ключей, `-no-input` | `auth` | Настройки |
| `AUTH_INVALID` | 401/403 | `auth` | Настройки, проверить ключи |
| `AUTH_NETWORK` | Сеть при проверке ключей | `auth` | Повторить |
| `AUTH_UNAVAILABLE` | Ozon вернул 5xx/429 при проверке ключей | `auth` | Повторить позже |
| `INVALID_ARGS` | `-prodazhi`/`-postavka`/`-report-timeout`/`-events`/`-check-keys` некорректны | `config` | Исправить форму (это баг UI, если пользователь не вводил вручную) |
| `OFFLINE_FILE` | Не удалось прочитать JSON из `-file` | `config` | Проверить файл/путь |
| `REPORT_DIR` | Не удалось создать/записать папку отчётов | `excel` | Открыть папку, проверить права |
| `DATA_FETCH` | Каталог/SKU/FBO/FBS/продажи не загрузились | `catalog`/`sku`/`fbo_stocks`/`fbs_stocks`/`sales` | Повторить позже; debug |
| `REPORT_EXPORT` | `ExportToExcel` вернул ошибку | `excel` | Повторить, диагностика |
| `INTERNAL` | Непредвиденное | любая | Диагностика |

**Важно:** отчёт о размещении и таблица наличия — **не фатальны**. Они дают `warning` и `notes`, но не `error`. Не превращайте их в `DATA_FETCH`.

### 9.2. Коды UI (не от Go)

| Код | Когда |
|:---|:---|
| `SIDECAR_NOT_FOUND` | Бинарник не найден |
| `SPAWN_FAILED` | Не удалось запустить процесс |
| `RUN_IN_PROGRESS` | Попытка второго запуска |
| `CONFIG_WRITE` | Не удалось сохранить конфиг |
| `CONFIG_CHANGED` | Файл изменён извне |
| `REPORT_CORRUPT` | Битый JSON/XLSX |
| `REPORT_NOT_FOUND` | Файл отчёта исчез |
| `CANCELLED` | Пользователь отменил |
| `UNKNOWN` | Процесс упал без кода/результата |

### 9.3. Маппинг текста stderr (fallback)

Если `result.json` нет (старый бинарник), UI классифицирует по подстрокам:

| Подстрока | Код |
|:---|:---|
| `Ошибка конфигурации` / `failed to read config` | `CONFIG_READ` |
| `failed to unmarshal config` / `yaml:` | `CONFIG_INVALID` |
| `Ошибка авторизации Ozon` | `AUTH_INVALID` (если есть 401/403), иначе `AUTH_MISSING` |
| `network error during credential validation` | `AUTH_NETWORK` |
| `unexpected API status code: 401` / `403` | `AUTH_INVALID` |
| `не удалось создать папку отчетов` / `Не удалось создать Excel` | `REPORT_DIR` / `REPORT_EXPORT` |
| `критическая ошибка загрузки` / `остатки FBO не получены` / `FBS остатки не получены` | `DATA_FETCH` |
| `Некорректный параметр` | `INVALID_ARGS` |
| иначе | `UNKNOWN` |

Маппинг — временный; при наличии `result.json` использовать только его.

---

## 10. Что нужно изменить в Go

> Это **work order против существующего репозитория**, а не самостоятельное ТЗ на новый CLI. Перечисленные ниже функции уже есть; контракт говорит, что с ними сделать. Если вы не в репозитории — сначала прочитайте [doc/data-flow.md](../data-flow.md) и [doc/cli-and-config.md](../cli-and-config.md).

### 10.0. Существующие точки, на которые опирается контракт

| Что | Где | Зачем |
|:---|:---|:---|
| `main`, флаги, `os.Exit` | `cmd/app/main.go` | Рефакторинг в `run`, новые флаги |
| `config.LoadConfig`, `SaveConfig`, `ValidateOrPromptKeys`, `ParseDaysValue` | `internal/config` | Read-only, no-input, check-keys, периоды |
| `printer.ExportToExcel`, `layoutFor`, `buildHeaders`, `summarize`, `sortRows`, `writeDataRows`, `writeSummarySheet`, `hasExternalStock`, `hasOzonForecast`, `classifyStorage`, `formatRub`, `windowLabel` | `internal/printer/excel.go` | Общий layout и значения для Excel/JSON |
| `client.FetchAllProducts`, `loadProductSKUs`, `loadFBOStocks`, `loadSalesVelocityByCluster`, `DiscoveredClusters` | `internal/client` | Фазы и прогресс |
| `stocktable.Load`, `ExportURL` | `internal/stocktable` | Ссылка на таблицу наличия |
| `domain.ProductSupplyRow`, `CalculateProductRow` | `internal/domain` | Модель строки и расчёт |

Сигнатуры не дублируются в этом документе намеренно: они могут меняться. Смотрите код; контракт фиксирует **поведение**, а не точные Go-типы (кроме JSON-схем).

### 10.1. `cmd/app/main.go`: `main` → `run`

Сейчас `main` вызывает `os.Exit` в нескольких местах, поэтому `defer` для записи `result.json` не сработает. Нужен рефакторинг:

```go
func main() {
    os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
    // 1. Разобрать флаги.
    // 2. Настроить логгер.
    // 3. Инициализировать emitter и result writer.
    // 4. Выполнить сценарий; при ошибке — fail(code, phase, err).
    // 5. При успехе — writeResult(ok).
    // 6. Вернуть 0/1.
}
```

Требования:

- Никаких `os.Exit` внутри `run`; только возврат кода.
- Все ошибки проходят через `fail(code, phase, err)`, который:
  - пишет `slog.Error`;
  - эмитит `error`-событие;
  - записывает `result.json` с `ok:false`;
  - возвращает `1`.
- Успех: после `ExportToExcel` — `printer.BuildPreview`, запись `result.json`, `artifact`, `run_finished`, возврат `0`.
- Для тестируемости используйте `flag.NewFlagSet("ozonpilot", flag.ContinueOnError)` внутри `run`, а не глобальный `flag.CommandLine`: иначе второй вызов `run` в тестах упадёт на повторном `Parse`.

### 10.2. `internal/printer/preview.go`

Новый файл **в пакете `printer`**, чтобы переиспользовать `layoutFor`, `buildHeaders`, `summarize`, `sortRows`, `classifyStorage`. Это гарантирует, что JSON-колонки не разъедутся с Excel.

```go
type PreviewColumn struct {
    ID      string  `json:"id"`
    Title   string  `json:"title"`
    Group   *string `json:"group"`
    Kind    string  `json:"kind"`
    Format  *string `json:"format"`
    Cluster *string `json:"cluster"`
}

type Preview struct {
    Columns []PreviewColumn `json:"columns"`
    Rows    [][]any         `json:"rows"`
    Summary Summary         `json:"summary"`
    Info    []InfoRow       `json:"info"`
}

type InfoRow struct {
    Label string `json:"label"`
    Value string `json:"value"`
}

type Summary struct {
    Rows                  int     `json:"rows"`
    OutOfStock            int     `json:"out_of_stock"`
    NeedsFBO              int     `json:"needs_fbo"`
    NeedsFBS              int     `json:"needs_fbs"`
    OK                    int     `json:"ok"`
    TotalFBOStock         int     `json:"total_fbo_stock"`
    PaidStorageItems      int     `json:"paid_storage_items"`
    StorageSpent          float64 `json:"storage_spent"`
    StorageSpentWithoutFBO float64 `json:"storage_spent_without_fbo"`
    OzonForecast28        float64 `json:"ozon_forecast_28"`
    OzonForecastMonth     float64 `json:"ozon_forecast_month"`
    StorageEstimate30     float64 `json:"storage_estimate_30"`
    HasOzonForecast       bool    `json:"has_ozon_forecast"`
    PlacementLoaded       bool    `json:"placement_loaded"`
    StockLoaded           bool    `json:"stock_loaded"`
}

func BuildPreview(rows []domain.ProductSupplyRow, clusters []string, notes Notes, windowDays int) Preview
```

Реализация:

1. `layout := layoutFor(hasExternalStock(rows), hasOzonForecast(rows))`.
2. `layout.status = layout.allStock + len(clusters)*3 + 1`.
3. `headers := buildHeaders(clusters, layout, windowDays)`.
4. Для каждой колонки — `PreviewColumn` с `group`, `kind`, `format`, `cluster`.
5. `rowValues(row, clusters, layout)` — вынести из `writeDataRows`, чтобы Excel и JSON писали **одни и те же** значения.
6. `sortRows(rows)` до построения.
7. `summary` и `info` — из общих helper'ов (см. 10.3).

**Критично:** `ExportToExcel` тоже должен использовать `rowValues`, иначе появится второй источник истины.

### 10.3. `info` и `summary`

- `summarize(rows)` уже есть — переиспользовать.
- Список `info` сейчас собирается внутри `writeSummarySheet`; вынесите в `buildSummaryItems(rows, clusters, windowDays, layout, notes) []InfoRow` и используйте и в Excel, и в JSON.
- `InfoRow{Label, Value string}`.

### 10.4. `-reports-dir`

- Изменить `ExportToExcel(..., reportsDir string)` или добавить `printer.SetReportsDir`.
- Лучше параметр: тесты не зависят от глобального состояния.
- `reportFilename(reportsDir)`.
- Если `reportsDir == ""` — текущее поведение (`exe dir/reports`).
- Создавать `0755`; ошибка → `REPORT_DIR`.

### 10.5. `-no-save-config`

- В `internal/config` добавить режим read-only:
  ```go
  var readOnly bool
  func SetReadOnly(v bool) { readOnly = v }
  func SaveConfig(cfg *AppConfig) error {
      if readOnly { return nil }
      ...
  }
  ```
- В `initViper` не создавать дефолтный файл, если read-only.
- `main` загружает конфиг **до** `flag.Parse` (чтобы взять дефолты), поэтому `-no-save-config` нужно предварительно просканировать по `os.Args` и вызвать `config.SetReadOnly(true)` **до** `config.LoadConfig()`. Иначе `initViper` успеет создать `config.yaml`.
  ```go
  config.SetReadOnly(hasFlag(os.Args[1:], "-no-save-config"))
  cfg, cfgErr := config.LoadConfig()
  ```
- `-version` тоже проверяется до `LoadConfig`, иначе создастся конфиг.
- Проверить все вызовы `SaveConfig` (auth, clusters, stock).

### 10.6. `-no-input`

- Новый `config.ValidateKeys(ctx, cfg)` — без промптов:
  - пустые ключи → `AUTH_MISSING`;
  - 401/403 → `AUTH_INVALID`;
  - 429/5xx → `AUTH_UNAVAILABLE`;
  - сеть → `AUTH_NETWORK`;
  - 200 → nil.
- `ValidateOrPromptKeys` оставить для CLI: если `noInput`, вызывать `ValidateKeys` и не читать stdin.
- Вопрос про таблицу наличия: `if !noInput && (askStock || ...)`.
- `-reset-keys` + `-no-input` → `AUTH_MISSING` (нечего вводить).

### 10.7. `-check-keys`

- После загрузки конфига и настройки событий:
  ```go
  if *checkKeys {
      err := config.ValidateKeys(ctx, cfg)
      // write result.json, events, return 0/1
  }
  ```
- До создания `reports`, до `NewOzonClient` (или с ним, но без отчёта).
- `-check-keys` подразумевает `-no-input`.

### 10.8. `-events=json`

- Новый пакет `internal/ui` (или `internal/events`):
  ```go
  type Emitter struct { mu sync.Mutex; w io.Writer; enabled bool }
  func (e *Emitter) Emit(v any)
  func (e *Emitter) Phase(phase, message string)
  func (e *Emitter) Warning(message string)
  func (e *Emitter) Artifact(kind, path string)
  func (e *Emitter) Error(code, message string)
  func (e *Emitter) Finished(ok bool, duration time.Duration)
  ```
- Писать в `os.Stdout` с `json.Encoder` (он добавляет `\n`), под `mu`.
- `SetEscapeHTML(false)`, чтобы кириллица не превращалась в `\u...` (не обязательно, но читаемее).
- При ошибке записи — игнорировать (UI мог закрыть pipe).
- Не эмитить события, если `-events != json`.
- **При `-events=json` в stdout не должно быть ничего, кроме NDJSON.** Все человеческие сообщения — в stderr. В текущем коде `fmt.Println("\n[!] Invalid keys! ...")` в `ValidateOrPromptKeys` пишет в stdout — при `-no-input` эта ветка не должна выполняться; дополнительно перенесите сообщение в stderr. `AskStockURL`/`promptCredentials` тоже не должны вызываться при `-no-input`.

### 10.9. `-version`

- `var version = "dev"` в `main`.
- `go build -ldflags "-X main.version=1.0.0"`.
- `fmt.Printf("ozonpilot %s contract=1\n", version)`.
- Выход до чтения конфига.

### 10.10. Где вставлять фазы

| Место в `main.go` / `client` | Фаза |
|:---|:---|
| после разбора флагов | `run_started` |
| `config.LoadConfig` | `config` |
| `ValidateOrPromptKeys` | `auth` |
| `ParsePlacementReportFile` / `FetchPlacementReport` | `placement` |
| `stocktable.Load` | `stock` |
| `FetchAllProducts` начало | `catalog` |
| `loadProductSKUs` | `sku` |
| `loadFBOStocks` | `fbo_stocks` |
| FBS-цикл | `fbs_stocks` |
| `loadSalesVelocityByCluster` | `sales` |
| цикл `CalculateProductRow` | `calculate` |
| `ExportToExcel` | `excel` |
| после записи | `done` |

`FetchAllProducts` — один вызов, внутри несколько этапов. Чтобы не менять сигнатуру, можно эмитить фазы по существующим `slog.Info` через callback/репортер. Минимальный вариант: эмитить `catalog` перед вызовом и `calculate` после, а детальные фазы — P1. Но UI-степперу полезны `fbo_stocks`/`sales`. Рекомендуется добавить в `OzonClient` поле `Progress func(phase, msg string)` и вызывать его на границах этапов; это 5–7 строк.

Ошибка `client.FetchProductsFromJSON` (`-file`) → код `OFFLINE_FILE`, фаза `config`.

### 10.11. Совместимость

- Все новые флаги опциональны; без них поведение не меняется.
- `-events=json` не влияет на stderr.
- `-result-json` не влияет на Excel.
- `-no-save-config`/`-no-input` — только по явному запросу.
- `-reports-dir` по умолчанию — как раньше.

---

## 11. Контрактные тесты (Go)

Обязательные:

1. **`TestPreviewMatchesExcelHeaders`** — собрать `rows` + `clusters`, вызвать `ExportToExcel` и `BuildPreview`; прочитать xlsx через `excelize`; сравнить строку 2 и `columns[].title`.
2. **`TestPreviewRowsMatchExcel`** — сравнить первые N строк данных (значения, не стили) с `rows`.
3. **`TestPreviewModes`** — 4 режима: с/без `external_stock`, с/без `has_ozon_forecast`; проверить количество и порядок колонок.
4. **`TestEventsNDJSON`** — запустить offline-режим с `-events=json`; каждая строка stdout — валидный JSON; есть `run_started`, `phase`, `run_finished`.
5. **`TestResultJSONSuccess`** — offline + `-result-json`; файл валиден, `ok:true`, `report.path` существует, `rows` выровнены.
6. **`TestResultJSONFailure`** — пустые ключи + `-no-input`; exit 1, `ok:false`, `error.code == AUTH_MISSING`, процесс не завис.
7. **`TestNoSaveConfig`** — config с `clusters: "Москва"`, запуск с `-clusters "Казань" -no-save-config`; файл не изменился.
8. **`TestReportsDir`** — `-reports-dir` во временную папку; xlsx там, `result.json.report.path` там.
9. **`TestCheckKeysNoPrompt`** — `-check-keys -no-input` с неверными ключами; быстрый exit 1 без чтения stdin.
10. **`TestVersion`** — `-version` печатает `contract=1`.

Тесты не должны ходить в реальный Ozon: используйте offline-режим и httptest-серверы.

---

## 12. Версионирование контракта

- `contract` — целое. Меняется только при **несовместимом** изменении.
- Добавление необязательных полей — не новая версия.
- Удаление/переименование полей, изменение семантики `ok`/`rows` — новая версия.
- UI:
  - `contract == 1` → работаем;
  - `contract > 1` → предупреждение «Версия OzonPilot новее; часть данных может не отобразиться», но пробуем;
  - `contract < 1` → ошибка «Обновите приложение».
- `-version` позволяет проверить контракт до запуска.

---

## Приложение A. Соответствие колонок Excel и JSON

| Excel (строка 2) | JSON `id` | `group` | `kind` |
|:---|:---|:---|:---|
| `Артикул (OfferID)` | `offer_id` | null | text |
| `Наличие "Офис"` | `external_stock` | null | auto |
| `Остаток FBS` | `fbs_stock` | null | int |
| `Размещение FBO` | `placement` | null | text |
| `Списано за хранение (₽)` | `storage_cost` | Хранение | money |
| `Прогноз Ozon на 28 дн. (₽)` | `forecast_28` | Хранение | money |
| `Прогноз Ozon до конца месяца (₽)` | `forecast_month` | Хранение | money |
| `Оценка за 30 дн. (₽)` | `storage_estimate` | Хранение | money |
| `Продажи всего за N дней (шт)` | `total_sales` | Продажи | int |
| `Остаток FBO по всем складам` | `total_fbo_stock` | Остаток | int |
| `Продажи за N дней FBS и FBO` (кластер) | `cluster:<i>:sales` | имя кластера | int |
| `Остаток FBO` (кластер) | `cluster:<i>:stock` | имя кластера | int |
| `Поставка FBO на N дней` (кластер) | `cluster:<i>:supply` | имя кластера | int |
| `Статус` | `status` | Оценка | text |

Если `external_stock` выключен — колонки нет, все индексы сдвигаются; UI не должен хардкодить индексы, только `id`.

---

## Приложение B. Резервный режим без изменений Go

Если менять Go нельзя, UI может работать с текущим бинарником. Это **не рекомендуется**, но перечислим честно.

### B.1. Команда

```text
OzonPilot.exe -prodazhi 28 -postavka 25 -clusters "Москва" [-placement-file ...] [-file ...] [-debug]
```

Без `-events`, `-result-json`, `-reports-dir`, `-no-input`, `-no-save-config`.

### B.2. Что придётся делать

| Задача | Как в fallback | Ограничение |
|:---|:---|:---|
| Прогресс | Парсить stderr по подстрокам | Нет детальных процентов, возможны пропуски |
| Ошибки | Парсить текст | Нет стабильных кодов; ложные срабатывания |
| Путь к отчёту | Regex `Excel-отчет сохранен.*file=(.+)` | Путь с пробелами может обрезаться; искать новейший `.xlsx` |
| Превью | `calamine` по `.xlsx` | Нет стилей/точной структуры; forward-fill групп |
| Ключи | UI пишет конфиг сам | Go может перезаписать при `-clusters` |
| Папка отчётов | Рядом с exe | Нужна writable-папка; установщик в Program Files не подойдёт |
| stdin | `Stdio::null()` | При 401/403 Go быстро получит EOF и выйдет; но лучше не допускать неверных ключей |
| Отмена | kill процесса | Как обычно |

### B.3. Маппинг фаз по stderr

| Подстрока | Фаза |
|:---|:---|
| `Загрузка полного каталога` | catalog |
| `Загрузка SKU и названий` | sku |
| `Загрузка FBO остатков` | fbo_stocks |
| `Загрузка FBS остатков` | fbs_stocks |
| `Загрузка аналитики продаж` | sales |
| `Формирование отчета` | calculate |
| `Excel-отчет сохранен` | done |
| `Ошибка авторизации` | auth |
| `Ошибка загрузки данных` | data |

### B.4. Ограничения, которые нужно показать пользователю

- «Прогресс приблизительный: приложение получает только текстовые сообщения».
- «Предпросмотр восстановлен из Excel; оформление может отличаться».
- «Выбранные кластеры могут сохраниться как значения по умолчанию» (side effect текущего CLI).

### B.5. Вывод

Fallback годится для прототипа UI, но не для релиза:

- нет структурных ошибок → плохие подсказки;
- нет точного превью → не выполняется FR-5.2;
- side effect конфига → нарушает FR-1.7/FR-2.13;
- запись рядом с exe → проблема установки.

Рекомендуется контракт v1.
