# PocketBase 호환성과 SDK

[실서버 검증](../development-guide.md)에는 다음 버전을 사용한다. 인증 경로는 응답으로 판단한다.

| 검증 버전 | 인증 경로 |
| --- | --- |
| 0.22.27 | 신형 인증 404 이후 `/api/admins/auth-with-password` |
| 0.23.0, 0.36.6, 0.40.6 | `/api/collections/_superusers/auth-with-password` |

연동 라이브러리는 `github.com/mrchypark/pocketbase-client`다. 서버 버전과 SDK 버전은 별도로 관리한다.

## 목적
- PocketBase 연동 변경 시 가장 먼저 확인해야 하는 SDK 사용 지점을 모은다.
- 인증, 조회, 오류 매핑이 어디서 결정되는지 빠르게 찾을 수 있게 한다.

## 사용 위치
- `internal/pocketbase/client.go`
- `internal/pocketbase/auth.go`, `token.go`
- `internal/pocketbase/query.go`, `response.go`

## 이 프로젝트에서 사용하는 핵심 API
- `pbclient.NewClient(...)`
- `pbclient.WithHTTPClient(...)`
- `Client.WithToken(...)`
- `Client.Send(...)`
- `*pbclient.Error`
- `pbclient.IsAuthenticationFailed(...)`

## 인증과 조회

1. `Client.Query`가 DB와 계정 별칭으로 세션을 찾는다. URL·이메일·자격 증명이 달라지면 새로 인증한다.
   토큰은 프로세스 메모리에만 보관한다. 만료 30초 전부터 갱신하고 만료 정보가 없는 토큰은 15분을 적용한다.
2. `/api/collections/_superusers/auth-with-password`를 먼저 시도한다. 인증 **404**에서만
   `/api/admins/auth-with-password`를 한 번 시도한다. 성공한 경로는 서버 URL과 경로 접두사별로 기억한다.
   기억한 경로가 404이면 반대 경로를 한 번 시도한다. 빈 토큰, 잘못된 본문, 타임아웃, 5xx에서는 중단한다.
3. `Send`로 매번 새 GET을 보낸다. 401이면 해당 세션만 지우고 재인증한 뒤 한 번 재요청한다.
   다른 서버로 비밀번호와 토큰을 전달하지 않는다. SDK가 Transport를 감싸므로 HTTP 클라이언트를 복사해 전달한다.
   기본 타임아웃 15초와 keep-alive 비활성화 설정을 유지한다.
4. `json.Number`로 큰 정수를 보존한다. 목록은 `items`, `records`, 최상위 배열을 처리한다.
   단건 객체의 동명 키는 데이터다. 필드 제한은 응답에도 적용한다.
   컬렉션 정의를 읽을 때 `fields`를 우선하고 없으면 구형 `schema`를 확인한다. 원본 출력은 보존한다.
5. `AuthError`와 `APIError`로 오류를 분류한다. 서버의 응답 본문이나 인증 정보를 그대로 진단에 넣지 않는다.

## 업데이트 시 주의사항
- 인증 에러 판정 방식이 바뀌면 `mapSDKError()`가 먼저 깨질 수 있다.
- `Send()`의 응답 파싱 방식이 바뀌면 `authenticate()`와 `getJSON()` 동작을 같이 점검해야 한다.
- `_superusers`와 `admins` 경로 호환성은 PocketBase 서버 버전 변화에 민감할 수 있다.
- 이 프로젝트는 현재 PocketBase 쓰기 흐름보다 읽기 중심이라, SDK를 확장 도입할 때도 기본 방향은 read-only에 가깝게 유지한다.

## 간접 의존성 해석
- SDK v0.5.0을 사용하는 빌드에는 `github.com/pocketbase/pocketbase` 서버 모듈이 필요 없다.
- PocketBase 서버 바이너리는 E2E에서 별도로 실행한다. 기본 버전은 Makefile의 `POCKETBASE_VERSION`을 따른다.
- PocketBase 관련 문제를 볼 때는 먼저 SDK 사용 코드(`internal/pocketbase`)를 보고, 그 다음 서버 버전 호환성을 본다.

## 변경 후 체크리스트
1. `go test ./...`를 실행한다.
2. 인증 성공/실패 흐름을 확인한다.
3. collections 조회와 records 조회를 확인한다.
4. 네트워크 오류와 인증 오류가 기존과 같은 오류 타입으로 매핑되는지 확인한다.
5. 사용자에게 노출되는 에러 메시지 계약이 바뀌지 않았는지 확인한다.

## 인증과 응답의 경계

인증 POST는 같은 호스트에서도 리디렉션을 따르지 않는다. 최초 인증 경로에서 직접 받은 404만 경로 전환을 허용한다.
토큰을 사용하는 GET은 스킴·호스트·포트와 이스케이프된 API 경로가 같을 때만 리디렉션을 따른다.
경로 끝의 슬래시 하나는 허용한다. 동일 호스트에서 경로별로 분리된 서버에는 토큰을 전달하지 않는다.
목록에서 배열이 없거나 객체가 아닌 원소가 있으면 전체 조회를 실패 처리한다. 단건의 동명 필드는 그대로 유지한다.
빈 페이지의 열 선택에는 이미 가져온 컬렉션의 `fields` 또는 구형 `schema`를 사용한다. 별도 요청은 보내지 않는다.
표와 파일 출력은 안전한 정수 범위 안에서 기존 숫자 표기법을 유지하고 큰 정수는 원문을 보존한다.
