# Changelog

All notable changes to this project will be documented in this file.

## [0.8.1] - 2026-12-31

### 변경
- 소스 빌드에 Go 1.27.5 이상이 필요하다. PocketBase SDK를 0.5.0으로 올리고 사용하지 않는 서버 모듈 의존성을 제거했다.
- 로컬 E2E의 기본 PocketBase 버전을 0.40.6으로 올렸다. 구형 서버 인증과 기존 설정 형식은 유지한다.
- TUI의 미사용 반환값을 제거하고 행 복사와 열 정렬에 Go 표준 함수를 사용한다.
- 검증과 배포용 GitHub Actions를 갱신하고 중단된 `release-brew` Make 대상을 제거했다. 태그를 발행하면 Homebrew Formula가 자동으로 갱신된다.

### 수정
- 빈 레코드 목록에서 Enter를 눌러도 로딩 문구가 남지 않는다.

## [0.8.0] - 2026-12-31

### 추가
- `setup`으로 서버와 계정을 함께 등록하고 기본 조회 대상을 저장할 수 있다.
  `db update`와 `superuser update`는 지정한 값만 수정한다.
- 셸 인자로 명령을 직접 실행할 수 있다. `--json help`로 실행 조건을 확인하고
  `--json`과 `--jsonl`로 결과와 오류를 처리할 수 있다.
- `api records`와 `api record`가 `--fields`로 출력 필드를 제한한다.

### 변경
- 같은 프로세스에서 인증 세션을 재사용한다. 신형 인증 경로가 404를 반환하면
  구형 경로를 시도한다. 조회 중 401이 발생하면 재인증 후 한 번만 재시도한다.
- 홈별 잠금과 파일 복원 절차를 추가했다. 같은 값을 다시 설정하면 불필요한 파일 교체를 피한다.
- 표 출력의 메모리 할당을 줄였다. CSV와 Markdown은 임시 파일에 완성한 후 교체한다.

### 호환성과 주의사항
- 기존 `-c`, REPL, 일반 스크립트와 TUI를 계속 사용할 수 있다. 중복 옵션과 남는 인자는 거절한다.
  구현되지 않았던 `-ui`는 알 수 없는 옵션으로 처리한다. 종료 코드는 2로 유지된다.
- 계정이 있는 DB를 다른 서버로 변경하려면 `--reuse-credentials`가 필요하다.
  구버전과 같은 설정 홈을 동시에 사용하지 않는다. [설정과 복구](docs/specs/configuration.md)를 참고한다.

## [0.7.4] - 2026-04-26

### Security
- Directory permissions for `~/.pbdash` tightened from `0o755` to `0o700` so
  other local users can no longer list file names inside the data directory.
- JSON file writes are now atomic: data is written to a `.tmp` file first, then
  renamed into place, preventing corruption on unexpected process termination.
- JWT `exp` claim: when parsing fails or the claim is absent the token is now
  given a default 15-minute TTL instead of being cached indefinitely with no
  expiry check.
- `superuser_store.Update()`: when the password is unchanged the encrypted value
  is forwarded directly; the decrypted plaintext is no longer copied into the
  new struct.

### Fixed
- TUI panic recovery: `close(done)` is now called via `defer` so the context
  goroutine is never permanently blocked after a recovered panic.

### Changed
- Error hints from `pbErrorHint` now provide specific guidance for
  `invalid_filter`, `invalid_sort`, `missing_required_fields`, HTTP 429, and
  HTTP 500 instead of a single generic message for all 400 responses.
- Help bar text localised to Korean; column header now shows current window
  position (e.g. `컬럼 1-8/12`) when columns extend beyond the visible area.
- GoReleaser: `linux` targets (amd64/arm64) added; SHA-256 checksum file
  generated automatically for each release.
- Makefile: `make release-check VERSION=x.y.z` added for pre-release validation
  (working-tree cleanliness, semver format, tests, duplicate tag, CHANGELOG
  entry); `make release-dry-run` now verifies all four platform artefacts and
  the checksum file.

## [0.7.3] - 2026-04-19

### Fixed
- TUI errors from refresh, page navigation, and column selection are now
  displayed instead of being silently dropped.
- Column filter modal: validation error no longer leaves the columns modal
  open underneath the error modal (modal stacking was corrupted).

### Changed
- Internal: `records_tui.go` (2141 lines) split into three focused files —
  lifecycle/navigation, rendering, and modals — for easier maintenance.
- Internal: shared JSON file I/O extracted into `storage/json_file.go`;
  redundant `app/errors.go` wrapper layer removed.

## [0.7.2] - 2026-03-19

### Fixed
- Remove grey default background: set `tview.Styles.PrimitiveBackgroundColor`
  to `tcell.ColorDefault` so the terminal's own background colour is used
  instead of tview's built-in grey.

## [0.7.1] - 2026-03-18

### Fixed
- Disable HTTP keep-alives on the PocketBase HTTP client to fix EOF errors
  when connecting through TCP proxies (e.g. kftray Kubernetes port-forwarding).
  Previously, Go's default keep-alive transport caused the proxy to close
  connections immediately, leading to `require_record_token` or
  `resource_not_found (404)` errors during authentication.

