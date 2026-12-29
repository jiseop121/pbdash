# pbdash CLI 실행 계약

pbdash는 여러 PocketBase 서버를 로컬 별칭으로 관리한다. 서버에는 인증 POST와 조회 GET만 보낸다.
설정과 내보내기는 로컬 파일에만 쓴다. 기존 TUI의 화면 이동과 편집 흐름은 유지한다.

## 실행 모드

| 호출 | 동작 |
|---|---|
| `pbdash` | TTY에서 DB 목록으로 시작한다. 비TTY에서는 코드 2다. |
| `pbdash api records --collection posts` | 셸 인자를 그대로 사용해 한 번 실행한다. TTY에서도 기본 출력은 표다. |
| `pbdash --json <명령>` | 직접 명령 한 건의 결과를 JSON으로 반환한다. |
| `pbdash --jsonl <파일>` | UTF-8 명령 파일을 순서대로 실행하고 첫 오류에서 중단한다. |
| `pbdash -c "<명령>"` | 인용과 이스케이프를 해석하고 한 번 실행한다. |
| `pbdash -repl`, `pbdash <파일>` | 명령이 실패해도 계속 실행한다. 마지막 오류 코드를 반환한다. |
| `help`, `-h`, `--help`, `version`, `--version` | 도움말 또는 버전을 출력한다. |
| `pbdash -ui` | 웹 UI 예약 옵션으로 코드 2를 반환한다. |

`--json`과 `--jsonl`은 첫 번째 인자로만 사용하며 다른 모드와 조합할 수 없다.
위 별칭을 제외한 단일 위치 인자는 스크립트 파일이다. 예를 들어 `pbdash api`는 파일 `api`를 실행한다.
문자열 명령은 선택적 `pbdash` 접두사와 빈 따옴표를 지원한다. 두 스크립트 모드는 빈 줄과 `#` 주석을 건너뛰며
`exit`와 `quit`에서 멈춘다. 일반 스크립트의 개별 오류는 줄 번호를 포함해 stderr로 보낸다.

명령과 옵션은 `internal/cli/command.go`에 등록한다. 등록 정보로 옵션 파싱, 도움말과 자동완성을 구성한다.
`--json help`의 `data.commands[]`에서 명령 경로, 결과 종류, 로컬 변경 여부, 직접·일괄 실행 가능 여부와
각 옵션의 타입·필수 조건·기본값·선택값·충돌·반복 여부를 확인할 수 있다.
남는 인자, 알 수 없는 옵션, 같은 옵션의 반복, 빈 필수값, 유효하지 않은 조합은 명령을 실행하기 전에 거절한다.
`--db=a --db a`도 중복이다. `--sort -created`를 지원하며 옵션처럼 보이는 문자열 값에는 `--name=value` 표기를 쓴다.

## 로컬 설정

| 명령 | 규칙 |
|---|---|
| `setup --db <별칭> --url <URL> --email <주소> [--superuser root] [--default]` | DB·계정을 함께 등록한다. `--default`는 저장 대상을 함께 설정한다. 서버 인증은 첫 조회에서 수행한다. |
| `db add/list/remove` | 추가와 삭제 시 `--alias`, 추가 시 `--url`이 필요하다. 삭제 시 연결된 계정과 대상 참조를 정리한다. |
| `db update --alias <기존>` | `--new-alias`와 `--url` 중 하나 이상을 지정한다. 기존 계정을 다른 서버로 보낼 때 `--reuse-credentials`가 필요하다. |
| `superuser add/list/remove` | `--db`로 범위를 정한다. 추가·삭제에는 `--alias`, 추가에는 이메일과 비밀번호가 필요하다. |
| `superuser update --db <DB> --alias <기존>` | `--new-alias`, `--email`, `--password-stdin` 중 지정한 값만 변경한다. 하나 이상 필요하다. |
| `context use --db <DB> [--superuser <계정>]`, `context clear` | 현재 프로세스의 선택을 지정하거나 지운다. |
| `context show/save/unsave` | 세션·기본값 조회, 기본값 저장, 기본값 삭제를 수행한다. `save`는 현재 세션 또는 명시한 `--db`와 선택적 `--superuser`를 사용한다. |

- DB는 명시 옵션, 세션, 저장값 순으로 선택한다. 계정은 선택한 DB에 속한 값만 같은 순서로 찾는다.
  별칭의 대소문자를 구분하지 않는다. 이름 변경과 삭제는 계정·기본값·세션에 반영한다.
- 동일한 `setup`은 `changed=false`를 반환하고 파일과 시각을 유지한다. 기본값만 바뀌면 해당 파일만 갱신한다.
  기존 별칭의 서버나 자격 증명이 다르면 `setup_conflict`로 중단하고 어떤 값이 달랐는지 표시하지 않는다.
