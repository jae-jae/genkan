# Stable `data-testid` hooks

`<id>` = the 12-char object id. Everything is plain `data-testid`
(Playwright: `page.getByTestId(...)`, or `[data-testid=...]`).

## Auth / app shell
| testid | element |
|---|---|
| `login-form`, `login-password`, `login-submit`, `auth-error` | login screen |
| `setup-form`, `setup-password`, `setup-confirm`, `setup-submit` | first-run setup (error also `auth-error`) |
| `login-back` | "back to start page" (guest who opened the login screen) |
| `login-btn` | "Log in" item in the main menu (guest mode only; the only item a guest sees) |
| `logout-btn` | "Sign out" item in the main menu (admin) |
| `retry-btn` | shown when bootstrap fails |
| `wallpaper` | wallpaper root; attr `data-wallpaper` = current value (`preset:dusk` by default, `upload:x.jpg`) |
| `toast-container`, `toast` | toasts; `toast` has `data-kind` = `info`/`error`/`success` |

## Top bar: workspace dropdown (top-left) and main menu (top-right)
Both are glass dropdowns: trigger button `aria-haspopup="menu"` + `aria-expanded`; the menu element only exists while open
(`role=menu`). Esc / outside click / selection close it (focus returns to the trigger); ArrowUp/Down/Home/End move, Enter selects.

| testid | element |
|---|---|
| `ws-menu-btn` | workspace capsule (current Lucide icon + name + chevron); attr `data-ws-name` = current workspace name |
| `ws-menu` | the open workspace menu |
| `ws-item-<id>` | workspace row (`role=menuitemradio`, `aria-checked` = current, `data-ws-name`; a `1`-`9` shortcut hint is shown) |
| `ws-up-<id>`, `ws-down-<id>` | move up / down (edit mode only; `aria-disabled` at the ends; workspaces are reordered with these, not by dragging) |
| `ws-edit-<id>` | pencil: opens the workspace editor (edit mode only; right-click on a row does the same) |
| `ws-add` | "New workspace" (admin, ALWAYS present: not only in edit mode) |
| `ws-manage` | "Manage workspaces…" (admin, last item; opens Settings → 内容 tab) |
| `edit-toggle` | edit mode toggle, leftmost of the top-right group (`aria-pressed`; admin only) |
| `plugins-btn` | plugins button (puzzle icon, admin only): opens Settings on the Plugins tab; between the edit toggle and the main menu button (replaces the former AI icon button) |
| `update-btn` | update button (circle-arrow-up icon, admin only), immediately left of `plugins-btn`; only present when `GET /api/update` says `available && latest != dismissed`; attr `data-version` = latest; opens the update panel (`update-modal`) |
| `menu-btn` | main menu button (sliders icon) |
| `main-menu` | the open main menu |
| `sort-control` | the "Sort" `role=group` inside the main menu (admin only) |
| `sort-frequency`, `sort-recent`, `sort-custom` | sort items (`role=menuitemradio`, `aria-checked`) |
| `ai-btn` | "AI" item of the main menu (admin; was a top-bar icon button before v2): opens Settings on the AI tab; sits above `settings-btn` |
| `settings-btn`, `logout-btn` | settings / sign out items (admin); guests get `login-btn` only |
| `clock` | clock block |

## Search
`search-input`, `search-results` (dropdown, `role=listbox`), `search-result` (one per hit,
attr `data-link-id`, `aria-selected` marks the keyboard selection), `search-web` ("search the web" row,
always last and the only row when nothing matches).
Plugin search groups sit between the link hits and `search-web`: `search-plugin-group` (attr `data-plugin`, `role=group`, header = plugin name),
`plugin-search-result` (attr `data-plugin`, `data-copy="1"` for copy-only results, `aria-selected`; Enter opens `url` or copies `copy` and shows a toast).
They take part in ArrowUp/Down selection. Requests (`GET /api/plugins/search?q=`) are debounced 250 ms and only sent while an enabled plugin has `search`.
Shortcuts: `/`, `Ctrl/Cmd+K` focus, `ArrowUp/Down`, `Enter`, `Esc`, digits `1-9` switch workspace (the dropdown shows the hint).