## [0.7.0] - 2026-03-15

### Added
- New 2-phase modal UI for DB alias and Superuser management:
  open a list view first, then edit inline without leaving the screen.
- Keyboard shortcuts `n` (new), `e` (edit), `D` (delete) available
  directly from DB alias and Superuser list modals.
- `Tab` toggles focus between the DB dropdown and the superuser table
  in the Superuser modal.

### Changed
- `Esc`/`Backspace` on the DB list screen no longer exits the app.
- Removed `j`/`k` navigation aliases; use arrow keys.
- `b`/`u`/`n`/`e`/`D` keys are now scoped per screen to avoid conflicts.
- Confirm modal no longer shows a redundant border/title;
  `[Enter]`/`[Esc]` hint is displayed inline in the message.

## [0.6.0] - 2026-03-12

### Added
- Press `Enter` on a record to open a dedicated record detail screen. In the detail view, press `y` to copy the current record JSON to the clipboard.
- Collections list now shows collection names instead of internal IDs.

### Changed
- Keyboard navigation across forms and modals now supports arrow keys in addition to `Tab` and `Shift+Tab`.

## [0.5.2] - 2026-03-12

### Changed
- Stability and release infrastructure improvements. No user-visible changes.

## [0.5.1] - 2026-03-12

### Changed
- Restored TUI key focus so `q`, `j/k`, `Enter`, and related keys are reliably captured from the focused view.
- Simplified PocketBase setup and connection handling.

## [0.5.0] - 2026-03-12

### Added
- Added in-TUI local configuration management for saved `db` aliases and `superuser` aliases from the records view.

### Changed
- Refactored records TUI and local store command flows around a primary-flow-first structure.
- Fixed full-screen records TUI shortcut handling so `q`, `j/k`, `Enter`, `r`, and related keys are captured reliably from the focused view.
- Made db alias removal also clear locally saved superusers for that db and keep context/cache references in sync on rename/delete.

## [0.4.1] - 2026-03-10

### Added
- Added `k9s`-style full-screen TUI navigation across saved db aliases, conditional superuser selection, collections, and records.
- Added `pbdash -repl` for explicit access to the legacy REPL flow now that the default entrypoint opens the TUI.

### Changed
- Made bare `pbdash` launch the full-screen navigator TUI instead of the REPL.
- Changed `api records --view auto|tui` to reuse the navigator-based TUI when a TTY is available.
- Reserved `-ui` for the future web UI and changed its current behavior to return an "under development" message.

## [0.4.0] - 2026-03-09

### Changed
- Rebranded project name to `PocketBase Dash` and renamed CLI binary/command to `pbdash`.
- Renamed Homebrew formula to `pbdash` and updated release artifacts/repo paths to `jiseop121/pbdash`.
- Updated help text, prompts, build/install commands, and docs to use `pbdash`.

### Breaking
- Removed `pbviewer` command compatibility. Use `pbdash`.
- Replaced `PBVIEWER_HOME` with `PBDASH_HOME`.
- Replaced `PBVIEWER_SUPERUSER_KEY_B64` with `PBDASH_SUPERUSER_KEY_B64`.
- Changed default data directory from `~/.pbviewer` to `~/.pbdash`.

## [0.3.0] - 2026-03-02

### Added
- Added interactive REPL line editing with tab completion and command history.
- Added `context` commands (`show`, `use`, `save`, `clear`, `unsave`) to reuse db/superuser targets.
- Added full-screen `api records` TUI view with keyboard navigation and detail panel.

### Changed
- Added `api records --view auto|tui|table` and made `auto` prefer TUI in interactive REPL TTY mode.
- Added filter/sort/column selection interactions inside TUI with server-side re-query.
- Added per-target auth token cache and one-time re-auth retry on 401 responses.
- Increased source-build baseline to Go 1.25+.

## [0.2.2] - 2026-03-02

### Changed
- Renamed CLI binary from `pbmulti` to `pbviewer` across command surface, docs, and release scripts.
- Updated runtime/script behavior to continue after per-command failures and return the last non-zero error code.

### Breaking
- Replaced `PBMULTI_HOME` with `PBVIEWER_HOME`.
- Replaced `PBMULTI_SUPERUSER_KEY_B64` with `PBVIEWER_SUPERUSER_KEY_B64`.

## [0.2.1] - 2026-03-02

### Added
- Added automated GitHub Release notes workflow on `v*` tag push.
- Added `make release-tag VERSION=x.y.z` command for release tagging.

## [0.2.0] - 2026-03-02

### Added
- Implemented Track 1 CLI runtime and command surface (`db`, `superuser`, `api`).
- Added deterministic E2E smoke test flow against a real PocketBase instance.
- Added MIT License.

### Changed
- Hardened endpoint handling and superuser credential storage.
- Improved command help output and developer guidance.

### Removed
- Untracked internal-only development assets (`docs/`, `preview/`, `styles/`) from Git.

## [0.1.0] - 2026-03-01

### Added
- Initial `pbviewer` CLI baseline and command parser behavior.
