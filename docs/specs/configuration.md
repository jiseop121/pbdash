# 서버와 계정 설정

## 처음 등록할 때

```sh
pbdash setup --db local --url http://127.0.0.1:8090 --email root@example.com --default
pbdash context show
pbdash api collections
```

1. `setup`은 서버 주소와 계정을 로컬에 저장한다. 계정 별칭은 `--superuser`로 정하며 기본값은 `root`다.
   터미널에서 비밀번호를 입력해도 화면에 보이지 않는다. `--default`를 생략하면 저장된 기본 대상은 유지된다.
2. `context show`로 현재 세션과 저장한 기본값을 확인한다.
3. `api collections`가 실제 로그인을 시도한다. 등록 성공만으로 서버 연결과 비밀번호를 확인할 수 없다.

같은 DB, 계정, 비밀번호로 다시 실행하면 파일과 저장 시각을 유지한다. 기본값만 바뀌면 그 파일만 갱신한다.
기존 별칭에 다른 주소나 자격증명을 지정하면 `setup_conflict`와 코드 2를 반환한다. 기존 값을 바꿀 때는
아래의 `update` 명령을 사용한다.

## 대상을 선택하는 순서

명령의 명시적 옵션 → 현재 세션 → 저장된 기본값 순으로 DB를 정한다. 계정도 같은 순서로 찾되
선택한 DB에 속한 계정만 사용한다. 예를 들어 기본값이 `local/root`일 때 `--db qa`만 지정하면
`local`의 계정을 가져오지 않는다. 대상이 불완전하면 `missing_target`을 반환한다.

| 명령 | 적용 범위 |
| --- | --- |
| `pbdash api collections --db qa --superuser ops` | 이번 조회만 지정 |
| `context use --db qa --superuser ops` | REPL 또는 명령 파일에서 이후 명령에 적용 |
| `context clear` | 세션 선택을 해제한다. 저장한 기본값은 남는다. |
| `pbdash context save --db qa --superuser ops` | 다음 프로세스에서도 사용한다. 세션이 있으면 인자 없는 `context save`로 저장할 수도 있다. |
| `pbdash context unsave` | 저장한 기본값을 삭제한다. 계정은 남는다. |

`context use`를 별도 프로세스에서 실행하면 선택도 그 프로세스와 함께 끝난다.
대상 이름은 Go의 `strings.EqualFold`로 비교한다. `I`와 `i`는 같은 별칭이고 `İ`는 다른 별칭이다.
대소문자를 보존해 저장한다.

## 별칭과 접속 정보 관리

| 작업 | 명령과 조건 |
| --- | --- |
| DB만 등록 | `db add --alias qa --url https://pb.example.com` |
| 별칭 확인 | `db list`, `superuser list --db qa` |
| 계정 추가 | `superuser add --db qa --alias ops --email ops@example.com` |
| DB 수정 | `db update --alias qa`에 `--new-alias` 또는 `--url`을 하나 이상 지정 |
| 계정 수정 | `superuser update --db qa --alias ops`에 `--new-alias`, `--email`, `--password-stdin` 중 하나 이상 지정 |
| 계정 삭제 | `superuser remove --db qa --alias ops` |
| DB와 연결 계정 삭제 | `db remove --alias qa` |

명령 앞에는 `pbdash`를 붙인다. 이름 변경과 삭제는 연결 계정, 기본값, 해당 세션에 함께 반영한다.
`db update`와 `superuser update`의 JSON 결과에서 `data.changed`는 실제 파일 변경 여부다.
같은 비밀번호를 다시 입력하면 기존 암호문을 재사용한다.

- 서버의 HTTP(S) 기본 주소를 입력한다. 프록시 접두사를 포함할 수 있다. 명시한 포트는 1~65535다.
  `setup`, 직접 실행과 JSONL의 `db add`, `db update --url`은 사용자 정보, 쿼리, 프래그먼트를 거절한다.
  기존 `-c`, REPL, 일반 스크립트의 `db add`는 종전 URL 검사를 사용한다.
- 서버 비교 시 스킴·호스트의 대소문자와 끝 슬래시만 정규화한다. 계정이 연결된 주소를 다른 서버로
  바꾸려면 `--reuse-credentials`가 필요하다. 다음 인증에서 기존 비밀번호를 새 서버에 보낼 수 있다.
  다른 계정을 쓸 때는 별도 DB 별칭을 등록한다.
- [자동화](automation.md)에서는 `--password-stdin`으로 한 줄을 읽는다. 줄 끝을 제외한 공백은 보존한다.
  빈 비밀번호는 거절한다. `superuser add --password`도 지원하지만 프로세스 인자에 값이 남을 수 있다.
  두 비밀번호 옵션을 함께 쓸 수 없다. REPL과 스크립트에서는 프롬프트와 표준 입력을 사용할 수 없다.

## 파일과 키

기본 위치는 `~/.pbdash`다. `PBDASH_HOME`으로 홈을 분리할 수 있다.

| 파일 | 내용 |
| --- | --- |
| `dbs.json`, `superusers.json` | 서버 주소, 별칭, 이메일, 암호화한 비밀번호 |
| `superusers.key` | 로컬 암호화 키. 환경 키를 지정하지 않았을 때 사용 |
| `context.json`, `history` | 저장한 기본 대상, 대화형 REPL 기록 |
| `config.lock`, `config.pending` | 프로세스 간 잠금, 여러 파일을 교체 중임을 표시하는 파일 |

환경변수 `PBDASH_SUPERUSER_KEY_B64`에 Base64로 인코딩한 32바이트 키가 있으면 파일 키보다 우선한다.
기존 암호문은 기존 키가 필요하다. 키와 계정 파일에 함께 접근할 수 있는 사용자는 암호를 복호화할 수 있다.
홈과 백업의 접근 권한을 제한한다. 계정 목록과 자동완성에는 키가 필요 없다.

## 복구가 필요할 때

`config_busy`는 다른 프로세스의 잠금 해제를 기다린 뒤 재시도한다. `config_recovery_required`가 나오면
쓰기 작업을 중지한다. 미완료 표시가 남았거나 DB·계정 파일이 비어 있거나 별칭이 중복된 경우에 발생한다.
DB 없이 계정만 남은 별칭에는 신규 DB를 연결할 수 없다.

1. 해당 홈을 쓰는 프로세스를 모두 종료하고 원본 홈을 보존한다. 표시 파일만 삭제하지 않는다.
2. 같은 시점에 백업한 설정과 키를 별도 홈에 복원한다. 환경 키를 사용했다면 같은 키를 제공한다.
   백업이 없으면 빈 홈에 서버와 계정을 다시 등록한다.
3. 새 홈에서 대상과 인증을 확인한 후 전환한다. 구버전과 같은 홈을 동시에 사용하지 않는다.
   [이전 바이너리로 재조회하는 검증 절차](../development/development-guide.md)를 참고한다.