## Board
| testid | element |
|---|---|
| `board` | main area (`data-editing="1"` in edit mode) |
| `empty-state`, `empty-links`, `empty-add-link`, `empty-mcp` | `empty-state` when workspace has neither links nor visible widgets; `empty-links` (admin only, compact row) when it has widgets but no links |
| `section-pinned` | pinned row at the top, NO heading (shown if any pinned link, or in edit mode). The `section-pinned-title` testid no longer exists |
| `category-<id>` (+ `category-<id>-title`) | category section (`h2` is the title) |
| `category-uncategorized` | uncategorized section (title only shown when categories/pinned exist) |
| `link-<id>` | link capsule in its category / uncategorized section (`<a>` in normal mode; `<div>` in edit mode; attr `data-link-id`) |
| `pin-link-<id>` | the SAME link's capsule in the pinned row (pinned links appear in both places; every testid of the pinned copy has a `pin-` prefix so ids stay unique: `pin-health-<id>`, `pin-link-edit-<id>`, `pin-link-delete-<id>`) |
| `health-<id>` (`pin-health-<id>` in the pinned row) | health dot, attr `data-status` = `up`/`down`/`unknown` (only rendered if `health_check`) |
| `link-edit-<id>`, `link-delete-<id>` | small buttons on a capsule (edit mode; `pin-` prefixed in the pinned row) |
| `pinned-add-link`, `category-add-link-<id>`, `uncat-add-link` | "+" capsule at the end of a section (edit mode) |
| `new-category-btn` | new category (edit mode; the only thing in the board toolbar) |
| `category-handle-<id>`, `category-rename-<id>`, `category-delete-<id>` | category tools (edit mode) |

Capsule layout: one category per row (full width). A link with a description renders `.cap-desc` (second line); sections
containing any description use taller capsules.
Drag & drop semantics: dropping a category capsule on the pinned row pins it (PATCH `pinned:true`, then reorder `__pinned`);
reordering inside the pinned row only reorders `__pinned` (`pin_sort`); dragging a pinned-row capsule into a category does nothing.

Drag & drop: pointer events (mouse: >5px move; touch: ~260ms long press). Items carry
`data-dnd-kind` (`link`/`category`) + `data-dnd-item=<id>`; link containers carry
`data-dnd-container` (`pinned`, `uncat` or the category id). A pinned link has TWO elements with the same `data-dnd-item`. Category drag starts on `category-handle-<id>`.
Use `page.mouse.down/move(steps)/up`. First drag while sort mode != custom switches to custom and shows a toast.

## Modals
All modals: `modal-close` (X) ; Esc closes.
| modal testid | fields / buttons |
|---|---|
| `link-modal` | `link-url`, `link-title`, `link-desc`, `link-workspace`, `link-category` (selects), `icon-mode` + `icon-mode-auto/emoji/lucide/upload/url/letter`, `link-icon-emoji`, Lucide picker (mode `lucide`, the shared `IconPicker`): `link-icon-lucide` (the `role=radiogroup` grid, attr `data-value=lucide:<name>` or empty), `link-icon-lucide-<name>` (one `role=radio` per name, `aria-checked`), `link-icon-lucide-search`; the preview tile and capsules draw the glyph as `svg[data-icon=<name>]` inside `.ico-lucide`, `link-icon-file` (file input), `link-icon-url`, `link-refresh-icon`, `link-pinned` (switch, `aria-checked`), `link-health` (switch), `link-save`, `link-cancel` |
| `category-modal` | `category-name`, `category-save`, `category-cancel` |
| `workspace-modal` | `ws-name`, icon picker: `ws-icon` (the `role=radiogroup` grid, attr `data-value=lucide:<name>`), `ws-icon-<name>` (one `role=radio` button per Lucide name, `aria-checked`), `ws-icon-search` (filter input), `ws-icon-preview`; wallpaper gallery (below); `ws-save`, `ws-cancel`, `ws-delete` (edit only). The old emoji text input `ws-icon` is gone |
| `confirm-modal` | `confirm-ok`, `confirm-cancel`, `confirm-checkbox` (category delete: "also delete links") |
| `settings-modal` | tabs `settings-tab-general/appearance/content/plugins/ai/security/data/about` (order as listed; `mcp` was renamed `ai`), panel `settings-panel-<tab>` |

Stacked modals: editors / confirms opened from inside Settings (content manager, gallery delete) sit on top of Settings; closing them
returns to Settings on the same tab.

