# musme Design & Experience Kit

本包是供 Codex / WorkBuddy 实施的设计参考与素材，不是已编译或可直接替换的 MyGo 代码。包含：
- CODEX_PROMPT.md：完整研发指令、阶段划分和验收门禁。
- references/：原版截图与两张生成式概念设计图，仅供参考。
- design/tokens.json：亮暗配色、布局、字体、动效设计 token 建议。
- design/INTERACTION_SPEC.md：组件状态、响应式与交互约束。
- assets/：候选原创波形品牌标识、字标、应用图标（SVG/PNG/ICO）、功能图标 SVG、浅/深波纹纹理、无封面占位图。

使用方法：将整个目录解压到项目之外或本地临时设计参考目录，在 Codex 中提供 CODEX_PROMPT.md 与本包路径，让其先审计真实源码，再进行 D0–D5。不要直接覆盖项目现有 assets 或安装版图标。概念图中的示意数值与功能状态不是真实测试结果；不可将图中专辑封面裁剪为生产素材。品牌及图标为候选设计，未做商标检索或原生界面集成测试。无字体文件。
