# Third-Party Notices and Licenses

TeraX incorporates or adapts open-source software, icons, and fonts from the following third-party projects. We gratefully acknowledge their authors and contributors.

## Admin Console Scaffold & SVG Icons

- **RuoYi-Vue3** (https://github.com/yangzongzhuan/RuoYi-Vue3) — MIT License
  - Parts of the `/admin` console layout structure, RBAC permission patterns, and SVG icon assets under `server_admin_ui/src/admin/components/svg_icon/svg/` are adapted from RuoYi-Vue3 and its upstream predecessor `vue-element-admin`.
- **vue-element-admin** (https://github.com/PanJiaChen/vue-element-admin) — MIT License
  - Copyright (c) 2017-present PanJiaChen. Portions of admin layout components and UI icons derive from `vue-element-admin`.

## Bundled Fonts (`server_admin_ui/src/shared/fonts/`)

All bundled web fonts are distributed under the **SIL Open Font License 1.1** (`OFL.txt` is included inside each font's directory):

| Font Family | Author / Source | License | License File |
| :--- | :--- | :--- | :--- |
| Inter | Rasmus Andersson (https://rsms.me/inter/) | SIL OFL 1.1 | `server_admin_ui/src/shared/fonts/inter/OFL.txt` |
| Maple Mono | subframe7536 (https://github.com/subframe7536/maple-font) | SIL OFL 1.1 | `server_admin_ui/src/shared/fonts/maple_mono/OFL.txt` |
| JetBrains Mono | JetBrains s.r.o. (https://github.com/JetBrains/JetBrainsMono) | SIL OFL 1.1 | `server_admin_ui/src/shared/fonts/jetbrains_mono/OFL.txt` |
| Varela Round | Admix Designs / Google Fonts | SIL OFL 1.1 | `server_admin_ui/src/shared/fonts/varela_round/OFL.txt` |
| Quicksand | Andrew Paglinawan / Google Fonts | SIL OFL 1.1 | `server_admin_ui/src/shared/fonts/quicksand/OFL.txt` |
| Nunito | Vernon Adams, Cyreal, Jacques Le Bailly / Google Fonts | SIL OFL 1.1 | `server_admin_ui/src/shared/fonts/nunito/OFL.txt` |

## Major Runtime Dependencies

### Go Backend (`server_go/go.mod`)
- `gin-gonic/gin` — MIT License
- `gorm.io/gorm` & `gorm.io/driver/mysql` — MIT License
- `redis/go-redis` — BSD-2-Clause License
- `ClickHouse/clickhouse-go/v2` — Apache-2.0 License
- `golang-jwt/jwt/v5` — MIT License
- `klauspost/compress` (Zstandard) — BSD-3-Clause / Apache-2.0 License
- `aws/aws-sdk-go-v2` — Apache-2.0 License
- `mojocn/base64Captcha` — Apache-2.0 License
- `spf13/viper` — MIT License
- `uber-go/zap` — MIT License
- `robfig/cron/v3` — MIT License

### Web Frontend (`server_admin_ui/package.json`)
- `vue`, `vue-router`, `pinia`, `vite`, `@vitejs/plugin-vue` — MIT License
- `element-plus`, `@element-plus/icons-vue` — MIT License
- `echarts` — Apache-2.0 License
- `three` — MIT License
- `dompurify` — Apache-2.0 / MPL-2.0 Dual License
- `quill` — BSD-3-Clause License
- `@tanstack/vue-virtual` — MIT License
- `unocss` — MIT License
- `@iconify/vue`, `@iconify-json/lucide`, `@iconify-json/tabler` — MIT / ISC Licenses

### Flutter Mobile App (`mobile_app/pubspec.yaml`)
- `flutter` SDK & `material` — BSD-3-Clause License
- `http`, `shared_preferences`, `sqflite`, `path` — BSD-3-Clause / MIT Licenses

For the complete transitive dependency tree and exact versions, see `server_go/go.mod`, `server_admin_ui/pnpm-lock.yaml`, and `mobile_app/pubspec.lock`.
