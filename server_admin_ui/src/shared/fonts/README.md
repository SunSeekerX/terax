# 本地字体资源

字体随前端静态资源发布,运行时不访问字体 CDN。字体下拉框由 `shared/libs/display_preferences.js` 维护;全局代码字体默认 Maple Mono,默认字重 500。

| 字体 | 来源及授权 | 字重 |
| --- | --- | --- |
| Maple Mono | [官方 v7.9](https://github.com/subframe7536/maple-font/releases/tag/v7.9),目录内 OFL.txt | 正体/斜体 100-800 |
| JetBrains Mono | [官方项目](https://github.com/JetBrains/JetBrainsMono),Google Fonts 官方 WOFF2,目录内 OFL.txt | 100-800 |
| Varela Round | [Google Fonts](https://fonts.google.com/specimen/Varela+Round),目录内 OFL.txt | 原生仅 400 |
| Quicksand | [Google Fonts](https://fonts.google.com/specimen/Quicksand),目录内 OFL.txt | 300-700 |
| Nunito | [Google Fonts](https://fonts.google.com/specimen/Nunito),目录内 OFL.txt | 200-900 |
| Inter | [官方项目](https://github.com/rsms/inter),目录内 OFL.txt | 正体/斜体 100-900 |

各新增字体的 `sources.json` 保存原始文件链接、字节数及 SHA-256。Google Fonts 子集按原始 unicode-range 声明加载。Maple Mono、JetBrains Mono 的等宽特性只针对它们覆盖的字形;中文沿用设备本地字体,未捆绑大型 CN 字体包。

界面字体与代码字体均可在现有“显示设置”中选择。已经明确选择的字体/字重保留;“跟随主题”中的代码字体跟随新的默认值。编辑器沿用同一字体及字重配置。