- `setup`, 직접·JSONL의 `db add`, 새 `db update --url`은 HTTP(S) URL의 사용자 정보·쿼리·프래그먼트를 거절한다.
  기존 문자열 모드의 `db add`는 기존 URL 규칙을 유지한다. 새 목록 출력은 해당 민감 정보를 제거한다.
  같은 서버인지 비교할 때 스킴·호스트 대소문자와 경로 끝의 슬래시만 정규화한다.
- 설정과 계정 추가에 비밀번호가 필요하면 일반 TTY에서 숨김 입력을 제공한다. JSON·비TTY에서는 `--password-stdin`을 쓴다.
  한 줄의 끝만 제거하며 빈 값은 거절한다. 기존 `superuser add --password`도 지원하지만 인자에 비밀번호가 남을 수 있다.
  REPL·스크립트에서는 비밀번호 프롬프트와 stdin 공유를 허용하지 않는다. JSONL에서는 두 비밀번호 옵션을 모두 거절한다.

명시한 포트는 1~65535 범위여야 한다. 검증 실패 시 비밀번호를 읽거나 설정을 저장하지 않는다.
`db update`와 `superuser update`의 `data.changed`는 파일 변경 여부를 나타낸다.
동일한 비밀번호는 기존 암호문을 재사용한다. 파일 변경이 없으면 인증 세션을 유지한다.

## 조회와 내보내기

모든 조회는 선택적 `--db`, `--superuser`, `--format`, `--out`을 받는다.

| 명령 | 조회 옵션 |
|---|---|
| `api collections` | `--page`, `--per-page` |
| `api collection --name <이름>` | 단일 컬렉션 정의 |
| `api records --collection <이름>` | `--page`, `--per-page`, `--sort`, `--filter`, `--fields`, `--view` |
| `api record --collection <이름> --id <ID>` | `--fields` |

페이지와 페이지 크기는 양의 정수다. `--fields`는 쉼표로 구분한 최상위 필드명 목록이다.
각 항목의 앞뒤 공백과 중복을 제거하고 첫 등장 순서를 유지한다. 빈 항목·와일드카드·중첩 경로·수식은
`invalid_fields`로 거절한다. 서버가 선택을 무시해도 응답의 각 행에서 요청한 키만 남긴다.
없는 필드는 생략하며 빈 객체, 행 순서, 페이지 정보는 유지한다. 요청하지 않은 `id`를 덧붙이지 않는다.

텍스트 표는 기존 열 순서, 행 수와 페이지 정보를 유지한다. 기존 문자열 모드의 `--view auto`는 TTY와 표 조합에서
TUI를 연다. `--view tui`는 TTY와 표가 모두 필요하다. `--view table`은 표를 고정한다.
CSV와 Markdown은 `--out`을 요구한다. 같은 디렉터리의 임시 파일에 행 단위로 쓴 뒤 완성본을 교체한다.
기존 설정·키·잠금·미완료 표시 파일은 내보내기 경로로 지정할 수 없다.

## 기계 판독 출력과 종료 코드

`--json`은 성공 시 stdout에 결과 하나를, 실패 시 stderr에 오류 하나를 개행과 함께 기록한다.
다른 채널은 비운다. `--format table` 및 `--view tui`와 충돌한다. CSV·Markdown은 파일에 저장한 뒤
`data.path`, `data.format`, `data.rows`를 반환한다. 목록은 배열, 단건은 객체다. 큰 정수와 중첩 타입을 유지한다.
페이지 정보가 없으면 `meta`는 null이다. 손상된 기본값을 쓰지 않아도 되는 성공 응답에는 `warnings`를 포함한다.

```json
{"schemaVersion":1,"ok":true,"data":[{"id":"p1","title":"Hello"}],"meta":{"page":1,"perPage":10,"totalItems":1,"totalPages":1}}
```

```json
{"schemaVersion":1,"ok":false,"error":{"kind":"invalid_args","code":"missing_target","message":"Select a database and account.","hint":"Pass --db and --superuser.","retryable":false}}
```

`--jsonl`의 입력은 일반 명령 스크립트다. 명령마다 위 객체에 원본 줄 번호 `line`을 추가해 stdout에 즉시 쓴다.
첫 실패도 해당 줄에만 기록하며 이전 줄의 성공과 로컬 변경을 유지한다. `exit`와 `quit`는 결과를 남기지 않는다.
파일 읽기·UTF-8·출력 스트림 실패는 stderr에 코드 1의 오류 객체를 기록한다.

| 종료 코드 | 의미 | 대표 오류 코드 |
|---|---|---|
| 0 | 성공 | — |
| 1 | 로컬 파일·키·스트림 오류 | `config_busy`, `config_recovery_required`, `config_failed`, `output_failed` |
| 2 | 명령·옵션·대상 오류 | `unexpected_argument`, `duplicate_option`, `missing_target`, `setup_conflict`, `invalid_fields` |
| 3 | 인증·네트워크·서버 오류 | `auth_failed`, `forbidden`, `not_found`, `rate_limited`, `timeout`, `server_unavailable` |

