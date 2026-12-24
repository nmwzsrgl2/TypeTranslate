# 第三方数据与许可声明

TypeTranslate 的程序代码与界面为本项目自行编写，项目代码以 Apache License 2.0 发布（见 `LICENSE`）。内置词库在构建时使用了以下公开数据，并按原许可要求署名。

## 1. HSK 3.0 词表数据（hsk3-vocabulary）

- 来源：`https://github.com/itsyujay/hsk3-vocabulary`
- 数据项：`dist/hsk3_words.csv`（HSK 3.0 词表，含拼音、级别、英文释义）
- 作者与署名：HSK 3.0 word data: hsk3-vocabulary by Yujay (hanzidrill.com/open-data), CC BY 4.0.
- 许可：Creative Commons Attribution 4.0 International（CC BY 4.0），全文见 `third_party/hsk3-vocabulary/LICENSE`。
- 本项目所做的修改：
  - 仅选取 1–6 级中的多字词条，合并同词条重复项，按规则剔除虚词、用法说明及不适合独立翻译的释义；
  - 清洗英文释义（去除括号说明、中文夹注、统一为简洁译词）；
  - 使用 SUBTLEX-CH 词频对 5–6 级候选词排序，选取高频词；
  - 与人工整理的单字、常用口语、现代技术与工作词汇合并、去重，生成最终 4000 条词条；
  - 生成脚本：`tools/build_dict.py`；生成结果：`internal/dict/data/dict.tsv`，已编译进可执行文件。
- 说明：最终词库属于对上述数据的改编，按 CC BY 4.0 提供署名；再分发时请保留本声明及许可链接。

## 2. SUBTLEX-CH 词频数据

- 文献：Cai, Q., & Brysbaert, M. (2010). SUBTLEX-CH: Chinese word and character frequencies based on film subtitles. *PLoS ONE*, 5(6), e10729. `https://doi.org/10.1371/journal.pone.0010729`
- 数据文件：`third_party/subtlex-ch/SUBTLEX_CH_131210_CE.utf8`（下载自根特大学官方发布包 `subtlexch131210.zip`）
- 许可：Creative Commons Attribution（CC BY）；该论文以 CC BY 许可开放。
- 用途：仅用于对 HSK 5–6 级候选词按词频排序；原始词频数据不包含在可执行文件中，仅保留在源码仓库的 `third_party/subtlex-ch/` 以便重复生成词库。

## 3. Go 标准库

- 本程序使用 Go 语言标准库编译而成，未引入第三方 Go 模块。
- Go 标准库版权归 The Go Authors 所有，按 BSD 3-Clause 许可发布；许可全文见 `https://go.dev/LICENSE`。

## 4. 字体与图标

- 界面使用系统自带字体 Microsoft YaHei UI（微软雅黑 UI），程序不打包、不分发字体文件。
- 应用图标由 `tools/make_icon.ps1` 在本地生成，不包含第三方素材。