Wallpaper gallery (`wp-picker`; Settings → 外观 and the workspace editor): `wp-presets`, `wp-preset-aurora|dusk|ocean|forest|sakura|graphite`
(`aria-pressed`), `wp-gallery` (my gallery grid, also a file drop target), `gallery-item-<file>` (`data-value=upload:<file>`, `aria-pressed`),
`gallery-delete-<file>` (Settings only; opens `confirm-modal`; visible on hover/focus, always on touch), `wp-upload` (tile `<label>`),
`wp-upload-input` (`multiple` file input), `wp-upload-progress` (`done/total` while uploading), `wp-apply-all` (Settings → 外观). Plugin sources (enabled plugins only): grid `wp-plugins`, tile `wp-plugin-<pluginId>-<sourceId>` (`data-value=plugin:<id>/<source>`, `aria-pressed`).
The wallpaper root keeps `data-wallpaper=plugin:<id>/<source>`; the plugin's credit shows as `wallpaper-credit` (bottom-left; absent for presets / uploads / when falling back to the default).
Uploading exactly one file also applies it; several files only add them to the gallery. `wp-current-upload` was removed.

## Context menus (`role=menu`, closes on Esc / outside press / scroll / resize; ArrowUp/Down/Home/End; first item focused on open)
| testid | element |
|---|---|
| `ctx-menu-page` | right-click on the page background (not on inputs / text selections / capsules) |
| `ctx-new-link`, `ctx-new-category`, `ctx-add-widget` (opens `widget-modal`), `ctx-wallpaper` (→ Settings 外观), `ctx-edit-mode` (`menuitemcheckbox`, `aria-checked`), `ctx-ai` (→ Settings AI), `ctx-settings` | admin items of the page menu |
| `ctx-login` | the only item a guest gets on the page menu |
| `ctx-menu-link` | right-click on a capsule (desktop popup) / long-press ≈500 ms on touch (bottom sheet at ≤640px, which has no focused item); long-press does not navigate; in edit mode touch long-press is drag |
| `ctx-open` (same tab), `ctx-open-new`, `ctx-copy-link` | everyone |
| `ctx-edit`, `ctx-pin` (label 收藏 / 取消收藏), `ctx-delete` (opens `confirm-modal`) | admin only |

## Settings panels
- General: `set-title`, `set-lang` (`auto`/`zh`/`en`; default `auto`), `set-clock`, `set-newtab` (switches), `set-engine`, `set-sort`, `set-health`
  (text inputs commit on change/blur/Enter).
- Security: `set-guest` (switch), `pw-old`, `pw-new`, `pw-save`, `pw-error`.
- AI (`settings-tab-ai`, panel `settings-panel-ai`): `token-card`, `token-value` (attr `data-masked` = `1`/`0`; masked text is
  `gk_••••••••…last4`), `token-toggle` (show/hide, `aria-pressed`), `token-copy`, `token-regenerate` (icon button, aria-label only) →
  inline `token-confirm` with `token-regenerate-confirm` / `token-regenerate-cancel`, `mcp-warning` (the single amber warning line).
  Connect: `connect-tabs` (`role=tablist`), `connect-skill|mcp` (`role=tab`, `aria-selected`; only the selected pane is rendered),
  panes `pane-skill|mcp`. Skill pane (prompt first): `skill-prompt` (the ready-to-paste setup prompt, wrapping `<pre>`; collapsed to a 3-line preview by default, `data-collapsed="true"`) + `skill-prompt-toggle` (expand/collapse, `aria-expanded`) + `copy-skill-prompt` (always copies the full prompt). MCP pane:
  `mcp-command` + `copy-mcp-command` (Claude Code) and `mcp-json` + `copy-mcp-json` (generic client). Prompt and snippets are masked
  while the token is masked; copy buttons (icon-only, check for 1.5 s) always copy the real value. Below it a quiet manual-install row `skill-manual` with the package download link `skill-download` (`<a href=/api/skill download>`; the zip contains the token).
  NOTE: `mcp-command`/`mcp-json` only exist while the MCP pane is selected (default pane is Skill).
- Content (`settings-tab-content`): `content-manager`, `cm-search` (+ `cm-search-clear`), `cm-results` / `cm-result-<linkId>` / `cm-no-results`
  (cross-workspace search, rows show `workspace › category`), workspace list `cm-ws-list`, `cm-ws-<id>` (select; `aria-current`), `cm-ws-add`;
  selected workspace: `cm-ws-title`, `cm-ws-edit`, `cm-ws-up`, `cm-ws-down`, `cm-ws-delete`, `cm-cat-add`, `cm-link-add`;
  category groups `cm-cat-<id|uncat>` with `cm-toggle-<id|uncat>` (`aria-expanded`), `cm-cat-rename-<id>`, `cm-cat-up-<id>`, `cm-cat-down-<id>`,
  `cm-cat-delete-<id>`, `cm-add-link-<id|uncat>`; link rows `cm-link-<id>` with `cm-pin-<id>` (star, `aria-pressed`), `cm-link-edit-<id>`,
  `cm-link-delete-<id>`. Edit / delete actions open the usual modals (`link-modal`, `category-modal`, `workspace-modal`, `confirm-modal`) over Settings.