재시도 가능 여부는 `error.retryable`로 판단한다. 잠금 시간 초과, 429, 타임아웃, 5xx는 재시도 가능으로 표시한다.
텍스트 모드는 `Error:`와 선택적 `Hint:`를 사용한다. 서버 오류 본문, 설정 비밀번호, 암호문, 키와 토큰은 진단에 포함하지 않는다.

## 저장·인증·복구

1. `internal/app`이 모드를 고르고 `internal/cli`가 인자를 검증한다. `internal/config`가 설정 홈별로
   `config.lock` 공유·배타 잠금을 사용한다. 취소나 5초 대기 초과 시 저장·인증을 시작하지 않는다.
2. 계정 목록과 자동완성은 키를 읽지 않는다. 계정 파일 변경 시 기존 암호문 전체를 검증한다.
   선택된 계정의 비밀번호는 실제 인증할 때만 복호화한다. 기존 평문 항목은 다음 정상 계정 저장 시 암호화한다.
3. 여러 파일 교체 전 파일명만 담은 `config.pending`을 만들고 완료 또는 복원 성공 시 제거한다.
   설정 잠금은 파일 처리 동안에만 유지한다. 세션은 저장 성공 뒤 갱신한다.
4. `internal/pocketbase`가 [인증과 조회](../dependencies/pocketbase-client.md)를 처리한다.
   인증 404에서만 반대 경로를 시도한다. GET 401은 재인증 후 한 번 재시도한다. 조회 결과를 캐시하지 않는다.
   `internal/output`은 표, JSON·JSONL과 내보내기를 담당한다.
5. 미완료 표시가 남으면 모든 프로세스를 종료하고 해당 홈을 보존한다. 같은 시점의 설정과 키를 별도 홈으로 복원하고
   인증을 확인한 뒤 전환한다. 환경 키를 썼다면 같은 키를 제공한다. 백업이 없으면 빈 홈에 다시 등록한다.
   표시만 지우거나 구버전으로 불완전한 홈을 열지 않는다. 정상 홈도 구버전과 동시에 사용하지 않는다.

### 설정 손상과 별칭 변경

등록과 조회, 파일 유효성 검사, 세션 캐시는 모두 Go의 `strings.EqualFold` 기준으로 별칭을 구분한다.
예를 들어 `I`와 `i`는 같은 별칭이고 `İ`는 별도 별칭이다. 파일에는 원래 입력한 표기를 유지한다.

- DB·계정 목록은 JSON 배열이어야 한다. 파일이 존재하지만 비어 있거나 중복 별칭이 있으면 복구 오류와 코드 1을 반환한다.
- DB 정보 없이 해당 별칭의 계정만 남은 경우 같은 별칭으로 등록하거나 이름을 변경할 수 없다. 신뢰할 수 있는 동일 시점의 설정 파일과 키를 함께 복원한다.
- 별칭 변경과 삭제 시 `config`가 계정과 저장 대상을 함께 갱신한다. 메모리의 세션은 파일 저장 성공 후 교체한다.
- 기존 문자열 명령에서 `--`로 시작하는 리터럴 값을 허용한다. 명령에 선언된 옵션과 이름이 같은 값은 `--name=value` 형태로 구분한다. 중복 실행 옵션은 코드 2로 거절한다.

### 자동화 도움말 읽기

`--json help`의 옵션 목록은 JSON 실행에 맞춘다. `batch`가 참인 명령과 옵션만 JSONL에서 조합한다.
`default`가 null이면 기본 인자를 추가하지 않는다. 불리언 기본값이 false이면 플래그를 생략한다.
`--format.defaults`는 text, json, jsonl 순으로 각 모드의 기본값을 제공한다. JSON 계열에서 허용하는
명시적 포맷은 csv와 markdown이며 둘 다 파일 경로가 필요하다.

- `conflicts`는 동시에 지정할 수 없는 옵션 이름만 담는다. `requiredOneOf` 중 하나 이상을 지정한다.
- `requiredWhen`은 조건 객체의 배열이다. 한 객체의 모든 조건이 맞으면 해당 옵션이 필수다.
  `present`와 `absent`는 다른 옵션의 지정 여부다. `option`의 값이 `values` 중 하나이면 일치한다.
- `state`는 현재 설정에 따라 달라진다. `no_session`은 세션 미선택, `no_default_database`는 세션과 저장된 DB 모두 없음,
  `no_default_account_for_database`는 해당 DB에 적용 가능한 세션·저장 계정이 없음을 뜻한다.
  `server_change_with_accounts`는 계정이 연결된 DB의 서버 변경을 뜻한다.
