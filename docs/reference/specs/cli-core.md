# CLI 핵심 구현 명세 (Track 1)

Track 1 `pbdash` CLI 구현의 단일 기준 문서.

## 1) Intent

Track 1 범위에서 `pbdash`의 성공 경로(TUI / REPL / one-shot / script)를 한 번에 읽히게 구현하고, 실패를 일관된 오류 형식과 종료 코드(`0/1/2/3`)로 고정한다.

## 2) Primary Flow

### 2.1 런타임 1차 흐름 (Main)

1. `argv`를 파싱해 `RunConfig`를 만든다
2. 모드/플래그 충돌을 검증한다
3. 실행 모드(`tui|repl|one-shot|script|ui-reserved`)를 결정한다
4. 모드 실행기 1개만 호출한다
5. 결과를 `stdout/stderr` 및 종료 코드로 매핑해 종료한다

### 2.2 모드별 성공/실패 흐름

#### A. TUI (`pbdash`)
1. 전면 TUI를 시작한다
2. DB 목록부터 탐색 흐름을 연다
3. 필요 시 superuser, collection, records, record detail 화면으로 이동한다
4. records 화면에서 `Enter`로 record detail 화면 진입
5. record detail 화면에서 `Esc`/`Backspace`로 records 화면으로 복귀, `y`로 현재 레코드 JSON clipboard 복사

#### B. REPL (`pbdash -repl`)
1. REPL 루프 시작
2. 입력 한 줄을 `Command`로 파싱
3. dispatcher로 명령 실행 후 결과 출력
4. `exit`/EOF 전까지 반복

#### C. One-shot (`pbdash -c "<command>"`)
1. `-c` 텍스트를 단일 명령으로 파싱
2. dispatcher로 1회 실행
3. 결과 출력 후 종료

#### D. Script (`pbdash <script-file>`)
1. UTF-8 파일을 읽고 줄 단위로 순회
2. 빈 줄/`#` 주석 줄 건너뜀
3. 명령 실행 오류가 발생해도 다음 줄 실행 계속(continue-on-error)
4. 각 실패 줄마다 `Error: Script failed at line <N>: <message>` 즉시 출력
5. `exit`/`quit`를 만나면 그 시점에서 script 실행 중단
6. 종료 코드는 세션에서 마지막으로 발생한 오류 코드(`1/2/3`); 오류 없으면 `0`

#### E. UI 예약 플래그 (`pbdash -ui`) - Track 1
1. `-ui`를 예약 플래그로 인식
2. 실제 UI 실행 없이 즉시 실패 처리
3. `stderr`에 `Error: Web UI is under development.` 출력
4. 종료 코드 `2`로 종료

## 3) Boundaries

### 3.1 I/O Boundaries
- OS 인자 입력: `argv`, `stdin`
- 출력 채널: `stdout`(성공), `stderr`(오류)
- 파일 I/O: script 파일 읽기, `csv|markdown` 출력 파일 쓰기
- 네트워크 I/O: PocketBase GET 요청

### 3.2 Domain Boundaries
- 실행 모드 결정/충돌 규칙
- 명령 유효성 검증 규칙(필수 인자, 조합 제약)
- 오류 형식 규칙(`Error: ...`, `Hint: ...`)
- 종료 코드 매핑 규칙(`0/1/2/3`)
- Track 1 `-ui` 미지원 정책

### 3.3 Transform Boundaries
- `argv -> RunConfig`
- `line(string) -> Command`
- `CommandResult -> RenderedOutput`
- `error -> AppError -> ExitCode`

## 4) Single Composition Point

오케스트레이션은 `internal/app/run.go` 1곳에서만 수행한다.

- `cmd/pbdash/main.go`는 `app.Run(...)`만 호출한다
- 모드 분기/실행기 선택/종료 코드 결정은 `app.Run`이 단독 소유한다
- 실행기(Atoms) 간 직접 호출은 금지하고, 조합은 `app.Run`에서만 수행한다

## 5) Atoms (역할 고정 + I/O 계약)

| Atom | 입력 | 출력 | 책임 |
|---|---|---|---|
| `parseRunConfig` | `[]string` | `RunConfig, error` | 플래그/위치 인자 파싱 |
| `validateRunConfig` | `RunConfig` | `error` | 모드 충돌/필수 조합 검증 |
| `resolveMode` | `RunConfig` | `ExecMode` | `tui/repl/one-shot/script/ui-reserved` 결정 |
| `runTUI` | `context` | `error` | 기본 전면 TUI 실행 |
| `runOneShot` | `context, commandText` | `error` | 단일 명령 실행 |
| `runScript` | `context, path` | `error` | 파일 라인 실행 + continue-on-error + 마지막 오류 코드 반영 |
| `runREPL` | `context` | `error` | 인터랙티브 명령 루프 |
| `dispatchCommand` | `context, Command` | `CommandResult` | 서브커맨드 실행 진입점 |
| `renderSuccess` | `CommandResult` | `stdout text` | 성공 출력 포맷 생성 |
| `renderError` | `AppError` | `stderr text` | 오류/힌트 출력 포맷 생성 |
| `mapErrorToExitCode` | `error` | `int` | `0/1/2/3` 매핑 |

## 6) 핵심 데이터 계약

### RunConfig

```go
type RunConfig struct {
    UIEnabled   bool
    REPLEnabled bool
    CommandText string // -c
    ScriptPath  string // positional arg
    Stdout      io.Writer
    Stderr      io.Writer
    Stdin       io.Reader
}
```

