# JSON과 JSONL

자동화에서는 표를 파싱할 필요가 없다. 한 번 조회할 때는 `--json`, 여러 명령이 같은 인증 세션을
사용해야 할 때는 `--jsonl`을 첫 인자로 지정한다.

## 단일 명령

```sh
pbdash --json help
pbdash --json api records --db local --superuser root --collection posts --fields id,title
```

기본 대상을 바꾸지 않고 사용할 수 있다. 처음 설정할 때는 호출자가 준비한 비밀번호 파일의 경로를
`PB_PASSWORD_FILE`에 지정한다. 이 변수는 셸에서만 사용한다. 비밀번호 파일을 저장소에 추가하지 않는다.

```sh
pbdash --json setup --db ci --url https://pb.example.com --email bot@example.com \
  --password-stdin < "$PB_PASSWORD_FILE"
```

## 일괄 실행

입력은 한 줄에 명령 하나를 적은 UTF-8 텍스트다. JSONL은 출력 형식이다.
`setup`과 `superuser add`는 배치 밖에서 실행한다. 비밀번호 옵션과 대화형 화면도 배치에서 사용할 수 없다.

```sh
cat > pages.txt <<'COMMANDS'
context use --db ci --superuser root
# 공개할 필드만 선택한다.
api records --collection posts --fields id,title --page 1 --per-page 20
api records --collection posts --fields id,title --page 2 --per-page 20
COMMANDS
pbdash --jsonl pages.txt
```

성공하면 `line` 값은 차례로 1, 3, 4다. 3번 줄이 실패하면 1번 줄의 결과와 3번 줄의 오류만 나온다.
기본값 변경 같은 로컬 작업을 포함했다면 성공한 줄을 다시 실행해도 되는지 먼저 확인한다.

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

## 호출 프로그램의 처리 순서

1. 종료 코드와 출력 채널을 함께 확인한다. JSONL은 종료 코드가 0이 아니어도 성공한 줄이 있을 수 있다.
2. `schemaVersion`이 1인지 확인한 뒤 `ok`로 성공과 실패를 구분한다. 실패 시 `error.code`로 분기한다.
3. `error.retryable`이 참일 때만 재시도를 검토한다. 자동으로 모든 줄을 다시 실행하지 않는다.
4. 파일 내보내기는 `data.rows`와 경로를 확인한다. 종료 코드 1이면 출력 스트림과 파일 접근 권한도 확인한다.

## 도움말에서 명령 구성하기

`--json help`의 옵션 목록은 JSON 실행에 맞춘다. `batch`가 참인 명령과 옵션만 JSONL에서 조합한다.
`default`가 null이면 기본 인자를 추가하지 않는다. 불리언 기본값이 false이면 플래그를 생략한다.
옵션 `--format`의 `defaults`에는 `text`, `json`, `jsonl`별 기본값이 있다. JSON 계열에서 허용하는
명시적 포맷은 csv와 markdown이며 둘 다 파일 경로가 필요하다.

- `conflicts`는 동시에 지정할 수 없는 옵션 이름만 담는다. `requiredOneOf` 중 하나 이상을 지정한다.
- `requiredWhen`은 조건 객체의 배열이다. 한 객체의 모든 조건이 맞으면 해당 옵션이 필수다.
  `present`와 `absent`는 다른 옵션의 지정 여부다. `option`의 값이 `values` 중 하나이면 일치한다.
- `state`는 현재 설정에 따라 달라진다. `no_session`은 세션 미선택, `no_default_database`는 세션과 저장된 DB 모두 없음,
  `no_default_account_for_database`는 해당 DB에 적용 가능한 세션·저장 계정이 없음을 뜻한다.
  `server_change_with_accounts`는 계정이 연결된 DB의 서버 변경을 뜻한다.

`data.commands[]`의 `path`는 공백으로 구분한 명령 경로다. `direct`와 `batch`로 실행 가능 여부를,
`result`로 결과 종류를 확인한다. `localMutation`은 영구 설정 변경을 나타낸다.
조회 명령도 `--out`을 사용하면 파일을 교체할 수 있다.
각 옵션의 `type`, `required`, `repeatable`, `values`도 함께 확인한다.

예를 들어 `api records`에는 `--collection`이 필요하다. JSON 응답이 목적이면 `--format`을 생략한다.
CSV로 저장하려면 `--format csv --out posts.csv`를 함께 추가한다.
