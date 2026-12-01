# 05. План реализации

**Версия:** 1.0 (черновик) · 10.11.2026
**Связанные документы:** [03-architecture.md](03-architecture.md) · [04-cli-contract.md](04-cli-contract.md) · [06-test-plan.md](06-test-plan.md)

---

## 1. Как читать план

Это порядок работ, а не жёсткий график. Фазы можно частично параллелить:

- **Go-контракт** (Фаза 1) и **каркас UI** (Фаза 2) делает один человек последовательно, если он один.
- **Фронтенд** (форма, настройки) можно начинать на фейковом sidecar, не дожидаясь Go.
- **Превью** можно начинать на `examples/run-result.example.json`.

Оценка для одного опытного разработчика: **15–25 рабочих дней** на MVP. Если опыта с Tauri нет — ближе к 25–30.

---

## 2. Фаза 0. Подготовка (0,5–1 день)

### 2.1. Проверить решения

Прочитайте [README §5 «Открытые вопросы»](README.md#5-открытые-вопросы-подтвердить-до-старта) и зафиксируйте ответы. Минимум:

- React (рекомендуется) или другой фреймворк;
- можно ли менять Go (рекомендуется да);
- установщик или portable;
- нужна ли история в MVP.

Без ответа на Q2 не начинайте Фазу 1: объём работ отличается в разы.

### 2.2. Установить инструменты (Windows)

| Инструмент | Версия | Проверка |
|:---|:---|:---|
| Go | 1.26+ (см. `go.mod`) | `go version` |
| Rust | stable, MSVC toolchain | `rustc -V`, `cargo -V` |
| Visual Studio Build Tools | C++ workload + Windows SDK | `cl.exe` через Developer Prompt |
| Node.js | 20 LTS+ | `node -v` |
| pnpm | 9+ | `pnpm -v` |
| Tauri CLI | 2.x | `pnpm tauri -V` (после install) |
| WebView2 | Windows 10/11 | `Get-AppxPackage *WebView2*` |

Установка Rust:

```powershell
winget install Rustlang.Rustup
rustup default stable-msvc
rustup target add x86_64-pc-windows-msvc
```

Visual Studio Build Tools:

```powershell
winget install Microsoft.VisualStudio.2022.BuildTools --override "--wait --passive --add Microsoft.VisualStudio.Workload.VCTools --includeRecommended"
```

Node/pnpm:

```powershell
winget install OpenJS.NodeJS.LTS
npm install -g pnpm
```

### 2.3. Проверить текущий Go-проект

```powershell
cd C:\Users\Katacan\GolandProjects\CLIForOZON
go test ./...
go build -o OzonPilot.exe ./cmd/app
.\OzonPilot.exe -file doc\example-offline.json -clusters "Москва"
```

Убедитесь, что отчёт создаётся в `reports\`. Это базовая линия: если она сломана, UI не виноват.

### 2.4. Создать ветку

```powershell
git checkout -b feature/desktop-ui
```

---

## 3. Фаза 1. Контракт Go (3–5 дней)

**Цель:** бинарник умеет `-events=json`, `-result-json`, `-reports-dir`, `-no-input`, `-no-save-config`, `-check-keys`, `-version`; тесты зелёные; старый CLI не сломан.

### 3.1. Порядок

1. **Рефакторинг `main` → `run`.**
   - Разбейте `main.go` на `main()` + `run(argv []string) int`.
   - Замените каждый `os.Exit(1)` на возврат ошибки.
   - Введите `runError{Code, Phase string; Err error}`.
   - Убедитесь, что `go test ./...` и offline-прогон не изменились.

2. **Pre-scan `-version` и `-no-save-config`.**
   - `-version` должен печатать и выходить **до** `config.LoadConfig` (иначе создастся конфиг).
   - `-no-save-config` должен выставлять `config.SetReadOnly(true)` **до** `LoadConfig` (иначе `initViper` создаст файл).
   - Простой помощник:
     ```go
     func hasFlag(args []string, name string) bool {
         for _, a := range args {
             if a == name || strings.HasPrefix(a, name+"=") { return true }
         }
         return false
     }
     ```

3. **Добавить флаги** (`flag.String`, `flag.Bool`).
4. **`internal/ui/events.go`** — NDJSON-emitter.
5. **`internal/printer/preview.go`** — `BuildPreview`, `rowValues`, `buildSummaryItems`.
6. **`-reports-dir`** — параметр в `ExportToExcel`.
7. **`-no-input`** — `ValidateKeys` без промптов.
8. **`-check-keys`** — ранний выход.
9. **`-result-json`** — запись успеха/ошибки.
10. **Тесты** из [04-cli-contract.md §11](04-cli-contract.md#11-контрактные-тесты-go).
11. **Сборка sidecar** в `desktop/src-tauri/binaries/`.

### 3.2. Эскиз `run`

```go
func main() {
    os.Exit(run(os.Args[1:]))
}

type runError struct {
    Code  string
    Phase string
    Err   error
}

func (e *runError) Error() string {
    if e.Err == nil { return e.Code }
    return e.Err.Error()
}

func run(argv []string) int {
    if hasFlag(argv, "-version") {
        fmt.Printf("ozonpilot %s contract=1\n", version)
        return 0
    }
    config.SetReadOnly(hasFlag(argv, "-no-save-config"))

    // 1. Загрузить конфиг для дефолтов (как сейчас).
    // 2. Разобрать флаги.
    // 3. Настроить slog.
    // 4. Создать emitter (если -events=json) и result writer.
    // 5. Выполнить сценарий.
    // 6. Записать result.json, завершить события.
}
```

Не пытайтесь сделать всё за один коммит. Лучше серия:

- commit 1: `main` → `run`, без новых флагов;
- commit 2: `-version`, `-no-save-config`, `-reports-dir`;
- commit 3: `-no-input`, `-check-keys`;
- commit 4: события;
- commit 5: `result.json` + preview.

### 3.3. `-reports-dir` без ломки тестов

```go
func ExportToExcel(
    rows []domain.ProductSupplyRow,
    selectedClusters []string,
    notes Notes,
    windowDays int,
    reportsDir string, // "" => exe dir/reports
) (string, error)
```

Обновите вызовы в тестах: передавайте `t.TempDir()`. Это заодно ускорит тесты и уберёт мусор в `reports/`.

### 3.4. `-no-save-config`

```go
// internal/config/config.go
var readOnly bool

func SetReadOnly(v bool) { readOnly = v }
func IsReadOnly() bool   { return readOnly }

func SaveConfig(cfg *AppConfig) error {
    if readOnly { return nil }
    // ...
}
```

В `initViper`:

```go
if !readOnly {
    if _, err := os.Stat(configFilePath); os.IsNotExist(err) {
        // SafeWriteConfigAs
    }
}
```

Проверьте все вызовы `SaveConfig`: auth, clusters, stock.

### 3.5. `-no-input`

```go
func ValidateKeys(ctx context.Context, cfg *AppConfig) error {
    if cfg.ClientID == "" || cfg.APIKey == "" {
        return ErrAuthMissing
    }
    // POST /v3/product/list limit 1
    // 200 -> nil
    // 401/403 -> ErrAuthInvalid
    // network -> ErrAuthNetwork
    // other -> fmt.Errorf(...)
}
```

`ValidateOrPromptKeys`:

```go
func ValidateOrPromptKeys(cfg *AppConfig) error {
    if noInput {
        return ValidateKeys(context.Background(), cfg)
    }
    // старый цикл с промптами
}
```

`noInput` — пакетная переменная или параметр; лучше параметр, но проще `SetNoInput(true)`.

Вопрос про таблицу наличия:

```go
if !noInput && (*askStockFlag || (!cfg.StockPrompted && cfg.StockURL == "" && stdinIsTerminal())) {
    // AskStockURL
}
```

### 3.6. События

```go
package ui

type Emitter struct {
    mu      sync.Mutex
    enc     *json.Encoder
    enabled bool
    started time.Time
}

func NewEmitter(w io.Writer, enabled bool) *Emitter {
    enc := json.NewEncoder(w)
    enc.SetEscapeHTML(false)
    return &Emitter{enc: enc, enabled: enabled, started: time.Now()}
}

func (e *Emitter) emit(v any) {
    if !e.enabled { return }
    e.mu.Lock()
    defer e.mu.Unlock()
    _ = e.enc.Encode(v)
}
```

Событие — структура с `json`-тегами; не `map[string]any`, чтобы поля не терялись.

### 3.7. `result.json`

- Соберите `resultDoc` один раз.
- `writeResult(path, doc)` — atomic write, `MkdirAll`.
- На ошибке — минимальный документ с `error`.
- Не включайте `rows`/`columns` на ошибке (null).

### 3.8. Preview

- `BuildPreview` в пакете `printer`.
- `rowValues` — общий helper.
- `buildSummaryItems` — общий для Excel и JSON.
- Тест «JSON columns == Excel row 2» обязателен.

### 3.9. Definition of Done Фазы 1

- [ ] `go test ./...` зелёный, включая новые тесты.
- [ ] `go vet ./...`, `gofmt -l .` чисто.
- [ ] Offline-прогон создаёт `.xlsx` и `result.json`, `rows` выровнены.
- [ ] Online-прогон с неверными ключами и `-no-input` завершается за < 15 с, без зависания.
- [ ] `-no-save-config` не меняет `config.yaml` (проверено тестом).
- [ ] `-reports-dir` пишет в указанную папку.
- [ ] `-check-keys` проверяет ключи и не создаёт отчёт.
- [ ] `-version` не создаёт конфиг.
- [ ] Sidecar собран в `desktop/src-tauri/binaries/ozonpilot-<triple>.exe`.
- [ ] Старый CLI без новых флагов работает как раньше.

---

## 4. Фаза 2. Каркас Tauri и настройки (3–5 дней)

**Цель:** приложение запускается, читает/пишет конфиг, показывает настройки, проверяет ключи. Расчёт ещё не обязателен.

### 4.1. Скаффолд

```powershell
cd C:\Users\Katacan\GolandProjects\CLIForOZON
mkdir desktop
cd desktop
pnpm create tauri-app@latest . --template react-ts --manager pnpm
pnpm install
```

Если генератор задаёт вопросы: имя — `ozonpilot-desktop`, identifier — `ru.ozonpilot.desktop`, frontend — React/TS, package manager — pnpm.

Добавить зависимости:

```powershell
pnpm add zustand @tanstack/react-virtual zod lucide-react @tauri-apps/plugin-dialog
pnpm add -D tailwindcss @tailwindcss/vite vitest @testing-library/react @testing-library/jest-dom jsdom eslint @typescript-eslint/parser @typescript-eslint/eslint-plugin
cd src-tauri
cargo add tauri-plugin-shell tauri-plugin-dialog tauri-plugin-opener tauri-plugin-single-instance
cargo add serde serde_json serde_yaml_ng tokio thiserror chrono dirs calamine tempfile tracing tracing-appender regex uuid
```

`package.json` scripts:

```json
{
  "scripts": {
    "dev": "vite",
    "build": "tsc -b && vite build",
    "test": "vitest run",
    "test:watch": "vitest",
    "lint": "eslint src --ext .ts,.tsx",
    "sidecar": "powershell -ExecutionPolicy Bypass -File scripts/build-sidecar.ps1",
    "build:app": "pnpm sidecar && pnpm build"
  }
}
```

> Версии крейтов проверьте на актуальность. `serde_yaml` не использовать.

Сразу добавьте `desktop/.gitignore`:

```gitignore
node_modules/
dist/
src-tauri/target/
src-tauri/binaries/*.exe
```

Не коммитьте sidecar и `target/`: они собираются в CI/локально.

### 4.2. Tailwind

`vite.config.ts`:

```ts
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  clearScreen: false,
  server: { port: 1420, strictPort: true },
});
```

`src/styles/globals.css`:

```css
@import "tailwindcss";

:root {
  --bg: #f6f7f9;
  --surface: #ffffff;
  --border: #e3e7ed;
  --text: #1b2430;
  --text-muted: #667085;
  --accent: #005bff;
}
```

### 4.3. Tauri config

- `identifier: "ru.ozonpilot.desktop"`.
- `externalBin: ["binaries/ozonpilot"]`.
- `bundle.targets: ["nsis"]`.
- `windows.nsis.installMode: "currentUser"`.
- `webviewInstallMode: { type: "embedBootstrapper" }`.
- CSP из [03-architecture.md](03-architecture.md#9-безопасность).

### 4.4. Paths

`src-tauri/src/config/paths.rs`:

```rust
pub fn config_dir() -> Result<PathBuf, UiError> {
    Ok(dirs::config_dir()
        .ok_or_else(|| UiError::new("CONFIG_READ", "не удалось определить %APPDATA%"))?
        .join("CLIForOZON"))
}

pub fn config_file() -> Result<PathBuf, UiError> {
    Ok(config_dir()?.join("config.yaml"))
}

pub fn reports_dir() -> Result<PathBuf, UiError> {
    let dir = dirs::data_local_dir()
        .ok_or_else(|| UiError::new("REPORT_DIR", "не удалось определить %LOCALAPPDATA%"))?
        .join("OzonPilot")
        .join("reports");
    std::fs::create_dir_all(&dir)?;
    Ok(dir)
}
```

Проверьте на Windows, что путь совпадает с Go.

### 4.5. Config store

- `read()`: если файла нет — дефолты; иначе `serde_yaml_ng::from_str::<Value>`.
- `merge()`: обновить известные ключи, сохранить `extra`.
- `write_atomic()`: temp + sync + persist; backup.
- `validate()`: строки, целые, кластеры.
- `SettingsView`/`SettingsInput`.

Тесты:

- пустой файл;
- нет файла;
- битый YAML;
- неизвестный ключ сохраняется;
- `api_key: None` не меняет ключ;
- `api_key: Some("")` очищает;
- backup создаётся.

### 4.6. Команды

- `get_settings`
- `save_settings`
- `validate_keys`
- `get_app_info` (P1)

`validate_keys`:

1. Прочитать конфиг.
2. Если ключей нет — `AUTH_MISSING`.
3. Запустить sidecar с `-check-keys -no-input -no-save-config -result-json <temp> -events=json`.
4. Дождаться exit (таймаут 20 с).
5. Прочитать `result.json`; `ok` → успех.
6. Если `-check-keys` ещё не реализован — fallback: прямой HTTP из Rust (см. [04-cli-contract.md §4.3](04-cli-contract.md#43-проверка-ключей)). Это только на время разработки; в релизе — только Go.

### 4.7. UI настроек

- Карточки «Доступ к Ozon», «Значения по умолчанию», «Файлы».
- Маска ключа, «Заменить», «Удалить».
- Валидация формы (Zod).
- Сохранение с тостом.
- Баннер при ошибке чтения/записи.

### 4.8. Definition of Done Фазы 2

- [ ] `pnpm tauri dev` открывает окно без консоли.
- [ ] Настройки читают реальный `%APPDATA%\CLIForOZON\config.yaml`.
- [ ] Сохранение без запуска расчёта работает; CLI видит новые ключи.
- [ ] Ключ не отображается целиком; маска и замена работают.
- [ ] Битый YAML не перезаписывается.
- [ ] Проверка ключей даёт понятный результат.
- [ ] Тесты config store зелёные.

---

## 5. Фаза 3. Запуск и прогресс (4–6 дней)

**Цель:** форма собирает команду, sidecar запускается, UI показывает этапы/лог, отмена и закрытие работают.

### 5.1. `build_args`

Чистая функция + snapshot-тесты:

```rust
pub fn build_args(input: &RunInput, reports_dir: &Path, result_json: &Path) -> Vec<String> {
    let mut a = vec![];
    a.push("-prodazhi".into());
    a.push(match input.window.kind {
        PeriodKind::Days => input.window.days.unwrap_or(1).to_string(),
        PeriodKind::Month => "mounth".into(),
        PeriodKind::Quarter => "quarter".into(),
    });
    a.push("-postavka".into());
    a.push(match input.target.kind {
        PeriodKind::Days => input.target.days.unwrap_or(1).to_string(),
        PeriodKind::Month => "mounth".into(),
        PeriodKind::Quarter => "quarter".into(),
    });
    a.push("-clusters".into());
    a.push(if input.clusters_all { "all".into() } else { input.clusters.join(",") });
    if let Some(p) = &input.placement_file {
        a.push("-placement-file".into());
        a.push(p.display().to_string());
    }
    if let Some(p) = &input.offline_file {
        a.push("-file".into());
        a.push(p.display().to_string());
    }
    a.push("-report-timeout".into());
    a.push(input.report_timeout_min.to_string());
    if input.debug { a.push("-debug".into()); }
    a.push("-reports-dir".into());
    a.push(reports_dir.display().to_string());
    a.push("-result-json".into());
    a.push(result_json.display().to_string());
    a.push("-events=json".into());
    a.push("-no-input".into());
    a.push("-no-save-config".into());
    a
}
```

Порядок фиксирован для тестов. Значения с пробелами — один элемент массива.

### 5.2. Процесс

- `spawn_sidecar` (см. [03-architecture.md](03-architecture.md#63-spawn)).
- Проверить отсутствие чёрного окна.
- Сохранить `CommandChild`/PID для отмены.
- Читать stdout/stderr в фоне.

### 5.3. Парсер событий

- NDJSON: `serde_json::from_str::<Event>(line)` **по строке**, а не по чанку; используйте `LineBuffer` из [03 §6.4](03-architecture.md#64-чтение-потоков).
- Неизвестные поля — игнорировать (`#[serde(default)]`).
- Битые строки — в лог как `warn`, не падать.
- stderr: regex `level=(INFO|WARN|ERROR|DEBUG) msg="..."`; если не распарсили — весь текст как `info`.
- Маппинг фаз по сообщениям — fallback (см. [04, B.3](04-cli-contract.md#b3-маппинг-фаз-по-stderr)).

### 5.4. Состояние

- `RunSnapshot` в `Mutex`.
- `run:state` на переходы.
- `run:log` на строки (батчить в UI).
- `run:finished` после разбора результата.
- Таймер: frontend считает от `startedAt`; Rust обновляет `elapsedMs` раз в секунду (или frontend сам).

### 5.5. UI

- Форма (сегменты, chips, file pickers).
- Валидация.
- Команда-превью.
- ProgressPanel (stepper, таймер, лог).
- ConfirmDialog отмены.
- ErrorPanel.
- ResultPanel (пока без превью).

### 5.6. Фейковый sidecar

До готовности Go:

`desktop/scripts/fake-sidecar.ps1`:

```powershell
param([Parameter(ValueFromRemainingArguments=$true)]$Rest)
$runDir = Split-Path -Parent ($Rest | Where-Object { $_ -like "*result.json" } | Select-Object -First 1)
# проще: найти -result-json в массиве
$resultPath = $null
for ($i = 0; $i -lt $Rest.Count - 1; $i++) {
    if ($Rest[$i] -eq "-result-json") { $resultPath = $Rest[$i + 1] }
}
function Emit($obj) { $obj | ConvertTo-Json -Compress; [Console]::Out.Flush() }
Emit @{ v = 1; ts = (Get-Date).ToString("o"); event = "run_started"; params = @{ mode = "offline" } }
Start-Sleep -Milliseconds 500
Emit @{ v = 1; ts = (Get-Date).ToString("o"); event = "phase"; phase = "auth"; message = "Проверка ключей Ozon" }
# ... этапы ...
Copy-Item "examples/run-result.example.json" $resultPath
Emit @{ v = 1; ts = (Get-Date).ToString("o"); event = "run_finished"; ok = $true; duration_ms = 5000 }
```

UI может запускать его вместо `ozonpilot.exe`: в **debug-сборке** `sidecar_path()` читает env `OZONPILOT_SIDECAR` и использует указанный путь. В release-сборке переменная игнорируется (или собирается без этой ветки). Не включайте фейк в релиз. Это же не нужно документировать пользователю.

### 5.7. Definition of Done Фазы 3

- [ ] Команда для 1/3/`all` кластеров совпадает с ожидаемой (snapshot-тест).
- [ ] Процесс запускается без консоли.
- [ ] Этапы меняются, лог идёт, таймер тикает.
- [ ] Отмена убивает процесс; в диспетчере задач пусто.
- [ ] Закрытие окна во время расчёта спрашивает и убивает.
- [ ] Ошибка 401/403 не вешает процесс.
- [ ] `Ctrl+Enter` запускает.
- [ ] UI отзывчив во время 5-минутного фейкового запуска.

---

## 6. Фаза 4. Результат и превью (3–5 дней)

**Цель:** после успеха есть сводка и таблица, структурно совпадающая с Excel.

### 6.1. Чтение результата

- `result.json` из temp.
- Проверка `contract`, `ok`.
- `report.path` существует и внутри `reports_dir`.
- Копирование в `<stem>.report.json`.
- `RunResult` DTO.

### 6.2. Превью JSON

- `load_report_preview`.
- Path safety.
- `columns`/`rows`/`info`/`summary`.
- `ReportTable` + `SummarySheet`.
- Sticky, virtualized.
- Палитра, статусы, деньги.
- Поиск/фильтр.

### 6.3. Fallback XLSX

- `calamine`.
- Forward-fill групп.
- Заголовки, значения.
- `info` из листа «Общая информация».
- Дисклеймер.

### 6.4. Результат

- StatCard.
- Кнопки Excel/папка/превью.
- Баннеры notes.
- «Новый запуск».

### 6.5. Definition of Done Фазы 4

- [ ] Сводка совпадает с `summary`.
- [ ] Таблица 400+ строк × 29 кластеров листается плавно.
- [ ] Шапка и первая колонка закреплены.
- [ ] Цвета кластеров/статусов совпадают с Excel.
- [ ] Поиск и фильтр работают.
- [ ] Старый отчёт без JSON открывается через fallback.
- [ ] Битый JSON/XLSX даёт ошибку, не падение.
- [ ] «Открыть в Excel» и «Показать в папке» работают.

---

## 7. Фаза 5. Упаковка, CI, релиз (2–4 дня)

### 7.1. Иконки и метаданные

```powershell
pnpm tauri icon path\to\icon.png
```

- `productName`: `OzonPilot Desktop`.
- `version`: синхронизировать с `package.json`/`Cargo.toml`.
- `identifier`: `ru.ozonpilot.desktop`.
- Copyright, publisher.

### 7.2. Сборка

```powershell
cd desktop
pnpm sidecar
pnpm tauri build
```

Проверить:

- `src-tauri/target/release/bundle/nsis/*.exe`;
- установка на чистую VM;
- sidecar рядом;
- конфиг/отчёты;
- отсутствие консоли;
- удаление.

### 7.3. CI

См. [03-architecture.md §10.5](03-architecture.md#105-ci). Добавить:

- Windows job;
- кэш pnpm/cargo;
- `go test ./...`;
- `cargo test`;
- `pnpm test`;
- `pnpm tauri build`;
- artifact.

### 7.4. Подпись (опционально)

- Без подписи SmartScreen покажет предупреждение. Для внутреннего использования — допустимо; для распространения — купить/использовать сертификат.
- Если подписи нет, в инструкции для пользователя написать, как обойти SmartScreen.

### 7.5. Definition of Done Фазы 5

- [ ] Установщик ставится без администратора.
- [ ] Приложение запускается из меню «Пуск».
- [ ] Sidecar найден в установленной версии.
- [ ] Отчёты пишутся в `%LOCALAPPDATA%`.
- [ ] Конфиг читается из `%APPDATA%`.
- [ ] Удаление не оставляет процессов/мусора (кроме пользовательских отчётов — по желанию).
- [ ] CI собирает артефакт.

---

## 8. Фаза 6. QA и передача (2–3 дня)

- Пройти [06-test-plan.md](06-test-plan.md) полностью.
- Проверить на чистой Windows 11 VM.
- Проверить на Windows 10 (если поддерживается).
- Проверить пути с кириллицей/пробелами.
- Проверить 400+ строк, 29 кластеров.
- Проверить неверные ключи, нет сети, битый конфиг.
- Собрать диагностику.
- Обновить README/CHANGELOG.
- Записать известные ограничения.

---

## 9. Оценка по фазам

| Фаза | Дни | Кто |
|:---|:---:|:---|
| 0. Подготовка | 0,5–1 | Все |
| 1. Go-контракт | 3–5 | Go-разработчик |
| 2. Каркас + настройки | 3–5 | Rust/фронтенд |
| 3. Запуск + прогресс | 4–6 | Rust/фронтенд |
| 4. Результат + превью | 3–5 | Фронтенд/Rust |
| 5. Упаковка + CI | 2–4 | Все |
| 6. QA + передача | 2–3 | QA/все |
| **Итого** | **17,5–29** | |

Если один человек делает всё — ближе к верхней границе. Если Go-контракт уже готов — минус 3–5 дней.

---

## 10. Риски и что делать

| Риск | Вероятность | Влияние | Мера |
|:---|:---:|:---:|:---|
| Sidecar не находится в установленной версии | Средняя | Высокое | Тест на чистой VM; `externalBin` + target triple; лог пути |
| Чёрное окно консоли | Средняя | Среднее | `CREATE_NO_WINDOW`; проверка на VM |
| Рефакторинг `main` ломает CLI | Средняя | Высокое | Серия мелких коммитов; старые тесты; offline-прогон |
| JSON-колонки разъезжаются с Excel | Средняя | Высокое | `rowValues` + golden-тест «columns == row 2» |
| Большой отчёт тормозит превью | Средняя | Среднее | Виртуализация, лимиты, профилирование |
| Конфиг перезаписан CLI во время работы UI | Низкая | Среднее | `-no-save-config`, mtime-check, backup |
| 401/403 вешает процесс | Средняя | Высокое | `-no-input`, stdin=null, тест |
| WebView2 отсутствует | Низкая | Высокое | `embedBootstrapper` |
| SmartScreen | Высокая | Низкое | Инструкция; подпись по возможности |
| Ozon меняет API/формат | Средняя | Среднее | Не дублировать логику; ошибки Go показывать как есть |
| Кириллица в путях ломает аргументы | Низкая | Высокое | Массив аргументов, UTF-8, тест |
| Пользователь закрывает окно во время run | Средняя | Среднее | `CloseRequested` + kill |
| Случайная утечка ключа в лог | Низкая | Высокое | Redaction, code review, тест поиска |

---

## 11. Чек-лист передачи

- [ ] Все документы этого пакета обновлены под фактические решения.
- [ ] `contract` версии совпадает у Go и UI.
- [ ] Есть `README` для разработчика в `desktop/` с командами запуска.
- [ ] Есть `fake-sidecar` и пример `result.json` для UI-разработки.
- [ ] Есть установщик и portable-архив (если нужен).
- [ ] Есть инструкция пользователю: установка, первый запуск, ключи, где отчёт.
- [ ] Есть known issues: неподписанный exe, ограничения превью, лимиты Ozon.
- [ ] Есть контакт для поддержки и шаблон диагностики.
- [ ] CI зелёный; артефакт скачивается.
- [ ] Пройдена ручная матрица на чистой VM.
- [ ] В репозитории нет `binaries/*.exe` и секретов (`.gitignore`).

---

## 12. Быстрый старт: команды одной строкой

```powershell
# 1. Go-контракт
cd C:\Users\Katacan\GolandProjects\CLIForOZON
go test ./...

# 2. Sidecar
cd desktop
pnpm sidecar

# 3. Dev
pnpm tauri dev

# 4. Тесты
pnpm test
cd src-tauri; cargo test

# 5. Релиз
cd ..
pnpm tauri build
```

Если что-то не запускается — сначала проверьте `rustc -V`, `node -v`, `go version`, `pnpm -v`, затем `pnpm sidecar` и путь к бинарнику.