규칙:
- `CommandText`와 `ScriptPath` 동시 존재 금지
- `UIEnabled`와 (`CommandText` 또는 `ScriptPath` 또는 `REPLEnabled`) 동시 존재 금지
- `REPLEnabled`와 (`CommandText` 또는 `ScriptPath`) 동시 존재 금지

### ExecMode

```go
type ExecMode string

const (
    ModeTUI        ExecMode = "tui"
    ModeREPL       ExecMode = "repl"
    ModeOneShot    ExecMode = "one-shot"
    ModeScript     ExecMode = "script"
    ModeUIReserved ExecMode = "ui-reserved"
)
```

### AppError

```go
type AppErrorKind string

const (
    ErrInvalidArgs AppErrorKind = "invalid_args" // exit 2
    ErrRuntime     AppErrorKind = "runtime"      // exit 1
    ErrExternal    AppErrorKind = "external"     // exit 3
)

type AppError struct {
    Kind    AppErrorKind
    Message string
    Hint    string // optional
}
```

## 7) 명령 계약 구현 상세

### 공통 규칙
- 모든 실행 경로(TUI / REPL / one-shot / script)는 같은 dispatcher를 공유한다
- PocketBase API는 GET만 허용한다
- 쓰기 동작 요청은 `ErrInvalidArgs`로 거절한다

### `db` / `superuser`
- `db add/list/remove`, `superuser add/list/remove` 지원
- 별칭 고유성 검증은 add 시점에서 수행
- 누락 인자/중복 별칭/형식 오류는 종료 코드 `2`

### `api` 조회
- 지원: `collections`, `collection`, `records`, `record`
- `records` 쿼리 옵션: `--page --per-page --sort --filter`
- 쿼리 값이 유효하지 않으면 종료 코드 `2`

### 출력 포맷
- 기본 `--format table`
- `table`: `stdout`에 ASCII 테이블 + 마지막 줄 `N rows`
- `csv|markdown`: `--out` 필수, 파일 저장 후 `stdout` 요약 1줄 출력
- 다건 조회 메타: `page`, `perPage`, `totalItems`, `totalPages`

## 8) 오류/종료 코드

- 오류 1행: `Error: <plain English message>`
- 오류 2행(선택): `Hint: <next action>`
- 종료 코드: `0`성공, `1`런타임, `2`인자/모드/미지원, `3`외부 의존 실패

## 9) 파일/패키지 배치

```
cmd/pbdash/main.go
internal/app/run.go, mode.go, exit_code.go
internal/cli/repl.go, script.go, dispatch.go, parse.go, complete.go
internal/output/table.go
internal/pocketbase/client.go, query.go
internal/config/db.go, superuser.go
```

읽기 순서 원칙: public entry → orchestrator → mode executors → command atoms → utility

## 설정 저장 및 조회의 일관성

- `internal/cli/command.go`가 명령과 옵션을 정의한다. 도움말과 자동완성이 이 목록을 공유한다.
  중복 옵션과 남은 인자를 거부하고 빈 따옴표를 보존한다. 잘못된 명령은 저장이나 HTTP 요청을 시작하지 않는다.
- `internal/config`에서 `config.lock` 공유·배타 잠금으로 설정을 읽거나 변경한다. 5초 안에 얻지 못하면 중단한다.
  저장 실패 시 원본을 복원한다. 미완료 표시 `config.pending`이 남은 홈은 열지 않는다.
  모든 프로세스를 종료하고 같은 시점의 설정과 키를 별도 홈에 복원한다. 백업이 없으면 새 홈에 다시 등록한다.
- 계정 목록과 자동완성은 키를 읽지 않는다. 인증에 필요한 계정만 복호화한다. 계정 파일을 바꿀 때는 기존 암호문 전체를 검증한다.
- `pocketbase.Client.Query`는 설정 잠금을 해제한 뒤 인증과 GET을 수행한다. 세션과 경로는 메모리에만 보관한다.
- CSV와 Markdown은 같은 디렉터리의 임시 파일에 쓴 뒤 교체한다. 설정 파일을 내보내기 경로로 쓸 수 없다.

### 설정 손상과 별칭 변경

등록과 조회, 파일 유효성 검사, 세션 캐시는 모두 Go의 `strings.EqualFold` 기준으로 별칭을 구분한다.
예를 들어 `I`와 `i`는 같은 별칭이고 `İ`는 별도 별칭이다. 파일에는 원래 입력한 표기를 유지한다.

- DB·계정 목록은 JSON 배열이어야 한다. 파일이 존재하지만 비어 있거나 중복 별칭이 있으면 복구 오류와 코드 1을 반환한다.
- DB 정보 없이 해당 별칭의 계정만 남은 경우 같은 별칭으로 등록하거나 이름을 변경할 수 없다. 신뢰할 수 있는 동일 시점의 설정 파일과 키를 함께 복원한다.
- 별칭 변경과 삭제 시 `config`가 계정과 저장 대상을 함께 갱신한다. 메모리의 세션은 파일 저장 성공 후 교체한다.
- 기존 문자열 명령에서 `--`로 시작하는 리터럴 값을 허용한다. 명령에 선언된 옵션과 이름이 같은 값은 `--name=value` 형태로 구분한다. 중복 실행 옵션은 코드 2로 거절한다.