- Data: `export-plugin-data-chk` (checkbox in `export-plugin-data`, off by default; checked = `export-btn` links to `/api/export?plugin_data=1`) with `export-plugin-data-hint`, `export-btn` (`<a href=/api/export download>`), `import-mode`, `import-mode-merge`, `import-mode-replace`,
  `import-file` (file input), `import-btn`.
- About: `about-version` (server build version from `/api/bootstrap` `server_version`; `dev` for unversioned builds), `about-revision` (data revision), `about-github` (link to the repo, `target=_blank`).
  Update section `update-about` (docs/UPDATES.md §7; only rendered once `GET /api/update` answered): `set-update-check` (switch bound to settings `update_check`; hidden for dev builds, shown off + hint when `env_disabled`),
  `update-check-now` (button; disabled for dev / env-disabled / while checking; the "last checked" time is its row hint), `update-error` (last check error), `update-latest` (latest version, inside the primary
  `update-open-changelog` button which opens the panel; `update-open-changelog` is also a plain "View changes" button when nothing is newer), `update-uptodate` (current version, shown when nothing is newer),
  `update-dev-note` (development build notice), `update-rolled-back` + `update-rolled-back-dismiss` (the notice after an automatic rollback; dismiss POSTs `/api/update/dismiss {rolled_back:true}`).
- Update panel `update-modal` (lazy chunk; opened from `update-btn` or `update-open-changelog`; `aria-label` "Update Genkan"): `update-summary`, `update-releases` > `update-release` (attr `data-version`; newest first)
  with `update-release-version`, `update-release-date`, `update-release-link` (GitHub, `target=_blank rel="noopener noreferrer"`), `update-notes` (safe markdown subset rendered as DOM nodes; only http(s) links become `<a>`);
  footer `update-skip` (POST dismiss `{version}`, closes the panel) and `update-apply` (hidden when `apply.supported` is false). `update-apply` opens the confirm view `update-confirm-box` with `update-confirm` and `update-confirm-cancel`.
  Unsupported installs: `update-unsupported` (reason text) and `update-commands` (the `docker compose pull && docker compose up -d` block, text in `update-commands-text`, button `update-commands-copy`).
  While updating: `update-progress` (attr `data-phase` = downloading / verifying / installing / restarting / failed), `update-phase`, `update-percent`; on failure or after the 3 minute timeout `update-failed`, `update-reload`, `update-progress-close`.
  A failed job (`job.phase = failed`) also shows `update-failed` above the release list. Errors from `POST /api/update/apply` show as `update-failed` too.

## Behaviours worth knowing
- Every `<svg>` icon carries `data-icon=<lucide name>` (e.g. `svg[data-icon="house"]`), so tests can tell which icon is drawn.
- The content manager's search text lives in a store signal (`cmQuery`), so it survives the editors stacked on top of Settings.
- Language: `localStorage['genkan.lang']` (`zh`|`en`), default from `navigator.language`. Current workspace: `localStorage['genkan.ws']`.
- Menus and `toggleEdit`/`openSettings`-style helpers live in `e2e/helpers.ts` (`openWsMenu`, `switchWs`, `openMainMenu`, `mainMenuItem`, `openSettings`, `setSort`, `expectSort`).
- Link capsules are real anchors (`href`, `target=_blank` when `open_in_new_tab`), click sends `navigator.sendBeacon(/api/links/<id>/click)` (admin only).
- Keyboard-opened results use `window.open(url,'_blank','noopener')` (or `location.assign` if `open_in_new_tab=false`).

