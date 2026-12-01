# 03. Архитектура

**Версия:** 1.0 (черновик) · 10.11.2026
**Связанные документы:** [01-requirements.md](01-requirements.md) · [02-ux.md](02-ux.md) · [04-cli-contract.md](04-cli-contract.md)

---

## 1. Общая картина

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│ Windows                                                                      │
│                                                                              │
│  ┌─────────────────────────────┐        ┌─────────────────────────────────┐  │
│  │ WebView2 (React + TS)       │        │ Rust core (Tauri 2)             │  │
│  │                             │  IPC   │                                 │  │
│  │  Форма запуска              │◄──────►│  commands: settings/run/report  │  │
│  │  Прогресс, лог              │ events │  state: RunState, ConfigState   │  │
│  │  Превью таблицы             │        │  fs: config.yaml, reports/*     │  │
│  └─────────────────────────────┘        └───────────┬─────────────────────┘  │
│                                                     │ spawn / pipes          │
│                                         ┌───────────▼─────────────────────┐  │
│                                         │ OzonPilot.exe (Go, sidecar)     │  │
│                                         │ stdin=null, stdout=NDJSON,      │  │
│                                         │ stderr=slog, result.json        │  │
│                                         └───────────┬─────────────────────┘  │
│                                                     │                        │
│              %APPDATA%\CLIForOZON\config.yaml ◄─────┤                        │
│              %LOCALAPPDATA%\OzonPilot\reports\*.xlsx│                        │
│              %LOCALAPPDATA%\OzonPilot\reports\*.report.json                  │
└──────────────────────────────────────────────────────────────────────────────┘
```

**Три границы доверия:**

1. **WebView ↔ Rust.** Всё, что приходит из WebView, валидируется в Rust. WebView не имеет прямого доступа к файлам и процессам.
2. **Rust ↔ Go.** Go — доверенный sidecar, но его вывод (JSON/логи) всё равно валидируется и ограничивается по размеру.
3. **Приложение ↔ Ozon.** Сеть — только в Go. Проверка ключей в релизе идёт через Go `-check-keys`; прямой HTTP из Rust — временный dev-fallback, не часть приёмки. WebView в сеть не ходит вообще.

---

## 2. Технологический стек

| Слой | Технология | Версия (ориентир) | Зачем |
|:---|:---|:---|:---|
| Каркас | Tauri | 2.x | Лёгкий WebView + Rust-ядро |
| WebView | WebView2 | Windows 10/11 | Уже установлен в системе |
| UI | React + TypeScript | React 18/19, TS 5.x | Экосистема, примеры, разработчики |
| Сборка UI | Vite | 6/7 | Быстрый dev/build |
| Стили | Tailwind CSS + CSS-переменные | 4.x | Скорость + токены |
| Компоненты | Radix UI / shadcn-ui (рекомендуется) | — | Доступные примитивы |
| Состояние | Zustand | 5.x | Простое глобальное состояние |
| Таблица | TanStack Virtual | 3.x | Виртуализация строк |
| Валидация | Zod | 3/4 | Схемы IPC на границе |
| Rust | stable (MSVC) | 1.80+ | Ядро |
| Rust Tauri | `tauri` 2, `tauri-plugin-shell` 2, `tauri-plugin-dialog` 2, `tauri-plugin-opener` 2, `tauri-plugin-single-instance` 2 | — | Процессы, файлы, открытие |
| Rust прочее | `serde`, `serde_json`, `serde_yaml_ng`, `tokio`, `thiserror`, `chrono`, `dirs`, `calamine`, `tempfile`, `tracing`, `tracing-appender`, `regex`, `uuid` | — | Конфиг, превью, логи |
| Go | 1.26 (см. `go.mod`) | — | Sidecar |

> **Не используйте `serde_yaml`** — крейт deprecated. Берите `serde_yaml_ng` (или `serde_yml`), но проверьте, что он умеет `Mapping` и не ломает кириллицу.

**Node в продакшене не нужен.** Vite собирает статику, Tauri её упаковывает.

---

## 3. Структура проекта

Рекомендуется положить desktop-приложение в этот же репозиторий, в папку `desktop/`. Так контракт CLI и UI меняются одним коммитом.

```text
CLIForOZON/
├── cmd/app/...                     # Go CLI (не трогаем логику)
├── internal/...                    # Go-пакеты
├── doc/
│   └── ui-spec/                    # этот пакет
└── desktop/                        # новое Tauri-приложение
    ├── package.json
    ├── pnpm-lock.yaml
    ├── vite.config.ts
    ├── tsconfig.json
    ├── index.html
    ├── scripts/
    │   ├── build-sidecar.ps1       # go build → src-tauri/binaries
    │   └── fake-sidecar.ps1        # эмулятор для UI-разработки
    ├── src/
    │   ├── main.tsx
    │   ├── app/
    │   │   ├── App.tsx
    │   │   ├── routes.tsx
    │   │   └── store.ts
    │   ├── features/
    │   │   ├── run/
    │   │   │   ├── RunPage.tsx
    │   │   │   ├── RunForm.tsx
    │   │   │   ├── ClusterPicker.tsx
    │   │   │   ├── ProgressPanel.tsx
    │   │   │   ├── LogViewer.tsx
    │   │   │   ├── ResultPanel.tsx
    │   │   │   └── ErrorPanel.tsx
    │   │   ├── preview/
    │   │   │   ├── PreviewPage.tsx
    │   │   │   ├── ReportTable.tsx
    │   │   │   ├── SummarySheet.tsx
    │   │   │   └── reportPalette.ts
    │   │   └── settings/
    │   │       ├── SettingsPage.tsx
    │   │       ├── KeysCard.tsx
    │   │       └── DefaultsCard.tsx
    │   ├── components/             # Button, Card, Banner, ...
    │   ├── lib/
    │   │   ├── ipc.ts              # typed invoke/listen
    │   │   ├── types.ts            # DTO, совместимые со схемами
    │   │   ├── format.ts           # ru-RU числа/даты
    │   │   └── periods.ts          # mounth/quarter → дни/даты
    │   └── styles/
    │       └── globals.css
    └── src-tauri/
        ├── Cargo.toml
        ├── build.rs
        ├── tauri.conf.json
        ├── capabilities/
        │   └── default.json
        ├── icons/
        ├── binaries/               # сюда собирается sidecar (gitignore)
        │   └── .gitkeep
        └── src/
            ├── main.rs
            ├── lib.rs
            ├── state.rs
            ├── error.rs
            ├── diagnostics.rs
            ├── commands/
            │   ├── mod.rs
            │   ├── settings.rs
            │   ├── run.rs
            │   └── reports.rs
            ├── config/
            │   ├── mod.rs
            │   ├── paths.rs
            │   └── store.rs
            ├── runner/
            │   ├── mod.rs
            │   ├── args.rs
            │   ├── process.rs
            │   ├── events.rs
            │   └── state.rs
            └── report/
                ├── mod.rs
                ├── model.rs
                ├── json.rs
                └── xlsx.rs
```

### 3.1. Почему так

- `features/*` — вертикальные срезы по экранам, а не свалки `components/` и `hooks/`.
- `lib/ipc.ts` — единственное место, где вызывается `invoke`; остальной UI не знает про Tauri.
- `src-tauri/src/config` — вся работа с YAML; UI не читает файлы.
- `src-tauri/src/runner` — сборка аргументов, запуск, чтение потоков, состояние.
- `src-tauri/src/report` — JSON-превью и fallback `.xlsx`.
- `scripts/fake-sidecar.ps1` — позволяет делать UI до готовности Go-контракта.

---

## 4. Ответственность модулей

| Модуль | Отвечает | Не отвечает |
|:---|:---|:---|
| `config/paths.rs` | Пути конфига, отчётов, логов, temp | Чтение/запись |
| `config/store.rs` | Чтение YAML, merge, валидация, атомарная запись, backup | Показ UI |
| `config/mod.rs` | DTO `SettingsView`/`SettingsInput`, маскирование ключа | Сетевые проверки |
| `runner/args.rs` | Чистая функция `build_args(RunInput) -> Vec<String>` | Запуск процесса |
| `runner/process.rs` | Spawn sidecar, pipes, kill, ожидание exit | Парсинг событий |
| `runner/events.rs` | NDJSON-парсер, slog-парсер, маппинг фаз | UI-рендер |
| `runner/state.rs` | `RunSnapshot`, переходы состояний, буфер логов | Файлы отчётов |
| `commands/settings.rs` | `get_settings`, `save_settings`, `validate_keys` | UI-форма |
| `commands/run.rs` | `start_run`, `cancel_run`, `get_run` | Превью |
| `commands/reports.rs` | `list_reports`, `load_report_preview`, `open_report`, `reveal_report` | Расчёт |
| `report/json.rs` | Чтение `result.json`, валидация схемы, DTO | Генерация Excel |
| `report/xlsx.rs` | Fallback-парсинг `.xlsx` через `calamine` | Стили/редактирование |
| `diagnostics.rs` | Сбор версий, путей, лога, redaction | Отправка куда-либо |

---

## 5. IPC: команды

Все команды — `async`, возвращают `Result<T, UiError>`. DTO — с `#[serde(rename_all = "camelCase")]`, чтобы TypeScript видел `apiKeyHint`, а Rust — `api_key_hint`.

### 5.1. Список команд

| Команда | Вход | Выход | Что делает |
|:---|:---|:---|:---|
| `get_settings` | — | `SettingsView` | Читает конфиг, маскирует ключ, отдаёт путь |
| `save_settings` | `SettingsInput`, `force?: boolean` | `SettingsView` | Merge + атомарная запись + backup; `force` — перезаписать при внешнем изменении |
| `validate_keys` | — | `KeyCheckResult` | Проверяет сохранённые ключи (через Go `-check-keys` или HTTP) |
| `start_run` | `RunInput` | `RunSnapshot` | Валидирует, собирает args, запускает sidecar |
| `cancel_run` | — | `()` | Останавливает процесс |
| `get_run` | — | `RunSnapshot` | Текущее состояние (для восстановления UI) |
| `list_reports` | — | `ReportMeta[]` | Список `.xlsx` в папке отчётов (P1) |
| `load_report_preview` | `{ reportPath }` | `ReportPreview` | JSON sidecar или xlsx fallback |
| `open_report` | `{ reportPath }` | `()` | Открывает в Excel через opener |
| `reveal_report` | `{ reportPath }` | `()` | Показывает в Проводнике |
| `copy_diagnostics` | — | `String` | Текст диагностики без секретов (P1) |
| `get_app_info` | — | `AppInfo` | Версии UI/Go/contract, пути (P1) |
| `log_ui_error` | `{ message, stack? }` | `()` | Пишет ошибку WebView в лог (P1) |

### 5.2. Rust-сигнатуры (эскиз)

```rust
#[tauri::command]
async fn get_settings(app: tauri::AppHandle) -> Result<SettingsView, UiError>;

#[tauri::command]
async fn save_settings(
    app: tauri::AppHandle,
    state: tauri::State<'_, AppState>,
    input: SettingsInput,
    force: Option<bool>,
) -> Result<SettingsView, UiError>;

#[tauri::command]
async fn validate_keys(
    app: tauri::AppHandle,
    state: tauri::State<'_, AppState>,
) -> Result<KeyCheckResult, UiError>;

#[tauri::command]
async fn start_run(
    app: tauri::AppHandle,
    state: tauri::State<'_, AppState>,
    input: RunInput,
) -> Result<RunSnapshot, UiError>;

#[tauri::command]
async fn cancel_run(state: tauri::State<'_, AppState>) -> Result<(), UiError>;

#[tauri::command]
async fn get_run(state: tauri::State<'_, AppState>) -> Result<RunSnapshot, UiError>;

#[tauri::command]
async fn load_report_preview(
    app: tauri::AppHandle,
    report_path: String,
) -> Result<ReportPreview, UiError>;
```

### 5.3. TypeScript-обёртка

```ts
// src/lib/ipc.ts
import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";

export const ipc = {
  getSettings: () => invoke<SettingsView>("get_settings"),
  saveSettings: (input: SettingsInput, force = false) =>
    invoke<SettingsView>("save_settings", { input, force }),
  validateKeys: () => invoke<KeyCheckResult>("validate_keys"),
  startRun: (input: RunInput) => invoke<RunSnapshot>("start_run", { input }),
  cancelRun: () => invoke<void>("cancel_run"),
  getRun: () => invoke<RunSnapshot>("get_run"),
  preview: (reportPath: string) =>
    invoke<ReportPreview>("load_report_preview", { reportPath }),
  openReport: (reportPath: string) =>
    invoke<void>("open_report", { reportPath }),
  revealReport: (reportPath: string) =>
    invoke<void>("reveal_report", { reportPath }),
};

export const events = {
  runState: (cb: (s: RunSnapshot) => void) =>
    listen<RunSnapshot>("run:state", (e) => cb(e.payload)),
  runLog: (cb: (l: LogLine) => void) =>
    listen<LogLine>("run:log", (e) => cb(e.payload)),
  runFinished: (cb: (r: RunFinished) => void) =>
    listen<RunFinished>("run:finished", (e) => cb(e.payload)),
};
```

### 5.4. DTO

```ts
export interface SettingsView {
  clientId: string;
  apiKeySet: boolean;
  apiKeyHint: string | null;   // "••••abcd"
  prodazhi: number;
  postavka: number;
  clusters: string[];
  clustersAll: boolean;        // true => в config.yaml лежит "all"
  stockUrl: string;
  configPath: string;
  configWritable: boolean;
}

export interface SettingsInput {
  clientId: string;
  apiKey?: string | null;      // undefined/null = не менять; "" = удалить
  prodazhi: number;
  postavka: number;
  clusters: string[];
  clustersAll: boolean;
  stockUrl: string;
}

export type PeriodKind = "days" | "month" | "quarter";

export interface PeriodInput {
  kind: PeriodKind;
  days?: number;                // только для kind="days"
}

export interface RunInput {
  window: PeriodInput;
  target: PeriodInput;
  clustersAll: boolean;
  clusters: string[];
  placementFile?: string | null;
  offlineFile?: string | null;
  reportTimeoutMin: number;
  debug: boolean;
}

export type RunStatus =
  | "idle"
  | "starting"
  | "running"
  | "cancelling"
  | "succeeded"
  | "failed"
  | "cancelled";

export interface RunSnapshot {
  runId: string | null;
  status: RunStatus;
  phase: string | null;
  phaseMessage: string | null;
  startedAt: string | null;
  elapsedMs: number;
  commandPreview: string[];     // точные аргументы без секретов; UI может сокращать только визуально
  result: RunResult | null;
  error: UiError | null;
}

export interface LogLine {
  seq: number;
  ts: string;
  level: "debug" | "info" | "warn" | "error";
  message: string;
  raw?: string;
}
```

### 5.5. Полные DTO

Ниже — минимальный набор типов, который должен быть в `src/lib/types.ts` и соответствовать `schemas/run-result.schema.json`. Все поля — camelCase (Rust `#[serde(rename_all = "camelCase")]`).

```ts
export type CellValue = string | number | null;
export type ColumnKind = "text" | "int" | "money" | "auto";
export type PreviewSource = "json" | "xlsx";

export interface RunParams {
  mode: "online" | "offline" | "check_keys";
  windowDays: number | null;
  windowRaw: string | null;
  targetDays: number | null;
  targetRaw: string | null;
  clusters: string[];
  clustersAll: boolean;
  placementFile: string | null;
  offlineFile: string | null;
  reportTimeoutMin: number | null;
  debug: boolean;
}

export interface ReportMeta {
  path: string;
  fileName: string;
  sheets: string[];
  sizeBytes?: number;
  modifiedAt?: string;
}

export interface Summary {
  rows: number;
  outOfStock: number;
  needsFbo: number;
  needsFbs: number;
  ok: number;
  totalFboStock: number;
  paidStorageItems: number;
  storageSpent: number;
  storageSpentWithoutFbo: number;
  ozonForecast28: number;
  ozonForecastMonth: number;
  storageEstimate30: number;
  hasOzonForecast: boolean;
  placementLoaded: boolean;
  stockLoaded: boolean;
}

export interface Notes {
  placement: string;
  stock: string;
}

export interface InfoRow {
  label: string;
  value: string;
}

export interface PreviewColumn {
  id: string;
  title: string;
  group: string | null;
  kind: ColumnKind;
  format: string | null;
  cluster: string | null;
}

export interface UiError {
  code: string;
  message: string;
  detail?: string;
  hint?: string;
  phase?: string;
}

export interface RunResult {
  contract: number;
  ok: boolean;
  generatedAt: string;
  app?: { name?: string; version?: string; goVersion?: string };
  params?: RunParams;
  report: ReportMeta | null;
  summary: Summary | null;
  columns: PreviewColumn[] | null;
  rows: CellValue[][] | null;
  info: InfoRow[] | null;
  notes: Notes | null;
  error: UiError | null;
}

export interface ReportPreview {
  source: PreviewSource;
  contract: number | null;
  report: ReportMeta;
  params: RunParams | null;
  summary: Summary | null;
  columns: PreviewColumn[];
  rows: CellValue[][];
  info: InfoRow[];
  notes: Notes | null;
  truncated: boolean;
}

export interface KeyCheckResult {
  valid: boolean;
  checkedAt: string;
  code?: string;
  message?: string;
}

export interface AppInfo {
  uiVersion: string;
  contract: number;
  goVersion: string;
  configPath: string;
  reportsPath: string;
  sidecarPath: string;
}
```

Правила:

- `RunResult.report/summary/columns/rows/info` — `null` при ошибке и при `check_keys`.
- `ReportPreview.report` всегда заполнен: для fallback берётся из файла (`path`, `fileName`, `sheets`, `sizeBytes`, `modifiedAt`).
- `ReportPreview.params` может быть `null` для старого отчёта.
- `ReportPreview.truncated` — если сработал лимит 10 000 строк / 200 колонок.
- `commandPreview` в `RunSnapshot` — **точные аргументы**, не одна строка. UI может визуально сокращать длинные пути, но копирование и сравнение идут по полному массиву.

### 5.6. События

| Событие | Payload | Когда |
|:---|:---|:---|
| `run:state` | `RunSnapshot` | Любой переход состояния, смена фазы, завершение |
| `run:log` | `LogLine` | Новая строка лога (можно батчить) |
| `run:finished` | `RunFinished` | Процесс завершён и результат разобран |

```ts
export interface RunFinished {
  ok: boolean;
  result: RunResult | null;
  error: UiError | null;
}
```

Фронтенд подписывается **до** вызова `start_run`, иначе можно пропустить первые события. В `start_run` Rust возвращает текущий snapshot; если гонка — `get_run` добирает состояние.

> Tauri по умолчанию принимает аргументы команд в camelCase (`reportPath` → `report_path`). Если ваша версия/макрос требует snake_case, добавьте `#[tauri::command(rename_all = "snake_case")]` и передавайте `report_path`. Главное — не смешивать два стиля в одном проекте.

---

## 6. Жизненный цикл запуска

### 6.1. Состояния

```text
idle
  │ start_run (валидация ок)
  ▼
starting ── spawn error ──► failed
  │ spawn ok
  ▼
running ── exit 0 + result ok ──► succeeded
  │        ├─ exit 0 + result missing + xlsx ok ──► succeeded (fallback)
  │        ├─ exit ≠ 0 ──► failed
  │        └─ cancel ──► cancelling ──► cancelled
  ▼
```

Правила:

- `starting` — короткое состояние (проверка формы, spawn). Если spawn не удался, сразу `failed`.
- `running` — процесс жив. События обновляют `phase`.
- `cancelling` — пользователь нажал «Отменить»; процесс ещё убивается. Финальный статус — `cancelled`, даже если exit code 0 (отчёт мог успеть создаться, но пользователь его отменил; не показываем как успех).
- Повторный `start_run` при `running`/`cancelling` → `UiError { code: "RUN_IN_PROGRESS" }`.
- После `succeeded`/`failed`/`cancelled` можно запускать снова; старый snapshot заменяется.

### 6.2. Последовательность

```text
UI                    Rust                         Go
│ start_run(input)     │                            │
├─────────────────────►│                            │
│                      │ validate + build_args      │
│                      │ ensure dirs                │
│                      │ spawn sidecar              │
│◄─────────────────────┤ snapshot(starting)         │
│                      │                            ├─ config
│                      │◄──── NDJSON phase ─────────┤
│◄─ run:state ─────────┤                            ├─ auth
│◄─ run:log ───────────┤◄──── stderr slog ──────────┤
│                      │                            ├─ fetch...
│                      │◄──── NDJSON phase ─────────┤
│                      │                            ├─ export xlsx
│                      │◄──── exit code ────────────┤
│                      │ read result.json           │
│                      │ move sidecar json          │
│◄─ run:finished ──────┤                            │
```

### 6.3. Spawn

```rust
use tauri_plugin_shell::ShellExt;
use tauri_plugin_shell::process::CommandEvent;

pub async fn spawn_sidecar(
    app: &tauri::AppHandle,
    args: Vec<String>,
    run_dir: &std::path::Path,
) -> Result<(tauri::async_runtime::Receiver<CommandEvent>, tauri_plugin_shell::process::CommandChild), UiError> {
    let cmd = app
        .shell()
        .sidecar("ozonpilot")
        .map_err(|e| UiError::new("SIDECAR_NOT_FOUND", e.to_string()))?;

    let (rx, child) = cmd
        .args(args)
        .current_dir(run_dir)
        .env("OZONPILOT_UI", "1")
        .spawn()
        .map_err(|e| UiError::new("SPAWN_FAILED", e.to_string()))?;

    Ok((rx, child))
}
```

**Обязательно проверить на Windows:**

1. **Не мелькает ли чёрное консольное окно.** Если да — Tauri/плагин не выставил `CREATE_NO_WINDOW`; перейдите на `std::process::Command` с `creation_flags(0x08000000)` и путём к sidecar, разрешённым вручную.
2. **stdin не наследуется.** Если плагин оставляет stdin открытым, `-no-input` всё равно спасает, но лучше явно `Stdio::null()`.
3. **Пути с кириллицей/пробелами.** Аргументы — массив, не строка.

Если нужен полный контроль, используйте `std::process::Command`:

```rust
#[cfg(windows)]
use std::os::windows::process::CommandExt;

let mut cmd = std::process::Command::new(sidecar_path);
cmd.args(&args)
   .current_dir(run_dir)
   .stdin(Stdio::null())
   .stdout(Stdio::piped())
   .stderr(Stdio::piped());
#[cfg(windows)]
cmd.creation_flags(0x08000000); // CREATE_NO_WINDOW
let mut child = cmd.spawn()?;
```

Тогда path к sidecar нужно разрешить:

```rust
fn sidecar_path(_app: &tauri::AppHandle) -> Result<PathBuf, UiError> {
    // В bundle Tauri может оставить имя с target triple или без — проверяем оба.
    let exe_dir = std::env::current_exe()?.parent().unwrap().to_path_buf();
    let bundled = exe_dir.join("ozonpilot.exe");
    if bundled.exists() {
        return Ok(bundled);
    }
    let bundled_triple = exe_dir.join(format!("ozonpilot-{}.exe", env!("TARGET_TRIPLE")));
    if bundled_triple.exists() {
        return Ok(bundled_triple);
    }
    // В dev: src-tauri/binaries/ozonpilot-<triple>.exe
    let dev = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
        .join("binaries")
        .join(format!("ozonpilot-{}.exe", env!("TARGET_TRIPLE"))); // см. build.rs
    if dev.exists() {
        return Ok(dev);
    }
    Err(UiError::new("SIDECAR_NOT_FOUND", "OzonPilot.exe не найден"))
}
```

`TARGET_TRIPLE` можно получить в `build.rs`:

```rust
fn main() {
    let triple = std::env::var("TARGET").unwrap();
    println!("cargo:rustc-env=TARGET_TRIPLE={triple}");
    tauri_build::build();
}
```

### 6.4. Чтение потоков

`CommandEvent::Stdout`/`Stderr` — это **байтовые чанки**, а не гарантированные строки. Один чанк может содержать половину JSON-строки или несколько строк сразу. Нужен построчный буфер:

```rust
struct LineBuffer {
    buf: Vec<u8>,
}

impl LineBuffer {
    fn push(&mut self, chunk: &[u8], mut on_line: impl FnMut(&str)) {
        self.buf.extend_from_slice(chunk);
        while let Some(pos) = self.buf.iter().position(|b| *b == b'\n') {
            let line: Vec<u8> = self.buf.drain(..=pos).collect();
            let text = String::from_utf8_lossy(&line[..line.len() - 1]);
            on_line(text.trim_end_matches('\r'));
        }
    }

    fn flush(&mut self, mut on_line: impl FnMut(&str)) {
        if !self.buf.is_empty() {
            let text = String::from_utf8_lossy(&self.buf);
            on_line(text.trim_end_matches('\r'));
            self.buf.clear();
        }
    }
}
```

Использование:

```rust
let mut out = LineBuffer { buf: Vec::new() };
let mut err = LineBuffer { buf: Vec::new() };

tauri::async_runtime::spawn(async move {
    while let Some(event) = rx.recv().await {
        match event {
            CommandEvent::Stdout(bytes) => out.push(&bytes, |line| handle_stdout(line, &state, &app)),
            CommandEvent::Stderr(bytes) => err.push(&bytes, |line| handle_stderr(line, &state, &app)),
            CommandEvent::Terminated(payload) => {
                out.flush(|line| handle_stdout(line, &state, &app));
                err.flush(|line| handle_stderr(line, &state, &app));
                finish_run(payload.code, &state, &app).await;
            }
            _ => {}
        }
    }
});
```

- Не парсите NDJSON по чанку: только по строке.
- `handle_stdout` получает только полные строки; пустые игнорирует.
- Декодируйте **байты в UTF-8 lossy**, а не `String::from_utf8` — иначе одна битая последовательность уронит чтение.
- Не делайте `await` на каждый лог: обновляйте состояние под `Mutex`, отправляйте событие, но не блокируйте чтение.

### 6.5. Завершение

1. Дождаться `Terminated` (exit code).
2. Прочитать `<run_dir>/result.json`, если есть.
3. Если `ok:true`:
   - взять `report.path`;
   - проверить, что файл существует и лежит внутри `reports_dir`;
   - скопировать `result.json` в `<report_stem>.report.json` (атомарно);
   - статус `succeeded`, emit `run:finished`.
4. Если `ok:false`:
   - статус `failed`, error из `result.json`.
5. Если `result.json` нет:
   - exit 0 + найден новый `.xlsx` → `succeeded` (fallback), превью из xlsx;
   - иначе `failed` с `UNKNOWN`, текст из последних строк stderr.
6. Убрать `run_dir` (или оставить при ошибке для диагностики; чистить старше 7 дней).

**Поиск отчёта без `result.json`:**

- regex по stderr: `Excel-отчет сохранен.*file=(\S+)`;
- иначе самый новый `.xlsx` в `reports_dir` с `mtime >= started_at`.
- Не доверяйте пути из лога blindly: canonicalize и проверьте, что он внутри `reports_dir`.

### 6.6. Отмена

```rust
pub async fn cancel(state: &AppState) -> Result<(), UiError> {
    let mut guard = state.run.lock().await;
    guard.status = RunStatus::Cancelling;
    if let Some(child) = guard.child.take() {
        let _ = child.kill();
        // Windows: добить дерево, если остались дети (на всякий случай).
        #[cfg(windows)]
        {
            let _ = std::process::Command::new("taskkill")
                .args(["/PID", &child.pid().to_string(), "/T", "/F"])
                .creation_flags(0x08000000)
                .status();
        }
    }
    Ok(())
}
```

- `CommandChild::kill()` убивает только сам процесс; у Go нет дочерних, но `taskkill /T` — страховка.
- Если тип `CommandChild` не `Send`/`Sync` в вашей версии, храните только `pid: u32` и убивайте через `taskkill /PID <pid> /T /F`; не храните сам `CommandChild` в общем состоянии.
- После kill дождитесь `Terminated` (таймаут 3 с), затем `cancelled`.
- Не удаляйте `run_dir` сразу: лог может понадобиться.
- Если процесс уже завершился, `cancel` не должен превращать успех в отмену: проверяйте `status == Running`.

### 6.7. Закрытие окна

В Tauri 2:

```rust
.on_window_event(|window, event| {
    if let tauri::WindowEvent::CloseRequested { api, .. } = event {
        if state.is_running() {
            api.prevent_close();
            // показать диалог; при подтверждении — cancel + window.close()
        }
    }
})
```

Диалог — через `tauri-plugin-dialog` или собственный React-модал. Не убивайте процесс в `Drop`: это ненадёжно. Явно обработайте `CloseRequested` и `RunEvent::ExitRequested`.

### 6.8. Временная папка запуска и `.report.json`

- `run-id = YYYYMMDD-HHMMSS-<uuid4>` (например, `20261110-201402-3f2a...`).
- `run_dir = %TEMP%\OzonPilot\<run-id>`; создать до spawn; внутри — `result.json` и `run.log`.
- Go пишет `-result-json <run_dir>\result.json`.
- После успеха UI копирует `result.json` в `reports\<stem>.report.json` **атомарно** (temp + rename).
- Если копирование не удалось (нет прав/место): запуск всё равно `succeeded`; предпросмотр в текущей сессии читает `<run_dir>\result.json`; в истории будет fallback `.xlsx`; покажите предупреждение «Не удалось сохранить файл предпросмотра; история откроется из Excel».
- Успех: удалить `run_dir` после копирования (или оставить, если копирование не удалось).
- Ошибка/отмена: оставить `run_dir` для диагностики; фоновой cleanup удаляет папки старше 7 дней при старте приложения.
- Не удаляйте `run_dir`, пока открыт экран результата/превью: путь может использоваться.

---

## 7. Конфиг

### 7.1. Пути

| Что | Windows | Unix |
|:---|:---|:---|
| Конфиг | `%APPDATA%\CLIForOZON\config.yaml` | `~/.config/CLIForOZON/config.yaml` |
| Отчёты | `%LOCALAPPDATA%\OzonPilot\reports` | `~/.local/share/OzonPilot/reports` |
| Логи UI | `%LOCALAPPDATA%\OzonPilot\logs` | `~/.local/share/OzonPilot/logs` |
| Временные запуски | `%TEMP%\OzonPilot\<run-id>` | `/tmp/OzonPilot/<run-id>` |
| UI prefs | `%LOCALAPPDATA%\OzonPilot\ui-prefs.json` | `~/.local/share/OzonPilot/ui-prefs.json` |

**Не используйте `app_config_dir()` Tauri** — он даст `%APPDATA%\ru.ozonpilot.desktop`, а CLI читает `%APPDATA%\CLIForOZON`. Только `dirs::config_dir().join("CLIForOZON")`.

Проверка на Windows: `dirs::config_dir()` возвращает `%APPDATA%` (Roaming), как и `os.UserConfigDir()` в Go. Это важно.

**Длинные пути (>260):** Tauri/Rust и Go могут расходиться. Включите `longPathAware` в манифесте приложения и проверьте на пути из 300+ символов (R-45); при необходимости используйте `\\?\`-префикс для Rust-операций. Не обещайте поддержку, пока не проверили на VM.

### 7.2. Модель

```rust
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct FileConfig {
    #[serde(default)]
    pub client_id: String,
    #[serde(default)]
    pub api_key: String,
    #[serde(default = "default_prodazhi")]
    pub prodazhi: i32,
    #[serde(default = "default_postavka")]
    pub postavka: i32,
    #[serde(default = "default_clusters")]
    pub clusters: String,
    #[serde(default)]
    pub stock_url: String,
    #[serde(default)]
    pub stock_prompted: bool,
    #[serde(flatten)]
    pub extra: serde_yaml_ng::Mapping, // неизвестные ключи сохраняем
}
```

При чтении:

1. Если файла нет — вернуть дефолты, `configWritable = true` (папку можно создать).
2. Прочитать как `Value::Mapping`, а не сразу в структуру: так можно сохранить неизвестные ключи и отличить «ключа нет» от «пустая строка».
3. Заполнить известные поля, остальное — в `extra`.
4. Валидировать типы; если `prodazhi: "abc"` — ошибка `CONFIG_INVALID`, не молчаливый дефолт.
5. `clusters` (строка) → `SettingsView`:
   - `trim == "all"` (без учёта регистра) → `clustersAll = true`, `clusters = []`;
   - иначе split по `,`, trim каждого, выбросить пустые, dedupe с сохранением порядка → `clusters`, `clustersAll = false`.
6. `configWritable` — не «на глаз», а проба: создать временный файл в каталоге конфига, записать 1 байт, удалить. Если ошибка — `false`. Не считать `false`, если каталога ещё нет (его можно создать).
7. `apiKeySet`/`apiKeyHint` — из `api_key`; полный ключ в `SettingsView` не кладём.

`stock_prompted` — внутреннее поле. UI не показывает его пользователю и выставляет `true` при **любом** сохранении настроек: UI заменяет интерактивный вопрос CLI. Если пользователь хочет вернуть вопрос, он запускает CLI с `-ask-stock`.

### 7.3. Сохранение

Алгоритм:

1. Взять advisory-lock `config.yaml.lock` (только UI; Go лок не берёт).
2. Перечитать файл, сравнить `mtime`/hash с тем, что было при открытии. Если изменился и `force != true` — вернуть `CONFIG_CHANGED` и спросить UI. Если `force == true` — сделать backup и продолжить (пользователь явно выбрал «Перезаписать мои»).
3. Собрать `Mapping`: известные ключи + `extra`.
4. Записать `client_id`/`api_key` строками в кавычках (сериализатор сделает это сам).
5. Создать backup `config.yaml.bak-YYYYMMDD-HHMMSS` (хранить 5 последних).
6. Записать во временный файл в той же папке, `sync_all`, `persist` (rename) на место.
7. Перечитать и проверить, что YAML валиден и ключи читаются.
8. Освободить lock.

Значение `clusters` при записи:

- `clustersAll == true` → строка `"all"`;
- иначе `clusters.join(",")` без пробелов вокруг запятых (имена с запятыми не допускаются, см. валидацию);
- пустой список без `all` — ошибка `INVALID_ARGS` (не сохраняем).

`stock_prompted` всегда `true`. `stock_url` — канонический CSV (см. 7.5) или пустая строка.

```rust
use tempfile::NamedTempFile;

fn write_atomic(path: &Path, value: &serde_yaml_ng::Value) -> Result<(), UiError> {
    let dir = path.parent().ok_or_else(|| UiError::new("CONFIG_WRITE", "нет папки"))?;
    std::fs::create_dir_all(dir)?;
    let mut tmp = NamedTempFile::new_in(dir)?;
    serde_yaml_ng::to_writer(tmp.as_file_mut(), value)?;
    tmp.as_file_mut().sync_all()?;
    tmp.persist(path).map_err(|e| UiError::new("CONFIG_WRITE", e.to_string()))?;
    Ok(())
}
```

На Unix после записи выставьте `0600` на файл и `0700` на каталог; на Windows ACL наследуется от профиля.

**Комментарии в YAML не сохраняются** при чтении/записи через `serde_yaml_ng`. Это осознанный компромисс: конфиг генерируется Viper и обычно без комментариев. Если пользователь добавил комментарии руками, они могут исчезнуть; предупредите об этом в настройках или используйте line-based editor (P2).

### 7.4. Api-Key

- UI никогда не получает полный сохранённый ключ.
- `apiKeySet = !api_key.is_empty()`.
- `apiKeyHint = format!("••••{}", last4)`.
- `save_settings`:
  - `api_key: None` → оставить как есть;
  - `api_key: Some("")` → очистить;
  - `api_key: Some(s)` → заменить (trim, запрет `\n`/`\r`).
- Не логировать `api_key` ни на одном уровне.
- В `result.json` и событиях ключей нет вообще.

### 7.5. Ссылка на таблицу наличия

UI может хранить как исходную ссылку Google, так и готовый CSV-URL: Go `stocktable.Load` вызывает `ExportURL` и сам преобразует. Для совместимости с README лучше сохранять канонический CSV:

```text
https://docs.google.com/spreadsheets/d/<ID>/export?format=csv&gid=<GID>
```

Правила преобразования — как в `internal/stocktable/stocktable.go`:

- `/spreadsheets/d/<id>/...` → `/spreadsheets/d/<id>/export?format=csv&gid=<gid>`;
- `/spreadsheets/d/e/<id>/pub...` → `/spreadsheets/d/e/<id>/pub?output=csv&gid=<gid>`;
- `gid` из query или fragment;
- поддерживаются только `docs.google.com` и `spreadsheets.google.com`.

При сохранении `stock_prompted = true` — чтобы CLI не спрашивал заново.

### 7.6. UI prefs и приоритет

`ui-prefs.json` — **не** второй конфиг. Он хранит только локальные удобства:

```json
{
  "version": 1,
  "window": { "width": 1280, "height": 840 },
  "autoOpenPreview": false,
  "lastRun": {
    "window": { "kind": "days", "days": 28 },
    "target": { "kind": "days", "days": 25 },
    "clustersAll": false,
    "clusters": ["Москва"],
    "reportTimeoutMin": 5,
    "debug": false,
    "placementFile": null,
    "offlineFile": null
  }
}
```

Правила:

- При старте форма берёт значения **из `config.yaml`** (FR-2.12).
- `lastRun` используется только кнопкой «Повторить последний запуск»; она подставляет параметры, но не меняет `config.yaml`.
- «Сохранить как значения по умолчанию» пишет в `config.yaml`, а не в prefs.
- `ui-prefs.json` можно удалить без потери ключей; битый файл игнорируется (дефолты), не блокирует запуск.
- Окно/тема/автооткрытие превью — тоже prefs.

---

## 8. Отчёты и предпросмотр

### 8.1. Два источника

```text
report.xlsx ──► Excel для человека
report.report.json ──► превью в UI (точная структура)
```

`result.json` создаёт Go по флагу `-result-json`. UI после успеха копирует его рядом с xlsx:

```text
%LOCALAPPDATA%\OzonPilot\reports\
  ozon_supply_2026-11-10_20-14-02.xlsx
  ozon_supply_2026-11-10_20-14-02.report.json
```

Если JSON нет (старый отчёт, сбой копирования) — fallback на `calamine`.

### 8.2. DTO превью

```rust
#[derive(Serialize)]
#[serde(rename_all = "lowercase")]
pub enum PreviewSource { Json, Xlsx }

#[derive(Serialize)]
#[serde(rename_all = "lowercase")]
pub enum ColumnKind { Text, Int, Money, Auto }

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ReportPreview {
    pub source: PreviewSource,        // "json" | "xlsx"
    pub contract: Option<u32>,
    pub report: ReportMeta,
    pub params: Option<RunParams>,
    pub summary: Option<Summary>,
    pub columns: Vec<PreviewColumn>,
    pub rows: Vec<Vec<CellValue>>,
    pub info: Vec<InfoRow>,
    pub notes: Option<Notes>,
    pub truncated: bool,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PreviewColumn {
    pub id: String,
    pub title: String,
    pub group: Option<String>,
    pub kind: ColumnKind,             // "text" | "int" | "money" | "auto"
    pub format: Option<String>,
    pub cluster: Option<String>,
}
```

`CellValue` — `serde_json::Value` (string/number/null). Не делайте строгий enum: в Excel могут появиться новые типы.

### 8.3. JSON-путь

1. Canonicalize `report_path`.
2. Проверить, что путь внутри `reports_dir` (защита от чтения произвольных файлов).
3. Найти `<stem>.report.json`.
4. Прочитать не больше 50 МБ; `serde_json::from_slice`.
5. Проверить `contract >= 1`; если больше 1 — предупредить, но попробовать прочитать известные поля. Если меньше 1 — ошибка «Обновите приложение».
6. Проверить, что `columns.len()` совпадает с длиной каждой строки; если нет — считать JSON битым и перейти к xlsx-fallback; `REPORT_CORRUPT` возвращать только если и xlsx не читается.
7. Ограничить `rows` до 10 000 и `columns` до 200; если больше — `truncated: true` (для UI это сигнал).
8. Вернуть DTO.
9. Любая ошибка парсинга/валидации JSON — не фатальна сразу: сначала fallback `.xlsx`; ошибку показываем, только если не удалось и это.

### 8.4. XLSX fallback

`calamine` читает значения, но не стили. Поэтому:

1. Открыть workbook, взять лист «Поставки» (или первый).
2. Прочитать диапазон.
3. **Строка 1** — группы. В merged-ячейках значение есть только в первой; делаем forward-fill по непустым строкам:
   ```text
   ["", "", "", "Хранение", "", "", "", "Продажи", "Остаток", "Москва", "", "", ...]
   → ["", "", "", "Хранение", "Хранение", "Хранение", "Хранение", "Продажи", "Остаток", "Москва", "Москва", "Москва", ...]
   ```
4. **Строка 2** — заголовки колонок.
5. **Строки 3+** — данные.
6. `kind`:
   - заголовок содержит `(₽)`, `Списано`, `Прогноз`, `Оценка` → `money`;
   - `Артикул`, `Размещение`, `Статус` → `text`;
   - иначе `int`.
7. `cluster`: группа не из `{"Хранение","Продажи","Остаток","Оценка"}` и не пустая → это кластер.
8. `info`: лист «Общая информация», строки 3+, первые две ячейки; пропустить пустые.
9. `summary`: посчитать `rows`, статусы по последней колонке, сумму денежных колонок; если не получается — `null`.
10. Цвета: назначить палитру по порядку кластеров; статусы — по значению. Точные стили Excel не восстанавливаем.

Ограничения fallback:

- объединённые ячейки, шрифты, ширины, границы теряются;
- если Ozon/пользователь переименовал лист — берём первый;
- если структура другая — показываем ошибку, не пытаемся «угадать» бесконечно.

### 8.5. Таблица в UI

- `ReportTable` получает `columns`, `rows`, `summary`.
- Строит `<colgroup>` с ширинами: артикул 240 px, деньги 120 px, числа 96 px, поставка 110 px, статус 130 px.
- Верхняя строка групп: merge consecutive columns with same `group`; для `null` — пустая ячейка с фоном.
- Sticky:
  - контейнер `overflow: auto`;
  - `thead` `position: sticky; top: 0; z-index: 3`;
  - первая колонка `position: sticky; left: 0; z-index: 4`;
  - угол (пересечение) `z-index: 5`.
- Виртуализация только по строкам; `thead` вне виртуализатора.
- `rowHeight = 32`; при `comfortable` — 40 (P1).
- Цвета — из `reportPalette.ts`, не из Tailwind-классов на каждую ячейку (динамические hex).
- Форматирование:
  - `int`: `new Intl.NumberFormat("ru-RU").format(v)`;
  - `money`: `new Intl.NumberFormat("ru-RU", { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(v) + " ₽"`;
  - `auto`: по типу значения — число → `int`, строка → как есть, `null` → `—` (это колонка «Наличие "Офис"»: там бывает и число, и «1 уценка»);
  - `null` → `—`; `"-"` (нет размещения) → `-`.
- `truncated: true` → баннер «Показаны первые 10 000 строк; полный отчёт — в Excel». Таблица всё равно виртуализируется.
- `summary: null` (например, fallback xlsx не смог посчитать) → карточки скрываются, показывается «Сводка недоступна; откройте Excel».
- `contract > 1` → баннер «Версия OzonPilot новее; часть полей может не отобразиться». Известные поля читаются, неизвестные игнорируются. `contract < 1` → ошибка «Обновите приложение».

### 8.6. Производительность превью

- Парсинг JSON — в `tauri::async_runtime::spawn_blocking`, не в UI-потоке.
- 400 × 97 ≈ 39k ячеек; React не должен создавать 39k компонентов. Виртуализация + мемоизация.
- Поиск/фильтр — на клиенте по массиву; `useDeferredValue` или debounce.
- Не отправляйте превью в WebView повторно при каждом ресайзе.
- Если JSON > 50 МБ — откажитесь с понятной ошибкой (такого быть не должно: 400 строк ≈ 2–5 МБ).

---

## 9. Безопасность

| Угроза | Мера |
|:---|:---|
| XSS в WebView | CSP `default-src 'self'`; никаких `dangerouslySetInnerHTML` с данными; внешние ссылки — только через opener. |
| Утечка Api-Key | Не отдаём полный ключ в WebView; маска; не логируем; redaction в диагностике. |
| Подмена аргументов | Аргументы — массив; валидация полей; никакой shell-строки. |
| Чтение произвольных файлов | `load_report_preview`/`open_report` принимают только путь внутри `reports_dir`; canonicalize + `starts_with`. |
| Запись произвольных файлов | UI пишет только `config.yaml`, `reports/`, `logs/`, `temp/`; пути не из WebView, а из Rust. |
| Path traversal | Не доверять `reportPath` из URL; всегда проверять. |
| Огромный JSON/лог | Лимиты 50 МБ / 5 000 строк / 2 МБ; таймауты чтения. |
| Поддельный sidecar | Sidecar лежит рядом с приложением; не искать в `PATH`; проверять существование. |
| Инъекция в `taskkill` | PID — число из `CommandChild::pid()`, не строка из UI. |
| Сетевые утечки | WebView не ходит в сеть; Go — только Ozon API; Rust — только опциональная проверка ключей; телеметрии нет. |

**CSP (пример):**

```json
"security": {
  "csp": "default-src 'self'; img-src 'self' asset: http://asset.localhost; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src ipc: http://ipc.localhost"
}
```

В dev Vite нужен `ws://localhost:1420`; Tauri подставляет dev-CSP. Если ломается HMR — добавьте `connect-src` только для dev, не для продакшена.

**Capabilities (минимум):**

```json
{
  "$schema": "../gen/schemas/desktop-schema.json",
  "identifier": "default",
  "description": "main window",
  "windows": ["main"],
  "permissions": [
    "core:default",
    "opener:default",
    "dialog:default"
  ]
}
```

Не выдавайте `shell:allow-execute` фронтенду: sidecar запускается из Rust, а не из JS. Если добавляете `shell` в capabilities — вы открываете выполнение команд из WebView, это не нужно.

> В некоторых версиях Tauri shell-scope проверяется и для Rust API. Если sidecar не запускается с `SIDECAR_NOT_FOUND`/permission error, добавьте **узкий** scope на конкретный sidecar (например, `shell:allow-spawn` с allowlist `binaries/ozonpilot`), но не `shell:allow-execute` для произвольных команд. Альтернатива без plugin-scope — `std::process::Command` с путём из `sidecar_path()`.

---

## 10. Упаковка и распространение

### 10.1. `tauri.conf.json` (эскиз)

```json
{
  "$schema": "https://schema.tauri.app/config/2",
  "productName": "OzonPilot Desktop",
  "version": "1.0.0",
  "identifier": "ru.ozonpilot.desktop",
  "build": {
    "beforeDevCommand": "pnpm dev",
    "devUrl": "http://localhost:1420",
    "beforeBuildCommand": "pnpm build:app",
    "frontendDist": "../dist"
  },
  "app": {
    "windows": [
      {
        "label": "main",
        "title": "OzonPilot Desktop",
        "width": 1280,
        "height": 840,
        "minWidth": 1000,
        "minHeight": 640,
        "resizable": true
      }
    ],
    "security": {
      "csp": "default-src 'self'; img-src 'self' asset: http://asset.localhost; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src ipc: http://ipc.localhost"
    }
  },
  "bundle": {
    "active": true,
    "targets": ["nsis"],
    "icon": ["icons/32x32.png", "icons/128x128.png", "icons/icon.ico"],
    "externalBin": ["binaries/ozonpilot"],
    "windows": {
      "webviewInstallMode": { "type": "embedBootstrapper" },
      "nsis": { "installMode": "currentUser" }
    }
  }
}
```

- `externalBin` указывает **без** target triple и расширения; файл — `binaries/ozonpilot-x86_64-pc-windows-msvc.exe`.
- `identifier` не должен заканчиваться на `.app`.
- `embedBootstrapper` добавляет ~1.8 МБ, но не требует сети при установке WebView2. Для офлайн-сценария это лучше, чем `downloadBootstrapper`.
- `nsis.installMode: "currentUser"` — установка в `%LOCALAPPDATA%\Programs`, без UAC.

Один экземпляр (NFR-13):

```rust
tauri::Builder::default()
    .plugin(tauri_plugin_single_instance::init(|app, _argv, _cwd| {
        if let Some(window) = app.get_webview_window("main") {
            let _ = window.set_focus();
            let _ = window.unminimize();
        }
    }))
    // ...
```

Без этого второй запуск создаст второй процесс и вторую пару «настройки/запуск», что ломает D7.

### 10.2. Сборка sidecar

`desktop/scripts/build-sidecar.ps1`:

```powershell
$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $PSScriptRoot
$root = Resolve-Path (Join-Path $here "..")
$triple = (rustc -vV | Select-String '^host:').ToString().Split(' ')[1]
$out = Join-Path $here "src-tauri\binaries\ozonpilot-$triple.exe"

Push-Location $root
try {
    go build -trimpath -ldflags="-s -w" -o $out ./cmd/app
} finally {
    Pop-Location
}
Write-Host "Sidecar: $out"
```

`package.json`:

```json
{
  "scripts": {
    "dev": "vite",
    "build": "tsc -b && vite build",
    "sidecar": "powershell -ExecutionPolicy Bypass -File scripts/build-sidecar.ps1",
    "build:app": "pnpm sidecar && pnpm build",
    "tauri": "tauri"
  }
}
```

Порядок:

```powershell
cd desktop
pnpm install
pnpm sidecar
pnpm tauri dev
# релиз:
pnpm tauri build
```

`pnpm tauri build` вызовет `beforeBuildCommand: pnpm build:app`, который пересоберёт sidecar и фронтенд. Для `dev` sidecar нужно собрать один раз (или добавить `predev`).

### 10.3. Что попадает в установщик

```text
OzonPilot Desktop.exe
ozonpilot-x86_64-pc-windows-msvc.exe   (sidecar, рядом)
resources/...
WebView2 bootstrapper (если embed)
```

Проверьте после установки:

- sidecar лежит рядом с основным exe;
- `reports` создаётся в `%LOCALAPPDATA%`;
- конфиг читается из `%APPDATA%\CLIForOZON`;
- приложение запускается без администратора;
- нет чёрного окна консоли.

### 10.4. Версионирование

- `desktop/package.json` version = `tauri.conf.json` version = `Cargo.toml` version.
- Go: `go build -ldflags "-X main.version=1.0.0"`; `-version` печатает версию и contract.
- UI показывает обе версии в «О программе».
- Несовпадение contract version → предупреждение, но не блокировка (если поля совместимы).

### 10.5. CI

Windows job:

```yaml
name: desktop
on: [push, pull_request]
jobs:
  build:
    runs-on: windows-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version-file: go.mod }
      - uses: pnpm/action-setup@v4
        with: { version: 9 }
      - uses: actions/setup-node@v4
        with: { node-version: 20, cache: pnpm, cache-dependency-path: desktop/pnpm-lock.yaml }
      - uses: dtolnay/rust-toolchain@stable
      - run: pnpm install --frozen-lockfile
        working-directory: desktop
      - run: pnpm sidecar
        working-directory: desktop
      - run: go test ./...
      - run: pnpm test
        working-directory: desktop
      - run: cargo test
        working-directory: desktop/src-tauri
      - run: pnpm tauri build
        working-directory: desktop
      - uses: actions/upload-artifact@v4
        with:
          name: ozonpilot-desktop
          path: desktop/src-tauri/target/release/bundle/nsis/*.exe
```

Существующий Go CI (Ubuntu) не трогаем; добавляем Windows job для sidecar/desktop.

---

## 11. Логи и диагностика

### 11.1. Что логируем

- старт/финиш запуска, статус, длительность;
- команда без секретов;
- фазы и предупреждения;
- ошибки Rust/UI с контекстом;
- путь к отчёту.

### 11.2. Чего не логируем

- `api_key`, `client_id` (client_id не секрет, но лучше не писать целиком);
- содержимое `config.yaml`;
- полные ответы Ozon (могут содержать данные магазина);
- токены/заголовки.

### 11.3. Redaction

Перед записью в лог/диагностику:

```rust
fn redact(s: &str) -> String {
    // api_key: "..."
    let re = Regex::new(r#"(?i)(api[_-]?key\s*[:=]\s*")[^"]*(")"#).unwrap();
    re.replace_all(s, "${1}***${2}").to_string()
}
```

Плюс явно не передавайте ключ в шаблоны.

### 11.4. Файлы

- `%LOCALAPPDATA%\OzonPilot\logs\ui.log` — rolling daily/size, 5 файлов.
- `<run_dir>\run.log` — сырой stderr Go, если нужен для диагностики; хранить 7 дней.
- `LogLine`:
  - `seq` — монотонный счётчик Rust на запуск;
  - `ts` — из `time=` в строке Go, если распарсили; иначе `now()` Rust;
  - `level` — из `level=`; иначе `info`;
  - `message` — `msg=`; если не распарсили — вся строка;
  - `raw` — исходная строка (для «Технических деталей»).
- «Скопировать диагностику» собирает:
  - версия UI, contract, Go, ОС, WebView2;
  - команда;
  - конфиг без секретов;
  - последние 500 строк;
  - ошибка (`code`, `message`, `detail`).

---

## 12. Производительность и отзывчивость

| Место | Мера |
|:---|:---|
| Чтение конфига | < 50 мс; кэш в памяти |
| Старт run | < 300 мс до spawn |
| Лог | батчинг обновлений UI раз в 100 мс; буфер 5 000 строк |
| Превью JSON | парсинг в `spawn_blocking`; < 1 с на 5 МБ |
| Таблица | виртуализация; 60 fps при прокрутке |
| Поиск | debounce 150 мс; `useDeferredValue` |
| Память | < 300 МБ при 500 × 30 |

Не блокируйте `async`-рантайм синхронным чтением больших файлов: `tokio::fs` или `spawn_blocking`.

---

## 13. Отказы и деградация

| Отказ | Поведение |
|:---|:---|
| Sidecar не найден | `SIDECAR_NOT_FOUND`: «Переустановите приложение»; лог с ожидаемым путём |
| Sidecar не запускается | `SPAWN_FAILED`: путь, код ошибки, «Скопировать диагностику» |
| Процесс упал без `result.json` | `failed` + последние строки stderr + код из exit |
| `result.json` битый | Пробуем xlsx; если и он битый — `REPORT_CORRUPT` |
| Excel создан, JSON нет | Успех, превью из xlsx, баннер |
| Папка отчётов недоступна | `REPORT_DIR`; не запускаем, показываем путь |
| Конфиг недоступен на запись | `CONFIG_WRITE`; настройки не сохраняются, но приложение работает |
| WebView2 отсутствует | Установщик ставит bootstrapper; иначе — сообщение |
| Конфиг изменён извне | `CONFIG_CHANGED`; UI предлагает «Перезагрузить» (по умолчанию), «Перезаписать мои» (`force=true`) или «Отмена» |
| Нет сети | `AUTH_NETWORK`/`DATA_FETCH`; превью и настройки работают |
| Пользователь закрыл окно | Диалог; kill; без осиротевших процессов |

---

## 14. Ошибки и их отображение

`UiError`:

```rust
#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct UiError {
    pub code: String,
    pub message: String,
    pub detail: Option<String>,
    pub hint: Option<String>,
    pub phase: Option<String>,
}
```

| Код | Заголовок | Действия |
|:---|:---|:---|
| `SIDECAR_NOT_FOUND` | Не найден OzonPilot.exe | Переустановить, диагностика |
| `SPAWN_FAILED` | Не удалось запустить расчёт | Повторить, диагностика |
| `RUN_IN_PROGRESS` | Расчёт уже идёт | Дождаться/отменить |
| `AUTH_MISSING` | Ключи не заданы | Настройки |
| `AUTH_INVALID` | Ozon отклонил ключи | Настройки, проверить ключи |
| `AUTH_NETWORK` | Нет связи с Ozon | Повторить |
| `AUTH_UNAVAILABLE` | Ozon временно недоступен | Повторить позже |
| `CONFIG_READ` | Не удалось прочитать настройки | Открыть папку |
| `CONFIG_INVALID` | Файл настроек повреждён | Backup + создать новый |
| `CONFIG_WRITE` | Не удалось сохранить настройки | Проверить права, повторить |
| `CONFIG_CHANGED` | Файл изменён другой программой | Перезагрузить/перезаписать |
| `INVALID_ARGS` | Некорректные параметры | Исправить форму |
| `OFFLINE_FILE` | Не удалось прочитать offline JSON | Проверить файл/путь |
| `DATA_FETCH` | Ozon не отдал данные | Повторить позже |
| `REPORT_DIR` | Нет доступа к папке отчётов | Открыть папку, повторить |
| `REPORT_EXPORT` | Не удалось сохранить Excel | Повторить, диагностика |
| `REPORT_CORRUPT` | Не удалось прочитать отчёт | Excel, папка |
| `REPORT_NOT_FOUND` | Файл отчёта не найден | Папка, новый запуск |
| `CANCELLED` | Расчёт отменён | Запустить снова |
| `UNKNOWN` | Расчёт завершился с ошибкой | Повторить, диагностика |
| `INTERNAL` | Внутренняя ошибка | Диагностика |

Маппинг кодов Go → `UiError` — в [04-cli-contract.md](04-cli-contract.md#9-коды-ошибок). Fallback-маппинг по тексту stderr — там же.

---

## 15. Альтернативы и почему отклонены

| Вариант | Почему нет |
|:---|:---|
| Electron | Тяжелее, больше памяти, Node в продакшене; Tauri уже выбран. |
| Wails (Go UI) | Пользователь выбрал Rust+Tauri; Wails дал бы другой стек. |
| UI сам ходит в Ozon API | Дублирование формул/пагинации/лимитов; расхождения с CLI. |
| UI сам считает поставки | Два источника истины; тесты и доверие теряются. |
| Парсить только xlsx | Стили/merged cells/форматы хрупки; JSON-контракт надёжнее. |
| Запуск через shell-строку | Пробелы/кавычки/инъекции; только массив аргументов. |
| Локальный HTTP-сервер между UI и Go | Лишний порт, безопасность, lifecycle; pipes проще. |
| Хранить ключи в keychain | CLI читает plaintext YAML; сломается совместимость. |
| Один общий процесс с UI | Go-бинарник уже есть; не переписывать расчёт. |

---

## 16. Если Go менять нельзя

Смотрите [04-cli-contract.md](04-cli-contract.md), Приложение B. Кратко:

- прогресс — только по сообщениям stderr (менее точно);
- ошибки — по тексту, без кодов;
- превью — только `calamine`, без точных групп/цветов;
- `-clusters` будет перезаписывать конфиг (side effect);
- отчёты придётся писать рядом с exe (или ставить exe в writable-папку);
- риск зависания на stdin при неверных ключах — обязателен `stdin=null`.

Это рабочий, но худший режим. Рекомендуется контракт v1.
