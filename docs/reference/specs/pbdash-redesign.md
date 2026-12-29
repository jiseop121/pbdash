# pbdash 전면 개편 설계안

**검토용 초안** · 기준 코드 [`503dcaf`](https://github.com/jiseop121/pbdash/commit/503dcaf46a9e0e4c8cd1e4fa303e58a416d0804c)

첫 연결은 한 명령으로 등록한다. 이후 사람과 에이전트는 같은 명령으로 PocketBase를 조회한다.
에이전트는 터미널 없이 명령 목록을 알아내고, 필요한 필드만 읽고, 실패 원인을 구분할 수 있어야 한다.

이 문서의 새 문법과 성능 목표는 **구현 제안**이다. 현재 사용법은 [CLI 핵심 명세](cli-core.md)와 기존 테스트를 따른다.
서버에서는 비밀번호 인증을 위한 POST와 컬렉션·레코드 조회 GET만 허용한다. 설정 변경은 로컬에만 적용한다.
**TUI 수정은 후순위**다. 1차 범위는 CLI와 공통 로직이며 화면, 키 조작, TUI 파일 재배치는 뒤로 미룬다.
[웹 UI](ui-mode.md), 원격 데이터 변경, AI 모델 연동, 상주 서버는 범위에서 제외한다.

## 1. 개편 후 사용 흐름

### 처음 연결하는 사람

```sh
pbdash setup --db local --url http://127.0.0.1:8090 --email root@example.com --default
pbdash api collections
pbdash api records --collection posts --fields id,title --per-page 10
```

첫 명령에서 비밀번호를 화면에 표시하지 않고 한 번 입력한다. 계정 별칭은 기본 `root`이며 `--superuser`로 바꿀 수 있다.
`--default`를 지정하면 다음 프로세스에서도 이 DB와 계정을 쓴다. 생략하면 기존 기본값을 유지한다.
설정 완료는 로컬 저장 성공을 뜻한다. 연결과 권한은 첫 조회에서 확인하므로 오프라인에서도 설정할 수 있다.

### CI와 AI 에이전트

```sh
pbdash --json help
pbdash --json setup --db ci --url https://pb.example.com --email bot@example.com \
  --password-stdin < "$PB_PASSWORD_FILE"
pbdash --json api records --db ci --superuser root --collection posts \
  --fields id,title --filter "status = 'open'" --sort=-created --page 1 --per-page 10
```

`PB_PASSWORD_FILE`은 호출자가 준비한 비밀 파일의 경로다. pbdash가 새 환경변수를 요구하지 않는다.
각 작업은 별도 `PBDASH_HOME`을 쓸 수 있다. 자동화에서는 대상 별칭을 명시해 다른 작업의 기본값에 영향받지 않게 한다.

| 요구사항 | 1차 완료 기준 |
|---|---|
| 간단한 설정 | 빈 설정에서 `setup --default` 한 번 후 별칭 없는 첫 조회가 성공한다. 기존 설정은 변환 없이 읽는다. |
| 성능 | 같은 세션의 반복 인증, 불필요한 복호화와 재조회 횟수가 6절 예산을 만족한다. |
| PocketBase 신·구 호환 | 5절의 고정 버전별로 같은 테스트 데이터에 대해 네 가지 조회가 통과한다. |
| 구조 단순화 | 명령·옵션 정의, 대상 선택, 인증 재시도, 출력 검증에 각각 하나의 구현만 둔다. |
| CLI 100% 호환 | 기존 계약 테스트 전부와 3절의 작업별 비대화형 성공·실패 테스트 전부가 통과한다. |
| 폴더와 이름 | 4절의 책임별 이동을 마치고 새 명령 추가 시 도움말·자동완성용 목록을 별도로 수정하지 않는다. |

## 2. 설정과 대상 선택

현재 CLI에서 새 연결을 기본값으로 쓰려면 `db add` → `superuser add` → 같은 REPL 또는 스크립트에서 `context use` → `context save`가 필요하다.
`setup`은 이 로컬 작업을 한 번에 검증하고 저장한다. 기존 명령을 문자열로 조합하거나 자신을 다시 실행하지 않는다.

| 입력 또는 상태 | 처리 |
|---|---|
| 새 DB | DB 별칭, HTTP(S) URL, 이메일, 비밀번호를 검증한 뒤 DB와 계정을 함께 저장한다. |
| 같은 DB 별칭과 URL, 새 계정 별칭 | DB를 재사용하고 해당 계정만 추가한다. 별칭 비교는 기존처럼 대소문자를 구분하지 않는다. |
| 같은 DB 별칭에 다른 URL 또는 같은 DB에 이미 있는 계정 별칭 | 덮어쓰지 않고 종료 코드 2를 반환한다. 변경은 명시적 `update`를 쓴다. |
| 기본값 변경 | `setup --default` 또는 `context save --db local --superuser root`로 저장한다. 인자 없는 기존 `context save`는 세션 선택을 저장한다. |
| 대상 생략 | DB는 명시 옵션 → 세션 → 저장값 순으로 찾는다. 계정도 같은 순서로 찾되 결정된 DB에 속한 값만 허용한다. 부족하면 코드 2로 종료한다. |

### URL과 계정 보호

- `setup`, 직접 인자를 받는 `db add`, 새 `db update`는 URL의 사용자 정보·쿼리·프래그먼트를 거절한다.
  기존 `-c`·REPL·스크립트의 `db add`와 저장된 URL의 조회는 종전 규칙을 유지한다.
  새 출력과 오류에서는 기존 URL의 사용자 정보·쿼리·프래그먼트를 제거한다. 경로 접두사는 보존한다.
- 같은 서버인지는 스킴·호스트의 대소문자와 경로 끝의 `/`만 정규화해 비교한다. 포트와 경로가 다르면 다른 대상이다.
  연결된 계정이 있는 DB의 URL을 바꾸는 새 `db update`는 `--reuse-credentials`를 명시해야 허용한다.
  생략 시 저장이나 네트워크 접근 없이 코드 2로 종료한다. 새 서버에서 다른 계정을 쓸 때는 다른 DB 별칭으로 등록한다.
  별칭만 바꾸는 경우에는 이 옵션이 필요 없다. 기존 TUI 편집 흐름은 이번 범위에서 유지한다.
- 비밀번호가 필요한 새 명령은 일반 TTY에서만 숨김 입력을 제공한다. `--json` 또는 비TTY에서는 `--password-stdin`이 없으면 즉시 실패한다.
  표준 입력은 한 줄을 읽어 줄 끝만 제거한다. 빈 입력, 비밀번호 옵션 중복, REPL·스크립트에서의 stdin 공유는 코드 2다.
  기존 `superuser add --password`는 유지한다. 새 예제와 자동화는 비밀번호를 인자에 담지 않는다.

### 저장과 복원

- 저장 위치는 `PBDASH_HOME` → `~/.pbdash` → 홈 탐색 실패 시 `.pbdash` 순이다.
  `dbs.json`, `superusers.json`, `context.json`, `superusers.key`의 형식과 `PBDASH_SUPERUSER_KEY_B64` 우선순위를 유지한다.
  기존 평문 항목은 다음 정상 계정 저장 시 암호화한다.
- 계정 파일을 변경할 때는 삭제를 포함해 기존 암호문 전체가 현재 키로 열리는지 먼저 확인한다. 유효한 길이의 잘못된 키도 검출해야 한다.
  하나라도 실패하면 코드 1로 중단하고 키와 원본 파일을 보존한다. 새 키는 암호문과 기존 키가 모두 없을 때만 생성한다.
  이 검증은 계정 목록 조회와 자동완성에는 필요 없다. 목록이 표시돼도 인증 정보가 유효하다는 뜻은 아니다.
- 설정 변경은 한 번 읽은 상태에서 참조와 중복을 검증한 뒤 변경된 파일만 같은 디렉터리의 임시 파일로 준비해 교체한다.
  디렉터리는 `0700`, 새 설정·키 파일은 `0600`으로 만든다. 저장 도중 오류가 나면 이미 교체한 파일을 복원하고 새로 만든 파일은 제거한다.
  세션 변경은 저장 성공 뒤에 반영한다. 복원도 실패하면 코드 1과 복구가 필요한 파일명만 알린다.
  파일별 교체로는 프로세스 강제 종료 시 전체 롤백을 보장할 수 없다. 같은 홈에 대한 동시 쓰기 지원은 1차 범위에서 제외한다.

## 3. CLI 호환과 자동화 계약

### 기존 실행 경로를 보존한다

| 기존 호출 | 유지할 동작 |
|---|---|
| `pbdash`, `-ui` | 기본 TUI, 비TTY 기본 실행은 코드 2. 예약된 `-ui`도 기존 오류와 코드 2를 유지한다. |
| `-c "<명령>"`, `-repl`, `<script-file>` | 기존 인용·이스케이프, 선택적 `pbdash` 접두사, 모드 충돌 검사, 스크립트의 UTF-8·주석·줄 번호를 보존한다. |
| REPL·스크립트 | 오류 후 계속 실행하고 마지막 오류 코드를 반환한다. `exit`·`quit`에서 중단한다. |
| 기존 `api records` | `--view auto`는 TTY와 table 조합에서 TUI를 연다. `--view table`과 `--view tui`의 조건도 유지한다. |
| 기존 출력 | table의 열 순서·행 수·페이지 정보, CSV·Markdown의 `--out` 필수 규칙과 저장 요약, `Error:`·`Hint:` 및 코드 0/1/2/3을 유지한다. |
| 도움말·버전 | `help`, `-h`, `--help`, `version`, `--version`과 손상된 저장 컨텍스트의 시작 경고 동작을 유지한다. 도움말에 새 명령을 추가할 수 있다. |

### 직접 인자와 명령 목록

새 진입점은 `pbdash [--json] <명령> [옵션...]`이다. 셸이 준 인자 배열을 그대로 사용한다.
`-c`, REPL, 스크립트만 기존 문자열 파서를 거친다. 두 경로 모두 동일한 옵션 정의와 실행 함수를 사용한다.

- 첫 인자가 `--json`이면 이후 인자를 직접 명령으로만 해석한다. 명령이 없거나 알 수 없으면 코드 2로 종료한다.
  그 밖에는 기존 모드와 단독 도움말·버전 별칭을 우선 인식한다. 단일 위치 인자는 계속 스크립트 경로다.
  예를 들어 `pbdash api`는 이름이 `api`인 스크립트이고 `pbdash api collections`는 직접 명령이다.
  첫 인자가 알려진 명령이고 뒤에 인자가 있을 때만 직접 실행한다. 하위 옵션을 최상위 플래그로 재해석하지 않는다.
- 직접 실행에서 `--view auto`의 기본 결과는 TTY에서도 표다. `--json`은 첫 인자에서만 인식한다.
  `--json`과 `-c`, 스크립트, REPL, `-ui`, `--view tui`의 조합은 JSON 오류와 코드 2를 반환한다.
  `--json`은 stdout과 stderr의 형식을 결정한다. `--format`을 생략하면 조회 결과를 JSON으로 반환하고,
  명시한 `--format table`은 충돌로 처리한다. CSV·Markdown은 `--out`에 저장하고 요약만 JSON으로 반환한다.
- `--json help`에서 명령 경로, 옵션 이름·타입·필수 조건·기본값·허용값·상호 배제, 결과 종류와 로컬 변경 여부를 제공한다.
  에이전트가 도움말 문장을 파싱하지 않고 명령을 선택할 수 있어야 한다.

| 작업 | 비대화형 명령 | 보완할 부분 |
|---|---|---|
| DB 관리 | `db add/list/remove`, `db update --alias dev --new-alias qa` | 이름과 `--url` 중 변경할 값만 받는다. URL 변경은 2절의 계정 보호 규칙을 따른다. |
| 계정 관리 | `superuser add/list/remove`, `superuser update --db qa --alias root --new-alias ops --email <email> --password-stdin` | 생략한 값은 유지한다. add에도 stdin 입력을 제공한다. |
| 기본 대상 | `context show/save/unsave`, `setup` | `context use/clear`는 프로세스 안에서만 유효하다. 여러 명령은 기존 스크립트나 REPL로 묶는다. |
| 컬렉션 탐색 | `api collections`, `api collection --name posts` | 목록에 `--page`, `--per-page`를 허용한다. |
| 레코드 탐색 | `api records --collection posts`, `api record --collection posts --id <id>` | 목록의 페이징·정렬·필터 유지, 목록과 단건에 `--fields id,title` 추가. |
| 상세 복사·내보내기 | JSON의 `data`에서 레코드 추출, 기존 `--format csv\|markdown --out <path>` | 클립보드 없이 원본 타입을 사용한다. 파일 저장 시 JSON에는 요약을 반환한다. |

이 표의 모든 데이터 작업이 TTY 없이 가능해야 한다. 화면 이동, 포커스, 클립보드 제어 자체는 호환율 산정에서 제외한다.
별칭 변경 시 연결된 계정·세션·저장 대상도 함께 수정하고 삭제 시 참조를 정리한다. `update`에서 변경값이 하나도 없으면 코드 2다.

### JSON 입출력

한 프로세스에서 명령 하나를 실행한다. 성공 시 stdout에 JSON 객체 하나와 개행을 쓰고 stderr는 비운다.
실패 시 stdout은 비우고 stderr에 오류 객체 하나와 개행을 쓴다. 파싱 실패에도 같은 규칙을 적용한다.
프롬프트, ANSI 제어 문자, 표, 디버그 로그를 섞지 않는다.

```json
{"schemaVersion":1,"ok":true,"data":[{"id":"p1","title":"Hello"}],"meta":{"page":1,"perPage":10,"totalItems":1,"totalPages":1}}
```

```json
{"schemaVersion":1,"ok":false,"error":{"kind":"invalid_args","code":"missing_target","message":"Select a database and account.","hint":"Pass --db and --superuser.","retryable":false}}
```

- 목록은 배열이며 빈 목록은 `[]`다. 단건·버전·도움말은 객체, 로컬 변경은 별칭과 수행 결과, 파일 저장은 경로·형식·행 수를 반환한다.
  페이지 정보가 없으면 `meta`는 `null`이다. 숫자·불리언·중첩 객체·null과 행 순서를 보존한다. 큰 정수는 부동소수점으로 반올림하지 않는다.
- `schemaVersion`은 출력 계약의 버전이다. 같은 버전에서는 선택 필드만 추가한다.
  성공 코드 0, `runtime` 1(파일·키), `invalid_args` 2(입력·대상), `external` 3(인증·네트워크·서버)을 사용한다.
  분기는 안정적인 `error.code`로 한다. 예를 들어 `auth_failed`, `forbidden`, `not_found`는 재시도하지 않고
  `rate_limited`, `timeout`, `server_unavailable`은 `retryable: true`로 호출자에게 알린다. 내부 재시도는 5절의 인증 처리로 제한한다.
- JSON 모드에서 시작 경고는 성공 객체의 `warnings`에 담는다. 손상된 기본값에 의존해야 하는 조회는 코드 1로 중단한다.
  명시한 대상이 완전하면 독립적으로 실행한다. 설정 비밀번호·암호문·키·인증 토큰·원본 요청 본문은 결과나 진단에 포함하지 않는다.
  조회한 레코드 자체에는 민감한 필드가 있을 수 있어 자동화 예제는 `--fields`로 범위를 좁힌다.

## 4. 실행 흐름과 패키지 경계

현재 [Dispatcher](../../../internal/cli/dispatch.go)는 입력 처리, 설정 저장소, 대상 선택, 토큰, 화면 실행과 출력을 함께 관리한다.
[API 명령](../../../internal/cli/dispatch_api_commands.go)의 옵션과 [자동완성](../../../internal/cli/dispatch_completion.go), 도움말도 따로 관리한다.
예를 들어 레코드 조회에 새 플래그를 추가하면 세 곳의 정의가 달라질 수 있다.

| 접근 | 장점 | 비용과 판단 |
|---|---|---|
| 현재 Dispatcher에 직접 명령과 JSON을 추가 | 첫 변경이 작다. | 명령별로 출력과 상태 처리가 반복되고 TUI를 분리하기 어렵다. |
| **공통 실행 함수를 먼저 분리하고 명령 단위로 전환** | 기존 파서와 저장 파일을 유지하면서 조회 하나씩 비교하고 되돌릴 수 있다. | 전환 중 기존 TUI에서 공통 함수를 부르는 얇은 위임 코드가 필요하다. 이 안을 제안한다. |
| 새 실행 파일과 설정 형식을 병행 개발 | 기존 내부 구조에 구애받지 않는다. | 두 CLI와 데이터 이전 경로를 동시에 유지해야 한다. 호환성 검증 범위가 커진다. |

### 레코드 한 페이지를 읽는 경로

```text
app.Run
  ├─ 직접 인자 ───────────────────┐
  ├─ -c / REPL / script → 토큰화 ─┴─ cli → 옵션 검증 → session.Records → 결과 출력
  └─ 기존 TUI → 화면 이벤트 ─────────────────────────→ session.Records → 화면 표시

session.Records → 대상 선택 → storage에서 설정 조회 → pocketbase에서 인증·GET → 행과 페이지 정보
```

`app.Run`만 실행 모드와 종료 코드를 결정한다. CLI는 명령별로 타입이 있는 옵션을 만들고, 공통 함수는 출력 없이 값과 오류를 반환한다.
예컨대 `Records(ctx, target, query)`는 `QueryResult, error`를 돌려준다. TUI는 문자열 명령을 만들지 않는다.
실행 함수는 TTY 여부나 출력 형식을 모르며, HTTP나 파일 오류는 한 번만 사용자 오류로 변환한다.

### 목표 디렉터리와 이전 단위

```text
cmd/pbdash/main.go           진입점 유지
internal/
  app/                       run.go, mode.go, exit_code.go
  cli/                       command.go, parse.go, api.go, config.go, output.go, json.go
                             repl.go, complete.go, script.go
  session/                   target.go, config.go, query.go
  storage/                   db.go, superuser.go, context.go, json_file.go, key.go
  pocketbase/                client.go, auth.go, query.go, response.go
  apperr/                    errors.go
  tui/                       navigator.go, modals.go, render.go  (후속)
```

| 현재 위치 | 이동 후 책임 |
|---|---|
| `app/config.go`, `cli/command_parser.go` | `app/mode.go`는 실행 경로, `cli/parse.go`는 문자열 토큰화만 다룬다. |
| `cli/dispatch*.go`의 명령 정의 | `cli/command.go`의 작은 고정 목록에서 옵션 등록, help, 자동완성을 파생한다. 검증과 호출은 `cli/api.go`, `cli/config.go`의 일반 Go 함수로 둔다. |
| `resolveAliases`, `resolveSession`, 설정 연쇄 갱신 | `session`은 세션·저장 대상 선택, 설정 변경 조율, 네 가지 조회를 맡는다. `storage`는 파일 접근·키·일괄 복원을 맡는다. |
| `cli/token.go`, `getJSONWithAuth`, `RecordsQueryState.QueryParams` | `pocketbase`가 인증·만료·재시도, 경로와 쿼리 인코딩, 응답 해석을 소유한다. 화면 선택 상태는 호출 측에 남긴다. |
| `pocketbase.ValidateFormat`, `CollectColumns`, `cli/formatters.go` | 포맷 검증과 열 순서는 출력 측으로 이동한다. JSON은 표 변환을 거치지 않는다. |
| `cli/records_tui*.go` | 1차에는 기존 위치와 테스트를 유지한다. 후속 단계에서 화면과 테스트를 함께 `tui/`로 옮긴다. |

의존 방향은 `app → cli → session → storage, pocketbase`다. 후속 TUI도 `session`을 호출한다.
저장소와 PocketBase는 서로를 import하지 않는다. 별칭 쌍은 `Target`, 레코드 조회 조건은 `RecordsQuery`, 실제 계정 정보는 저장소 경계에서 구분한다.
이름은 `pocketbase.Client`, `storage.DB`처럼 패키지 이름으로 역할이 드러나게 짓고,
`int_conv.go`처럼 표준 함수 하나를 감싼 파일은 호출부로 합친다. 새 프레임워크, 범용 저장소 인터페이스, 플러그인 계층은 도입하지 않는다.

## 5. PocketBase 신·구 호환

[PocketBase v0.23.0](https://github.com/pocketbase/pocketbase/releases/tag/v0.23.0)에서 관리자 API가 없어지고
관리자가 [`_superusers` 인증 컬렉션](https://pocketbase.io/docs/authentication/)으로 이동했다.
사용자는 두 계열 모두 `--superuser` 별칭을 사용한다. 서버 버전 입력이나 별도의 버전 확인 요청은 필요 없다.

| 테스트 대상 | 비밀번호 인증 POST 경로 | 검증 목적 |
|---|---|---|
| [v0.22.27](https://github.com/pocketbase/pocketbase/blob/v0.22.27/apis/admin.go) | `/api/admins/auth-with-password` | 구형 관리자 인증과 조회 |
| v0.23.0 | `/api/collections/_superusers/auth-with-password` | 변경 경계에서 신형 인증과 조회 |
| v0.36.6 | 같은 신형 경로 | [현재 Makefile](../../../Makefile)의 기본 E2E 대상 회귀 |
| 검증 시점 최신 안정판 | 같은 계약으로 우선 검증 | 실행한 정확한 태그와 결과를 기록한 뒤 지원 목록 갱신 |

위 버전은 검증 후보이며 모든 중간 버전의 호환을 의미하지 않는다. **실제 서버 테스트를 통과한 태그만 지원 확인으로 표시한다.**

1. 현재 [클라이언트](../../../internal/pocketbase/client.go)는 인증 오류로 분류되지 않은 실패나 빈 토큰에도 다음 경로를 시도한다.
   개편 후에는 신형 경로를 먼저 호출하고, **인증 경로에서 404가 반환된 경우에만** 같은 서버의 구형 경로로 한 번 전환한다.
   400·401·403·429·5xx, 타임아웃, 취소, 잘못된 본문과 빈 토큰은 즉시 실패한다. 인증 이외의 404는 경로 전환 사유가 아니다.
2. 성공한 경로는 경로 접두사를 포함한 서버 URL별로 해당 프로세스에서만 기억한다.
   기억한 경로가 404면 이를 지우고 반대 경로를 한 번 시도한다. 같은 인증 시도에서 각 경로는 최대 한 번 호출한다.
3. 조회 GET이 401이면 해당 토큰만 폐기하고 재인증 후 같은 GET을 한 번만 반복한다. 다시 실패하면 코드 3이다.
   권한 부족과 인증 실패를 구분하고, 취소된 요청은 재시도하지 않는다. 비밀번호와 토큰은 다른 서버로 리디렉션하지 않는다.
4. [컬렉션](https://pocketbase.io/docs/api-collections/)과 [레코드](https://pocketbase.io/docs/api-records/)의
   목록·단건 경로를 한 곳에서 생성한다. base URL의 `/pb` 같은 접두사를 유지하고 동적 경로 조각을 한 번만 이스케이프한다.
   목록은 `items`, `records`, 최상위 배열을 읽는다. 단건은 객체로 유지하며 사용자 필드 이름을 목록 키로 해석하지 않는다.
5. 컬렉션 필드 목록을 해석할 때는 `fields`를 우선하고 없으면 [구형 `schema`](https://github.com/pocketbase/pocketbase/blob/v0.22.27/models/collection.go)를 읽는다.
   출력에서는 원본 필드와 알 수 없는 키를 보존한다. 레코드 `--fields`는 쉼표로 구분한 최상위 이름을 순서대로 중복 제거해 서버에 전달한다.
   서버가 선택을 무시해도 요청하지 않은 열은 출력에서 제외한다. 오류가 나면 전체 데이터로 재조회하지 않는다.

현재 [실서버 테스트](../../../e2e/real_pocketbase_test.go)는 `_superusers` 자체를 조회하므로 구형 서버 검증에는 쓸 수 없다.
버전별 임시 서버에 같은 일반 컬렉션 `posts`와 고정 레코드를 테스트 준비 단계에서 넣는다.
준비는 테스트 도구에서만 수행한다. pbdash로는 인증 후 네 가지 조회, 빈 목록, 필터·정렬·페이지·필드 선택, CSV와 Markdown을 검증한다.
부정 경로와 요청 횟수는 `httptest`로 고정한다. SDK의 [현재 사용 범위](../dependencies/pocketbase-client.md)를 유지하면서
프록시 환경의 기존 15초 타임아웃과 keep-alive 비활성화 설정도 검증한다.

## 6. 성능과 중복 제거

기준은 같은 프로세스에서 같은 DB·계정으로 조회하는 경우다. 새 프로세스에서 다시 인증하는 비용은 따로 측정한다.
실시간 데이터가 오래 남지 않도록 완료된 GET 결과를 캐시하지 않는다. 서버가 반환한 레코드는 중복처럼 보이더라도 제거하지 않는다.

| 관찰한 비용 | 변경과 목표 | 확인 방법 |
|---|---|---|
| 같은 대상의 토큰은 이미 재사용한다. | 신형 서버에서 정상 조회 10회는 인증 POST 1회, GET 10회다. 구형은 최초 404를 포함해 POST 2회, GET 10회다. | 가짜 서버에서 메서드·경로·횟수와 대상별로 전달된 토큰을 검증한다. |
| [계정 저장소](../../../internal/storage/superuser_store.go)의 `readAll`이 모든 비밀번호를 복호화한다. | 목록과 자동완성은 복호화 0회, 로그인은 선택 계정만 1회, 유효한 토큰 재사용 시 0회다. | 계정 1·100·1,000개에서 키 접근과 복호화 호출을 센다. |
| 계정 추가 시 `Add`와 `writeAll` 양쪽에서 암호화하고 저장 후 다시 읽는다. | 기존 암호문은 재사용한다. 새 비밀번호는 한 번만 암호화하고 저장된 값을 반환해 재조회하지 않는다. | 기존 평문 이전을 별도 사례로 두고 정상 추가 시 암호화 1회, 저장 후 읽기 0회를 확인한다. |
| 조회마다 SDK 클라이언트를 만들고 같은 HTTP 클라이언트를 넘긴다. | 전송 설정은 재사용하고 인증 상태는 대상별로 격리한다. 요청 수에 따라 HTTP 전송 계층이 누적되지 않게 한다. | 두 DB를 번갈아 조회하고 재인증 후 실제 요청 헤더와 할당량을 확인한다. |
| 출력 옵션을 명령과 렌더러에서 재검증하고 파일 전체 문자열을 만든다. | I/O 전에 옵션을 한 번 검증한다. JSON은 열 수집 0회, CSV·Markdown은 페이지를 행 단위로 기록한다. | 잘못된 인자는 네트워크 0회, 기존 파일 내용과 결과 바이트 비교, 쓰기 실패 시 부분 파일 검사를 한다. |

토큰은 메모리에만 둔다. `session`은 요청마다 DB·계정 설정을 각 한 번 읽고 별칭, URL, 이메일, 저장된 암호문의 변경 여부를 확인한다.
비밀번호는 `pocketbase`가 실제로 인증할 때만 `session`이 전달한 함수로 읽는다. 같은 요청에서 설정 파일을 다시 열지 않는다.
같은 별칭에서 URL·이메일·비밀번호가 바뀌거나 대상이 삭제되면 이전 토큰을 사용하지 않는다.
기존 만료 30초 전 갱신과 만료 정보가 없을 때의 15분 유효 기간을 유지한다. 테스트 시계로 경계값과 재인증 후 두 번째 401을 확인한다.

**측정 방법** · 먼저 기준 커밋과 동일한 동작에 벤치마크를 추가한다. 동일 장비·Go 버전·데이터로 전후를 각각 10회 실행한다.
`go test -run '^$' -bench . -benchmem -count=10 ./internal/...`에서 설정 읽기, 인증된 조회, 20행과 1,000행의 출력별
`ns/op`, `B/op`, `allocs/op` 중앙값을 기록한다. 새 프로세스 실행은 별도로 100회 측정해 p50·p95를 남긴다.
호출 횟수 예산은 자동 테스트로 강제한다. 기존 경로의 시간·할당량이 10% 넘게 늘면 재측정하고 원인을 해결하거나 근거를 리뷰에 남긴다.
수치는 검증 기준이며 아직 성능 향상을 측정하지 않았다.

## 7. 변경 순서와 되돌리기

| 순서 | 독립적으로 리뷰할 변경 | 다음 단계로 넘어가는 기준 |
|---|---|---|
| 0 | 기존 계약과 비용 기록 | 동일한 임시 홈·서버 응답으로 stdout, stderr, 종료 코드, 파일 결과를 기준 코드와 비교한다. 명령 이름과 같은 스크립트, 필터 인용, 손상된 설정도 포함한다. |
| 1 | 명령 정의와 공통 함수 분리 | `api records` 한 경로부터 분리하고 나머지 조회와 설정을 옮긴다. 외부 동작을 유지하며 파일 이동과 기능 추가를 별도 PR로 나눈다. |
| 2 | 인증 경로 판정과 토큰 격리, 설정·출력 중복 제거 | 인증 변경과 성능 변경을 분리한다. 기존 조회의 버전별 E2E, 호출 횟수, 벤치마크 비교가 통과한다. 잘못된 키·중간 저장 실패 시 원본 보존을 검증한다. |
| 3 | 직접 인자와 JSON, 설정 간소화, CLI 기능 보완 | 각각 별도 기능 PR로 제출한다. 빈 홈에서 설정 후 첫 조회, URL 변경 보호, 작업별 비TTY 자동화, JSON 계약, 기존 CLI 회귀를 검증한다. 새 옵션을 버전별 E2E에도 추가한다. |
| 4 | **후순위 TUI 정리** | 1차 완료 후 별도 결정한다. `tui/` 이동, 레코드 화면 직접 진입 시 컬렉션 목록 지연 조회, 렌더링 중복 제거를 검토한다. |

각 단계에서 `go test ./...`를 실행하고 공유 상태가 바뀌면 `go test -race ./...`도 수행한다.
기존 TUI 시뮬레이션의 탐색·선택 복원·복사·모달 동작은 1차 회귀 검사에 포함한다. 새 플래그를 공개하는 PR에서 README와 명세를 함께 갱신한다.
호환성 실패 시 해당 변경만 되돌릴 수 있도록 설정 포맷과 기존 실행 경로를 유지한다. 새 버전이 저장한 설정도 기준 바이너리로 읽는지 검증한다.
기존 명령 삭제, 기본 실행 모드 변경, 강제 데이터 변환이 필요해지면 진행 전에 별도 논의한다.