## Plugins and widgets (docs/PLUGINS.md)
**Settings → Plugins** (`settings-tab-plugins`, panel root `plugins-tab`): `plugin-add-btn`, `plugin-empty` / `plugin-empty-add`, list `plugin-list`.
Row `plugin-row` (attrs `data-plugin-id`, `data-enabled=1|0`) contains `plugin-name`, `plugin-badge` (attr `data-kind=wallpaper|widget|search|schedule`),
`plugin-error` (last error), `plugin-toggle` (switch, `aria-checked`), `plugin-config-btn`, `plugin-data-btn` (opens `plugin-data-modal`: `plugin-data-usage` (attrs `data-size`, `data-limit`, bytes), `plugin-data-list` > `plugin-data-row` (attrs `data-key`, `data-instance`) with `plugin-data-toggle`, `plugin-data-instance` (badge), `plugin-data-size`, `plugin-data-delete`, `plugin-data-value` (pretty JSON when expanded), `plugin-data-empty`; footer `plugin-data-clear` > `plugin-data-confirm` (`plugin-data-clear-cancel` / `plugin-data-clear-yes`), `plugin-data-close`), `plugin-logs-btn` (`aria-pressed`, one panel open at a time),
`plugin-update` (only with `source_url`: re-installs from it), `plugin-delete` (opens `confirm-modal`).
Config panel `plugin-config-panel`: generated fields `plugin-cfg-<key>` (switch for boolean; secret: `data-set=1|0`, `plugin-cfg-secret-clear-<key>` toggles "clear"), inline errors `plugin-cfg-error-<key>`,
`plugin-config-save`, `plugin-permissions` (hosts, `*` has the warning style). Logs panel `plugin-logs-panel` with `plugin-logs` (`<pre>`) and `plugin-logs-refresh`.
Secrets: the input is empty; blank = keep (sent as `""`), "clear" sends `null`.

**Add plugin** (`plugin-add`): `plugin-add-back`, tabs `plugin-add-tab-catalog|market|url|source` in that order (group `plugin-add-tabs`).
Catalog `plugin-catalog` with `plugin-catalog-item` (attrs `data-plugin-id`, `data-installed`) + `plugin-catalog-install` (disabled when installed) + `plugin-catalog-source` (small `code` icon button right after the version number; opens `plugin-catalog-source-modal`, see below).
URL: `plugin-url-input`, `plugin-url-install`. Source: `plugin-source-input` (textarea), `plugin-source-lang` (`js`/`ts`), `plugin-source-install`.

**Install flow** (permission confirmation): every install is POSTed with `enable:false`, so no plugin code runs before review. If the manifest asks for
fetch hosts, `links` access or has `url` fields with `allowFetch`, the `plugin-perm-modal` (stacked over Settings) lists them:
`plugin-perms`, `plugin-perm-host` (one per host), `plugin-perm-any` (the `*` entry, warning style), `plugin-perm-urlfields`, `plugin-perm-links` (`data-level=read|write`);
`plugin-perm-allow` PATCHes `enabled:true`, `plugin-perm-cancel` leaves it installed but disabled. Plugins requesting nothing (e.g. calculator) are enabled immediately with a toast,
and so is an update of an enabled plugin whose permissions did not change. After enabling a plugin with required settings its config panel opens.

**Source editor / preview / Develop with AI / Third-party** (docs/PLUGINS.md §11.2-11.4; all lazy chunks):
- Row button `plugin-source-btn` opens `plugin-source-modal` (stacked over Settings): `plugin-source-editor` (transparent textarea over the highlighted `<pre class="ce-hl">` whose `<span class="h-k|h-s|h-e|h-c|h-n|h-r|h-l|h-p|h-f|h-y|h-o">` tokens colour the code; `plugin-source-editor-wrap` is the box; line gutter `.ce-gut`; Tab = 2 spaces; Ctrl/Cmd+S saves; `plugin-source-editor-errline` is the red band when an error has `line:col`),
  `plugin-source-lang` (js/ts), `plugin-source-error` (+ `plugin-source-goto`), `plugin-source-loaderror` (the source could not be loaded), `plugin-source-permnote`, `plugin-source-state` (`data-dirty=1|0`), `plugin-source-save`, `plugin-source-close`;
  closing with unsaved changes shows `plugin-source-confirm` with `plugin-source-keep` / `plugin-source-discard`. The test panel `plugin-test-panel` is ALWAYS visible, above the editor (no toggle; on phone width the instance / params / settings fields fold into a `<details class="tp-more">`):
  `plugin-test-hook`, `plugin-test-target`, `plugin-test-query`, `plugin-test-action`, `plugin-test-params`, `plugin-test-instance`, `plugin-test-config`, `plugin-test-run` (becomes "Save & run" when dirty),
  `plugin-test-localerror`, result `plugin-test-result` (`data-ok=1|0`) with `plugin-test-status`, `plugin-test-ms`, `plugin-test-error`, `plugin-test-json`, `plugin-test-logs`.
