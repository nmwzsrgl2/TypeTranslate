# TypeTranslate（打字翻译）

在任意可输入文字的窗口里选中文字，按 `Alt+Q` 即可自动识别中英并原位替换：含汉字按“中 → 英”翻译，否则按“英 → 中”翻译。单个词命中本地 4000 词库时不联网，句子或未收录词调用 OpenAI 兼容的大模型接口。没有选中文字时静默不处理，不弹出输入框。

界面采用磨砂透明玻璃风格（Windows Acrylic 背景模糊 + 自绘圆角控件 + 统一字体）。新增统计小面板，可查看 Token 消耗量、按自定义单价估算的花费，以及仅保存在内存中的最近 20 条翻译记录。

**下载**：前往 [Releases](https://github.com/nmwzsrgl2/TypeTranslate/releases) 获取 `TypeTranslate-Setup-1.0.1.exe` 安装程序或 `TypeTranslate-1.0.1.zip` 项目压缩包。

> 发行文件位于 `output/`（不纳入仓库）：安装程序 `TypeTranslate-Setup-1.0.1.exe`（约 4.0 MB）；绿色版单文件 `TypeTranslate-dev.exe`。

## 界面预览

设置窗口：

![设置窗口](docs/settings-window.png)

统计面板：

![统计面板](docs/panel-window.png)

## 功能概览

- **全局快捷键**：默认 `Alt+Q`；设置中点击快捷键框后直接按新组合键录制（需包含 Ctrl / Alt / Shift / Win 之一）。
- **自动双向**：选中内容含汉字按“中 → 英”处理，否则按“英 → 中”处理。
- **划词翻译替换**：模拟 `Ctrl+C` 读取选区，译文通过剪贴板粘贴回原位置替换选区；对响应较慢的应用会自动重试一次复制；粘贴完成后在后台恢复原剪贴板文本。
- **无选区静默不处理**：没有选中文字，或所选内容不含中英文（如纯数字/符号）时不弹窗、不替换、不改动剪贴板。原“输入弹窗”功能已按需求移除。
- **本地词库优先**：内置 4000 条中英词条与 5664 个英文反查键；单个词命中词库时不联网、不消耗 Token。
- **句子走大模型**：带标点、多词、长句或词库未收录的内容调用 `{API 地址}/chat/completions`，并读取接口返回的 `usage` 统计 Token。
- **统计小面板**（托盘菜单打开）：显示总 Tokens、总花费（人民币 ¥，按可设置的每 100 万 Tokens 单价计算）、翻译次数统计，以及最近 20 条翻译记录（原文、译文、时间、词库/大模型、单条 Tokens 与费用）。
- **磨砂玻璃界面**：设置窗口与统计面板均为自绘磨砂玻璃风格——半透明圆角窗口叠加系统亚克力模糊、自绘圆角输入框/按钮/开关、统一使用 Microsoft YaHei UI 字体、去掉小字注解。
- **托盘常驻**：右键托盘图标可打开统计面板、设置、暂停/启用快捷键、切换开机自启动、退出；双击托盘图标打开设置。
- **开机自启动**：写入当前用户注册表 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`，可在设置或托盘菜单开关，默认关闭。
- **单实例**：重复启动会退出新进程，并唤起已运行实例的设置窗口。
- **隐私**：不保存翻译内容与历史到磁盘；统计数字与最近 20 条记录只在内存中保存，退出程序即清空。本地配置文件只保存 6 项设置。

## 快速开始

### 安装（推荐）

1. 运行 `TypeTranslate-Setup-1.0.1.exe`。
2. 阅读并同意 Apache-2.0 许可协议，选择安装位置（默认 `%LOCALAPPDATA%\Programs\TypeTranslate`，按当前用户安装，无需管理员权限）。
3. 在“附加任务”页可选择“创建桌面快捷方式”和“开机时自动启动 TypeTranslate”（开机自启默认不勾选）。
4. 安装完成后勾选“运行 TypeTranslate”，首次启动会自动打开设置窗口。
5. 卸载：在 Windows“设置 → 应用 → 已安装的应用”中卸载 TypeTranslate，或运行开始菜单中的“卸载 TypeTranslate”。卸载会自动关闭正在运行的程序，并清理程序目录、快捷方式、开机自启项与卸载注册表项；`%APPDATA%\TypeTranslate\config.json` 中的配置会保留。

也可以直接运行绿色版 `output\TypeTranslate-dev.exe`，功能与安装版一致。

### 配置大模型接口

1. 填写：
   - **API 地址**：可填到 `/v1`，也可填完整 `/chat/completions` 地址；程序会自动补全：
     - DeepSeek：`https://api.deepseek.com` 或 `https://api.deepseek.com/v1`
     - OpenAI：`https://api.openai.com/v1`
     - 通义千问兼容模式：`https://dashscope.aliyuncs.com/compatible-mode/v1`
     - 本地 Ollama：`http://127.0.0.1:11434/v1`（API Key 可留空）
   - **API Key**：对应服务的密钥；无需鉴权的本地服务可留空。
   - **模型名称**：例如 `deepseek-chat`、`gpt-4o-mini`、`qwen-plus` 或本地模型名。
2. 点击“测试连接”，成功后点击“保存”。配置保存在 `%APPDATA%\TypeTranslate\config.json`。
3. 在任意输入框选中文字后按 `Alt+Q`。
4. 右键托盘图标选择“统计面板…”可查看 Token、花费与最近翻译记录；面板中可直接设置每 100 万 Tokens 的单价。

## 使用方式

### 划词翻译

1. 在任意应用中选中中文词/句（或英文词/句）。
2. 按 `Alt+Q`。
   - 命中本地词库的单个词：立即替换为译文（如 `苹果` → `apple`，`good morning` → `早上好`），不消耗 Token。
   - 句子、带标点内容或词库未收录内容：请求大模型，返回后替换选区。
3. 剪贴板在替换完成后自动恢复为替换前的文本内容（非文本剪贴板内容无法恢复，见“已知限制”）。
4. 没有选中文字、或所选内容不含中英文时：不弹窗、不替换、不改动剪贴板。

### 统计面板

1. 右键托盘图标 → “统计面板…”。面板为独立置顶小窗口，打开时位于鼠标附近，可以拖动顶部区域移动。
2. 面板内容：
   - **总 Tokens / 总花费**：本次运行内所有大模型翻译消耗的 Token 总数与估算费用。
   - **每百万 Tokens 单价**：人民币金额，点输入框修改，按 `Enter` 或点到别处即生效并写入配置。花费 = 总 Tokens × 单价 ÷ 1,000,000。
   - **共 N 次翻译 · 词库 X · 大模型 Y**：累计翻译次数与来源分布（不限于 20 条）。
   - **最近翻译列表**：最多 20 条，最新在上；每条显示原文、译文、时间、来源（词库 / 大模型）以及该条的 Token 与费用；记录较多时用鼠标滚轮滚动。
3. 点击右上角 × 或按 `Esc` 隐藏面板；程序继续在托盘运行，内存中的统计与记录保留到退出程序。

### 托盘菜单

- 统计面板…：打开/前置统计面板。
- 设置…：打开配置窗口。
- 暂停快捷键 / 启用快捷键：临时停用或恢复全局热键，不改变配置中的快捷键。
- 开机自动启动：切换并保存开机自启动状态。
- 退出：移除托盘图标并退出程序（内存统计随之清空）。

### 设置窗口

- 字段：API 地址、API Key（掩码显示）、模型名称、翻译快捷键、开机自动启动开关；底部为“测试连接”“保存”按钮，状态文字显示在按钮左侧。
- 快捷键录制：点击快捷键框后直接按新组合键；若只按了单个键或缺少修饰键，会提示并继续等待录制；按 `Esc` 退出录制。录制后点击“保存”生效。
- 输入操作：支持鼠标点选/拖拽选字、`Tab` / `Shift+Tab` 切换字段、`Ctrl+A` 全选、`Ctrl+C/X/V` 复制剪切粘贴、方向键 / `Home` / `End`、`Backspace` / `Delete`；`Enter` 保存，`Esc` 关闭。
- 两个窗口均为自绘磨砂玻璃界面，可拖动顶部区域移动。

## 翻译规则

| 输入 | 判定 | 处理方式 |
| --- | --- | --- |
| `苹果`、`人工智能` | 中文、单词/词条、命中词库 | 本地词库 → `apple`、`artificial intelligence`（0 Token） |
| `苹果。`、`今天天气很好。` | 含标点或长句 | 大模型翻译 |
| `量子纠缠` | 中文、词库未收录 | 大模型翻译 |
| `apple`、`good morning` | 英文、1–3 个词、命中反查词库 | 本地词库 → `苹果`、`早上好`（0 Token） |
| `This is a sentence.`、`this is a sentence` | 英文句子（标点或超过 3 个词） | 大模型翻译 |
| `12345`、空选区 | 无中文或英文 | 静默忽略，不替换、不弹窗 |

大模型请求只包含：模型名称、系统提示词（限定只输出译文）、用户输入文本，不附带任何历史记录。

## 本地词库

- 规模：4000 条中文词条（258 个单字 + 3742 个多字词），5664 个英文反查键。
- 构成：
  - 常用多字词：HSK 3.0 词表 1–6 级，清洗释义后按 SUBTLEX-CH 词频排序选取；1–4 级全部保留，5–6 级取高频词补足 4000 总数。
  - 单字与常用口语/现代词汇/工作技术词：人工整理并覆盖词表中不适合单独使用的义项（如“后”“只”“加油”“大模型”“下载”“会议纪要”等）。
  - 使用说明类、虚词类、无法独立成译的词条不进入词库，交由大模型处理。
- 数据文件：`internal/dict/data/dict.tsv`，通过 Go `embed` 编进 exe，运行时无需外部文件。
- 重新生成：`python tools/build_dict.py`。
- 第三方许可与署名：见 `THIRD_PARTY_NOTICES.md`。

## 配置与隐私

配置文件位置：`%APPDATA%\TypeTranslate\config.json`

```json
{
  "api_url": "https://api.deepseek.com/chat/completions",
  "api_key": "",
  "model": "deepseek-chat",
  "hotkey": "Alt+Q",
  "auto_start": false,
  "price_per_million": 2
}
```

- 仅保存以上 6 个设置项。
- `price_per_million` 为每 100 万 Tokens 的人民币单价，仅用于本地估算费用，默认 0（显示 ¥0.0000）。
- 翻译结果、原文、Token 统计与最近记录只在内存中；不写日志、不写数据库，退出程序即清空。
- API Key 以明文 JSON 保存在当前用户目录，请勿把该配置文件分享给他人。
- 除翻译时向所配置的 API 地址发送待翻译文本外，程序不向其他地方传输数据。

## 已知限制与注意事项

- **剪贴板中转**：读取选区、注入译文依赖剪贴板。仅文本剪贴板内容可在粘贴后恢复；图片、文件等非文本内容会被译文临时替换，无法恢复。
- **无输入弹窗**：已移除手动输入弹窗。如果某个应用禁止或不支持 `Ctrl+C` 复制选区，程序无法取得选中文字，此时按 `Alt+Q` 不会发生替换。
- **慢速应用的等待时间**：首次复制未生效时会自动重试一次，总计最多等待约 0.7 秒；极慢的界面可能需要在该应用内多按一次 `Alt+Q`。
- **管理员权限**：如果目标应用以管理员身份运行而本工具不是管理员，Windows 会阻止按键模拟。此时程序会通过托盘气泡提示，译文会尽量复制到剪贴板供手动粘贴。需要时可右键以管理员身份运行本工具。
- **特殊控件**：极少数自绘控件、终端、游戏或禁用复制粘贴的窗口可能不支持模拟 `Ctrl+C` / `Ctrl+V`；Win32 EDIT / RichEdit、常见浏览器输入框与 Windows 11 记事本通常可用。
- **自绘输入框与中文输入法**：设置窗口与统计面板的输入框为自绘控件，支持英文/数字输入、粘贴与常用编辑快捷键，但不支持中文输入法组合输入。设置项本身只需 URL、密钥、模型名与数字价格；如需输入含中文的内容请直接粘贴。
- **Token 统计依赖接口返回 `usage`**：不返回 `usage` 的兼容接口会记为 0 Token、费用 ¥0.0000；本地词库翻译不消耗 Token。
- **费用为估算值**：按你填写的单一单价 × 总 Tokens 计算，不区分输入/输出 Token，也不含缓存折扣等计费规则。
- **不保存翻译**：没有历史文件、生词本或磁盘缓存；记录仅保留在内存中最多 20 条。
- **仅 OpenAI 兼容协议**：只实现 `POST /chat/completions`。
- **代理**：HTTP 客户端读取进程环境变量代理（`HTTP_PROXY` / `HTTPS_PROXY`），未提供单独的代理设置界面。
- **API Key 安全**：明文保存在本地配置文件中（尚未使用 Windows DPAPI 加密）。配置与程序安装位置无关——绿色版与安装版共用 `%APPDATA%\TypeTranslate\config.json`，升级或重新安装不会清除已填写的 API Key；如需清空，删除该文件即可。
- **自启动**：仅当前用户生效，不写系统级服务或计划任务。
- **界面效果**：磨砂模糊依赖 Windows 的亚克力合成；在关闭透明效果、远程桌面或较旧系统上会退化为半透明浅色玻璃底色，功能不受影响。

## 开发与构建

环境：Windows 10/11 x64，Go 1.24+（开发验证使用 Go 1.26.3）。项目只依赖 Go 标准库，无第三方 Go 模块（EXE 图标由构建期工具 rsrc 生成 `rsrc_windows_amd64.syso` 并提交，普通构建无需额外步骤）。

```powershell
# 重新生成 exe 内嵌图标资源（仅修改 app.ico 后需要；需先 go install github.com/akavel/rsrc@latest）
rsrc -arch amd64 -ico internal\winui\assets\app.ico -o rsrc_windows_amd64.syso

# 构建无控制台开发版
go build -trimpath -ldflags "-H=windowsgui -s -w" -o output\TypeTranslate-dev.exe .

# 构建发布版与安装包（需要 Inno Setup 6.5+ / 7，使用其 ISCC.exe）
go build -trimpath -ldflags "-H=windowsgui -s -w" -o build\TypeTranslate.exe .
ISCC.exe installer\TypeTranslate.iss

# 单元测试
go test ./test -v

# 真实桌面回归测试（设置窗口、统计面板、记事本 Alt+Q）
python test\win_hang_regression.py

# 重建词库（需要 Python 3 与 third_party 数据）
python tools\build_dict.py

# 生成图标（需要 PowerShell 与 System.Drawing）
powershell -ExecutionPolicy Bypass -File tools\make_icon.ps1
```

命令行参数：

- `--config <路径>`：指定配置文件路径（默认 `%APPDATA%\TypeTranslate\config.json`）。
- `--settings`：启动时直接打开设置窗口。
- `--panel`：启动时直接打开统计面板。
- 环境变量 `TYPETRANSLATE_SELFTEST=1`（仅 `-tags selftest` 自测构建有效）：运行进程内集成自测并写出 `output/selftest-report.txt`。普通发布构建不包含自测代码。

## 验证记录

详见 `output/verification.txt`。摘要（2026-12-24 新版界面/统计面板构建）：

- `go test ./test -v`：12 组单元测试全部通过（含 usage 解析与单价配置）。
- 进程内集成自测：23/23 全部通过（本地/大模型划词替换、Token 累计、无选区静默、纯数字忽略、LLM 报错恢复、设置自测连接、自绘输入与快捷键校验、保存/恢复快捷键、费用与金额格式化、面板打开与合计、面板改价持久化、滚轮滚动、新记录刷新、面板隐藏、开机自启注册表、配置 6 字段）。
- 真实桌面回归 `test\win_hang_regression.py`：4/4 通过——设置窗口 10/10 冷启动 2 秒内保持响应；磨砂设置窗口粘贴 API 地址与 Key 后保存成功；统计面板改单价 1.5 写入配置、Esc 隐藏；Windows 11 记事本划词 `苹果` → `apple` 约 228 ms 且剪贴板恢复；无选区按 `Alt+Q` 静默无弹窗、剪贴板不变。
- 启动约 76 ms 到主窗口与设置窗口创建完成；空托盘工作集约 17.55 MB，专用提交 47.76 MB。
- 界面截图：`docs/settings-window.png`、`docs/panel-window.png`（磨砂玻璃透出背景模糊、圆角、统一字体、无小字注解）。
- 安装包 `output\TypeTranslate-Setup-1.0.1.exe`（Inno Setup 7.1.1 编译，修复 exe 内嵌图标）：静默安装、覆盖升级、运行中卸载全部通过——默认安装到 `%LOCALAPPDATA%\Programs\TypeTranslate`；开始菜单与桌面快捷方式指向安装后的 exe 并使用内置图标；开机自启任务写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\TypeTranslate`；卸载会结束运行中的进程并清理程序目录、快捷方式、自启项与卸载注册表项，保留用户配置。安装向导中文界面与 Apache-2.0 许可页已截图检查（`output/installer-wizard.bmp`）。

## 目录结构

```text
main.go                         入口与命令行参数（--config / --settings / --panel）
rsrc_windows_amd64.syso         exe 内嵌图标资源（由 rsrc 从 app.ico 生成，go build 自动链接）
internal/
  core/                         平台无关：语言判定、路由、快捷键、配置、LLM 客户端（含 usage 解析）
  dict/                         内嵌词库加载与查询；data/dict.tsv 为生成数据
  winui/                        Win32 界面与系统集成
    gfx.go / glass.go           自绘画布（抗锯齿圆角/图形/文字遮罩）与分层窗口、亚克力模糊
    field.go                    自绘单行输入框（光标、选区、复制粘贴、快捷键、数字过滤）
    settings.go                 磨砂玻璃设置窗口
    panel.go                    统计小面板（Token/花费/最近 20 条记录/单价编辑）
    stats.go                    内存统计与金额/Token 格式化
    host.go                     主流程、托盘、热键、翻译与注入、设置持久化
    clipboard.go / cliprestore.go  选区复制重试、剪贴板注入与后台恢复
    autostart.go / icon.go      开机自启、图标资源
    selftest.go / selftest_stub.go  构建标签控制的进程内自测（默认不编译）
    assets/app.ico              应用图标
test/
  core_test.go                  Go 单元测试
  win_hang_regression.py        真实桌面回归测试（设置窗口、统计面板、记事本 Alt+Q、无选区静默）
  screenshot_win.py             窗口截图辅助脚本
tools/
  build_dict.py                 词库生成脚本
  make_icon.ps1                 图标生成脚本
  clean_outputs.py              output/test 清理脚本
installer/
  TypeTranslate.iss            Inno Setup 安装包脚本（版本、安装目录、快捷方式、开机自启任务、卸载清理）
third_party/                    词库生成所用的公开数据与许可
docs/                           界面截图（settings-window.png / panel-window.png）
output/                         开发版 exe、截图与验证记录（保留最近 20 个文件，不纳入仓库）
LICENSE                         开源许可（Apache License 2.0）
```

## 开源许可

本项目代码以 **Apache License 2.0** 发布，许可全文见 `LICENSE`。词库生成所用的第三方数据（HSK 3.0 词表、SUBTLEX-CH 词频）遵循各自的许可与署名要求，详见 `THIRD_PARTY_NOTICES.md`。
