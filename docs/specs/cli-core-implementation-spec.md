# CLI 사용법

[서버와 계정](configuration.md)을 먼저 등록한다. `pbdash help`로 현재 바이너리가 지원하는 명령을 확인한다.
자동화에서 사용할 상태 코드와 출력 채널은 [JSON과 JSONL](automation.md)에 정리했다.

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

`--json`과 `--jsonl`은 첫 번째 인자로만 사용하며 다른 모드와 조합할 수 없다.
도움말과 버전 별칭을 제외한 단일 위치 인자는 스크립트 파일이다. 예를 들어 `pbdash api`는 파일 `api`를 실행한다.
문자열 명령은 선택적 `pbdash` 접두사와 빈 따옴표를 지원한다. 두 스크립트 모드는 빈 줄과 `#` 주석을 건너뛰며
`exit`와 `quit`에서 멈춘다. 일반 스크립트의 개별 오류는 줄 번호를 포함해 stderr로 보낸다.

남는 인자, 알 수 없는 옵션, 같은 옵션의 반복, 빈 필수값, 유효하지 않은 조합은 명령을 실행하기 전에 거절한다.
`--db=a --db a`도 중복이다. `--sort -created`를 지원하며 옵션처럼 보이는 문자열 값에는 `--name=value` 표기를 쓴다.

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

## 조회 예시

아래 예시는 `posts` 컬렉션에 `title`, `status`, `created` 필드가 있다고 가정한다.
`--id`에는 목록에서 확인한 실제 ID를 지정한다. 필터 식 전체를 따옴표로 묶는다.

```sh
pbdash api collections --page 1 --per-page 20
pbdash api collection --name posts
pbdash api records --collection posts --filter "status = 'open'" --sort=-created --fields id,title
pbdash api record --collection posts --id "$RECORD_ID" --fields id,title
```

다음 두 명령은 조회한 한 페이지를 저장한다. 기존 파일을 교체하므로 경로를 확인한다.
모든 페이지가 필요하면 페이지마다 다른 경로를 지정한다.

```sh
pbdash api records --collection posts --fields id,title --format csv --out posts.csv
pbdash api records --collection posts --fields id,title --format markdown --out posts.md
```

## 한 세션에서 여러 번 조회

`pbdash -repl`을 실행하고 아래 명령을 입력한다. 같은 내용을 UTF-8 파일에 저장해
`pbdash queries.txt`로 실행할 수도 있다. `--view table`을 사용하면 터미널에서도 표로 출력한다.

```text
context use --db local --superuser root
api collections
api records --collection posts --view table
quit
```

문자열 명령은 옵션 모양의 기존 문자열 값을 허용한다. 옵션 이름과 값이 겹치면
`--name=value` 형태로 구분한다. 셸에서 명령 하나만 전달할 때는 `pbdash -c "version"`도 지원한다.

## 터미널에서 탐색

인자 없이 `pbdash`를 실행한다. DB를 선택하고 필요한 경우 계정을 선택한다.
컬렉션 → 레코드 목록 → 상세 화면 순서로 이동한다.

| 위치 | 키와 동작 |
| --- | --- |
| 목록 | 방향키 또는 `j`·`k`로 이동, Enter로 열기, `r`로 새로고침 |
| 레코드 | `/` 필터, `s` 정렬, `c` 열 선택, `h`·`l` 좌우 이동 |
| 열 선택 | Space로 선택 전환, Enter로 적용, Esc로 취소 |
| 페이지 | `[` 이전, `]` 다음, `g` 처음, `G` 마지막 |
| 상세 | `y`로 레코드 JSON을 클립보드에 복사 |
| 탐색 종료 | Esc 또는 Backspace로 이전 화면, `q`로 종료 |