- `plugin-permchips`: the compact capability / permission chips of a plugin (install dialogs).
- Catalog source dialog: `plugin-catalog-source` (per catalog item) opens `plugin-catalog-source-modal` (via `POST /api/plugins/preview {catalog}`) with `plugin-catalog-source-info` (`-name`, `-version`, `-author`, `-desc`, `-caps` = capability badges, `plugin-perms`, `-config` list of `-config-field` rows with `data-key`, or `-config-none`), the highlighted read-only source `plugin-catalog-source-code` (textarea `readOnly`), `plugin-catalog-source-error`, `plugin-catalog-source-install` (disabled when installed) and `plugin-catalog-source-close`.
- Preview (nothing is installed): `plugin-url-preview`, `plugin-source-preview` (paste tab; "Check & preview"), market `market-plugin-preview`. All toggle a panel
  (`plugin-preview` / `market-preview`) with `*-name`, `*-error`, the permission list `plugin-perms` and the read-only source `*-code` (textarea `readOnly`). In the permission dialog the button is `plugin-perm-source-btn`, the source `plugin-perm-source`.
- Install flow decision: installs still POST with `enable:false` and the permission dialog is built from the *installed* manifest (preview is advisory; URL installs download again). `plugin-perm-none` is the "no permissions" row of `plugin-perms`.
- Develop with AI: `plugin-dev-ai-btn` (next to `plugin-add-btn`) opens `plugin-dev-modal` with `dev-step-1|2` (1 = install/update the Skill, 2 = copy the short prompt), `dev-open-ai` (switches to Settings -> AI), `dev-prompt` (`<pre>`, the short "use the Genkan Skill to develop a plugin" prompt; `dev-placeholder` is the requirement placeholder), `dev-copy` / `dev-copy-btn` (copy + toast), `plugin-dev-close`.
- Third-party: add tab `plugin-add-tab-market` -> `plugin-market` with `market-warning`, `market-search`, sort `market-sort-stars|updated` (`aria-pressed`), `market-error` + `market-retry`, `market-loading`, `market-empty`,
  `market-list` of `market-repo` (attr `data-repo`, `data-open`) with `market-repo-name`, `market-repo-stars`, `market-repo-updated`, `market-repo-link`, `market-repo-toggle` ("View plugins"), `market-more` (load more), `market-clear-cache` ("Clear cache": `POST /api/plugins/market/cache/clear`, then refetches the current search and every expanded repo, then a success toast).
  Expanded: `market-scan` (or `market-scan-loading` / `market-scan-error` / `market-scan-empty`) with `market-plugin` rows (attrs `data-path`, `data-installed`, `data-valid`): `market-plugin-check`, `market-plugin-name`, `market-plugin-error`, `market-plugin-installed`, `market-plugin-preview`;
  `market-select-all`, `market-install-selected`, `market-install-all`, progress `market-progress` (`data-finished`) with `market-progress-text` / `market-progress-summary` / `market-progress-failed` / `market-progress-dismiss`.
  Installing runs sequentially (`POST /api/plugins {url, enable:false}`) and then ONE `plugin-batch-modal`: `plugin-batch-list` of `plugin-perm-item` (attr `data-plugin-id`) each with `plugin-perm-check`, `plugin-perms`, `plugin-perm-source-btn`; `plugin-batch-allow` enables the ticked ones, `plugin-batch-cancel` leaves all disabled.

**Widget area** (`widget-area`, between the hero and `board`; absent when the workspace has no visible widget, unless admin edit mode; `data-editing=1` in edit mode):
`widget` (attrs `data-widget-id`, `data-plugin`, `data-widget`, `data-size=s|m|l`, `aria-busy`), `widget-title`, `widget-skeleton` (while the first load runs),
`widget-error` + `widget-retry`, `widget-refresh` (admin, hover). Instances of disabled plugins are hidden (edit mode: shown dashed with an error; no edit button).
Block testids: `widget-text`, `widget-stat`, `widget-stats`, `widget-list` / `widget-list-item`, `widget-kv`, `widget-progress`, `widget-image`, `widget-chart` (attr `data-kind=spark|bar|line`; line charts: `widget-line` (the `<svg>`), `widget-line-path`, `widget-chart-tip` (hover/touch tooltip, only while hovering), `widget-chart-empty`; axis labels are `svg text.wg-lc-t`, the y ones have `text-anchor=end`),
Media blocks (docs/PLUGINS.md 14): `widget-iframe-block` > `widget-iframe` (the `<iframe>`) + `widget-iframe-open` (hint link); `widget-iframe-blocked` replaces a same-origin frame; `widget-html`; `widget-video`; `widget-audio` (attr `data-state=paused|playing|error`) with `audio-toggle`, `audio-title`, `audio-seek`, `audio-time`, `audio-mute`;
`widget-slideshow` (attrs `data-index`, `data-count`, `data-fit`) with `widget-slide` (`data-active`) and `widget-slide-dot` (`aria-current`).
Interactive blocks (docs/PLUGINS.md 15; admin controls, visitors get a read-only view): `widget-input-form` > `widget-input` (text field; Enter or the button submits, blank is ignored; empties at once, disabled while the action runs, text restored on failure) + `widget-input-submit`;
list rows `widget-list-item` (attrs `data-item-id`, `data-checked=0|1`, `data-sort=1` when draggable; focusable then: Alt+Up/Down moves the row; long press then drag on touch) with `widget-check` (disabled for visitors; optimistic, rolled back + toast on error), `widget-item-title` (double-click, or a click in layout edit mode, renames) -> `widget-item-edit` (Enter saves, Esc cancels), `widget-item-action` (attr `data-action`; icon button with `aria-label` / `title`; visible on hover / focus, always on touch); `widget-list-empty` (the list's `empty` text);
`widget-markdown` (rendered; double-click edits) inside `.wg-md-wrap`, `widget-markdown-edit` (edit button, admin), `widget-markdown-input` (autosizing textarea; Ctrl/Cmd+Enter or blur saves, Esc cancels), `widget-markdown-placeholder`, `widget-md-check` (task checkbox, attr `data-line`; clickable for the admin). A card whose view has `tone` carries `data-tone=yellow|pink|blue|green|purple`; a view without a title that starts with a markdown block (a note) has no title bar (`data-bare=1`, except in layout edit mode).
`widget-row`, `widget-button` (admin only, attr `data-action`; calls the action endpoint, toasts the result, `refresh:true` forces a reload). A divider is a bare `hr.wg-hr`.
Layout (docs/PLUGINS.md 11.1): masonry grid, 6 / 4 / 2 / 1 columns (<=1100 / 700 / 480px), `grid-auto-flow: row dense`, 4px rows. The card `section[data-testid=widget]` sits in a cell `.wgi[data-wid=<id>]`
(the card plus the gap below it); the card also carries `data-w` (effective columns of 6) and `data-h` (fixed px, 0 = auto). Fixed height: `data-fixed=1`, the `.wg-body` scrolls inside.
Edit mode (admin): `widget-add` is the FIRST card of the area (dashed, `.wgi-add` spans the whole row: `grid-column: 1 / -1`, 52px tall); per card `widget-grip-<id>` (drag handle; arrow keys move the card one place, focus stays; a polite live region announces the new position),
`widget-edit-<id>`, `widget-more-<id>` (opens the widget context menu at the button), `widget-delete-<id>` (opens `confirm-modal`), `widget-resize-<id>` (bottom-right handle).
The old `widget-prev-<id>` / `widget-next-<id>` arrow buttons are gone. Drag: pointer events (mouse after 5px, touch after a 260ms long press; Esc cancels) on the whole card; while dragging the card stays as a dashed
placeholder (`.wgi[data-ph]`, area `data-dragging=1`), a ghost (`.dnd-ghost`) follows the pointer and the others re-flow; release POSTs `/api/widgets/reorder`.
Resize: columns snap horizontally, 8px steps vertically (80-1200), live preview with a size tip (`.wg-size-tip`, cell `data-resizing=1`), release PATCHes `{w,h}`; double-click = `h:0`;
keys on the handle: Left/Right = one column, Up/Down = 40px, Home/Delete = auto height. Links and buttons inside cards are inert in edit mode.
`ctx-menu-widget` (right-click on a card; long-press ~500ms on touch outside edit mode, bottom sheet at <=640px): `ctx-widget-refresh`, `ctx-widget-open` (only when the view has a `link`; opens a new tab);
admin only: `ctx-widget-config` (-> `widget-modal`; not for disabled plugins), `ctx-widget-size-s|m|l|full` (w = 2 / 3 / 4 / 6, `menuitemcheckbox` with `aria-checked`), `ctx-widget-height-auto` (`h:0`),
`ctx-widget-scope-ws` / `ctx-widget-scope-all` (PATCH `workspace_id` = current workspace / ''),
stack items: `ctx-widget-stack-join` (standalone card when >= 1 other visible card/stack exists; opens `widget-stack-join-modal` with target buttons `widget-stack-join-<targetLeadId>`), or for a stacked card: `ctx-widget-stack-manage` (opens `widget-stack-modal`), `ctx-widget-stack-remove` (unstack active slide), `ctx-widget-stack-dissolve`;
`ctx-widget-delete` (-> `confirm-modal`). Guests only get refresh + open link.
Data polling: each instance refetches at the widget's `refresh` seconds (min 30); paused while `document.hidden`, refetched on return when stale.

**Widget stacking**:
- Stack cell: `.wgi.wgi-stack[data-testid="widget-stack"]` (attrs `data-wid=<leadId>`, `data-stack-id=<stackId>`, `data-index`, `data-count`, `data-interval`, `data-w`, `data-h`, `role="region"`, `aria-roledescription="carousel"`).
- Drag-to-stack drop highlight: `.wgi[data-stack-target="1"]` when dragging over the center 50% zone (`25%..75%` x & y); outer 25% edges reorder without stacking, once the pointer rests there (~0.2 s) or drops.
- Slides: `.wg-stack-slide` (`data-active="1"` on the active slide, `aria-hidden="true"` on inactive slides), each containing `<section data-testid="widget" data-widget-id="<id>" ...>`.
- Carousel navigation: `widget-stack-dots` containing `widget-stack-dot` buttons (attr `data-index`, `aria-current="true"` on active), keyboard `ArrowLeft`/`ArrowRight` when focused, and horizontal pointer swipe without activating links inside cards; hidden slides defer `/api/widgets/{id}/data` until first shown.
- Edit mode controls on a stack: active slide controls `widget-edit-<activeId>`, `widget-more-<activeId>`, `widget-delete-<activeId>`, `widget-grip-<activeId>`, stack manage button `widget-stack-manage-<stackId>`, and shared resize handle `widget-resize-<stackId>`.
- Manage Stack modal (`widget-stack-modal`): per-slide row `widget-stack-item-<id>` with `widget-stack-up-<id>`, `widget-stack-down-<id>`, `widget-stack-unstack-<id>`; autoplay select `widget-stack-interval` (`0`, `5`, `10`, `15`, `30`, `60` seconds); `widget-stack-dissolve` and `widget-stack-close`.
- Join Stack modal (`widget-stack-join-modal`): lists candidate standalone cards and stacks as `widget-stack-join-<targetLeadId>`.

`widget-modal` (class `modal-wgp`, `pick` while choosing; fixed height, only the list scrolls): picker `widget-picker` (docs/PLUGINS.md 15.5) = `widget-search` (autofocus; Enter picks the first match; matches widget / plugin names in every language, descriptions and ids, case-insensitive) + `widget-pick-list` (the scroll area) with groups `widget-group-installed` (widgets of enabled plugins, `data-state=enabled`), `widget-group-disabled` (`data-state=disabled`) and `widget-group-new` = built-in catalog plugins that are not installed, `data-state=available`) holding the cards `widget-pick-<pluginId>-<widgetId>` (attrs `data-state=enabled|disabled|available`, `aria-busy` while enabling / installing; 3 columns, 2 at <=520px) and, on disabled / not-installed cards, the badge `widget-badge-<pluginId>-<widgetId>` ("Disabled" / "Not installed", "Enabling…" / "Installing…" while busy). Picking a disabled card PATCHes `enabled:true` after SSH permission review when needed. A not-installed card POSTs `/api/plugins {catalog, enable:false}`, reviews SSH permission when requested, then PATCHes `enabled:true`; the form opens after activation (a failure toasts and stays). `widget-search-empty` = no card matches the search; `widget-none` + `widget-open-plugins` = nothing at all to pick (nothing installed and the catalog offers no widget / is unreachable) -> form `widget-form`:
`widget-cfg-<key>` fields (+ `widget-cfg-error-<key>`, `widget-cfg-secret-clear-<key>`), `widget-workspace` (select; empty value = all workspaces), `widget-back`, `widget-cancel`, `widget-save`.

### Native SSH configuration

- `plugin-perm-ssh`: SSH resource-collection permission warning, included in install/update permission review.
- Existing `<pre>-<key>` and `<pre>-secret-clear-<key>` config hooks also cover `secret` fields with `multiline: true`; the input is a textarea and saved values remain blank.

- `widget-ssh-permission`, `widget-ssh-cancel`, `widget-ssh-allow`: the widget picker reviews SSH permission before enabling a disabled or newly installed SSH plugin. Cancel keeps it disabled.
