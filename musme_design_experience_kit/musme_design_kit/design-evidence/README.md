# 设计证据校正说明

本目录是设计文档、D5 清单、PNG 与原始测量记录的规范证据位置。当前 D5 PNG **位于** `musme_design_experience_kit/musme_design_kit/design-evidence/d5/`，并不只存在于仓库根目录 `design-evidence/`。根目录 `design-evidence/` 保留 D0–D4 历史材料及旧 D5 记录，不得与当前 scoped D5 清单合并。本文路径均相对于仓库根目录。

## 当前状态与证据边界

- 分支：`musme/design-experience`；HEAD：`1c9f64e929eee91c03debe109283fd6f6f29dc5e`。HEAD 之后仍有未提交的 remediation；构建元数据为 `vcs.revision=1c9f64e`、`vcs.modified=true`。未提交不等于已提交发布。
- 当前源码验证通过：`go test ./internal/...`（app 59.508s，全部 9 个 internal 包）、`CGO_ENABLED=0 go test ./...`、`go tool mygo vet .`；新 UI regressions 以 `-count=5` 通过。Race 仍 **BLOCKED**：环境没有 gcc，未运行，也不声称通过。
- 当前 Windows/amd64 重建命令：`go tool mygo build -platform windows/amd64 -skip-installer`；Go 1.27.3、`CGO_ENABLED=0`、revision `1c9f64e`、modified=true；30,258,688 字节；SHA-256 `bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc`。
- 当前构建、测试、截图、四场景性能与真实音乐库只读完整性均已验证。总体仍为 **PARTIAL / BLOCKED**：可听播放、GPU、热插拔/输出切换、完整原生焦点/缩放、隐藏/最小化原生行为、物理手势、当前原生 125% Playback Stage 及物理 150%/200% 仍未测试；Lab stage style selector/toggle 的原生点击也未完成。
- 125%/150% 的 D5 DPI 文件是 `ui.Tester.SetScale` 的无头栅格覆盖，**不是**物理显示器或系统缩放测试。原生 125% Stage 是历史证据。版本保持 `1.0.3-dev`；没有发布，也没有覆盖安装 1.0.1。
- 历史 PASS 只适用于其记录二进制、夹具、时间与方法，不得外推。独立测试包根目录的 `musme.exe` 已替换为上述当前重建产物；11 月 27 日性能与冒烟记录保留为带日期的历史目录。包级 `BUILD_INFO.json`、`VALIDATION.md` 与 `SHA256SUMS` 按最终文件重新生成并核验。
- 最终当前性能：冷/温/闲置/播放首次可见 872.7/345.4/324.2/326.2 ms，active p95 9.0/3.9/2.7/2.5 ms；active max 24.0/7.6/8.4/13.7 ms。闲置场景先满足至少 25 秒可见时间与 2 秒无新唯一帧，再测最后 10 秒，得到 0 唯一帧；冷/温/播放的 idle verdict 均为 NOT_TESTED。播放 93/93 次设备打开与 playing、91.80 秒进度推进、0 欠载。四个进程均未响应优雅关闭，已按精确 PID 终止并复核消失。
- 最终真实音乐库只读比较：830 个文件 / 8,972,990,824 字节前后完全一致。原始证据在 `d5/current-performance/`；旧记录在 `d5/current-performance-20261127/`。
- 实机冒烟曾发现首次 Vault 审计前展开 Home 洞察的空指针崩溃；已修复并以 `-count=5` 回归。最终 fresh-profile 包实测 302 首，完成只读审计、Total Tracks 筛选、Home 审计详情、真实 timed lyrics 的 Lyrics Lab 预览、Lab Settings 与高级歌词选项；stage selector/toggle 未点成，未声称完成。证据在 `d5/native-smoke-20261128/`，截图与日志含真实曲库元数据，仅保留本地。
- 用户提供的最细素材已接入品牌、界面匹配图标、Windows 应用图标与托盘；可执行文件 7 个尺寸逐像素匹配 MyGo 从 supplied `app-icon.png` 的渲染。supplied ICO 使用不同缩放，解码像素并不相同；未匹配的通用图标与 macOS 运行时限制在 `d5/asset-review-20261128/` 明确披露。

## 当前 D5 截图清单核对

三份清单均位于本目录 `d5/`；所有行文件名、尺寸与 SHA-256 已核验：

| 清单 | PNG 行数 | 唯一 SHA-256 | 范围 |
|---|---:|---:|---|
| `d5-manifest.json` | 48 | 48 | 七个主要表面与空 Home，明暗主题，1280×800 / 1440×900 / 1920×1080 |
| `d5-supplemental-manifest.json` | 20 | 20 | 区分夹具后的插件、音质、长元数据、歌词读取错误、不可用曲目及最后来源禁用状态 |
| `d5-dpi-manifest.json` | 12 | 11 | Home、Signal、Stage 在 1.25×/1.5×、1440×900 逻辑尺寸下的无头栅格 |
| **合计** | **80** | **79** | 仅 1.5× Stage 明暗对有意复用同一 dark stage；1.25× Stage 明暗哈希不同 |

当前主矩阵的 48 个捕获全部具有唯一哈希；旧记录的 48/46 统计只适用于历史夹具。此前“另一组 64 PNG 来源不明”的阻塞说明已过时：当前 inventory 是上述三份清单共 80 行 / 79 个唯一哈希，尺寸与哈希均已核验。该统计不把无头缩放提升为物理 DPI 验收。

## 历史 D5 截图记录（48/46）

- 旧根目录 `design-evidence/d5/d5-manifest.json` 的 48 行曾与当时 48 个 PNG 匹配，但只有 **46 个唯一 SHA256**。重复项为 Playback Stage 的 1440×900 与 1920×1080 明暗对：
  - 1440×900：`6517b4a6c04606c8bc80775b1fc26de78a14042a8c49df0a3cb498fb261fff7d`
  - 1920×1080：`46055775d58f7e077acdd1f93fdc7e3f51ec6d7f7b4fad232df3a1ed5ceda9ff`
- 旧 1280×800 明暗对不是字节相同：light SHA-256 `b6d1892badfcbda4b40ab62b32566fe225dff0e26b8bb7823256f53bfd9c88e5`，dark SHA-256 `35b2a2675ea31802bebf0a1fe5ef9127be392b2161a1ca5cbe396459a1bff39e`。RGBA 逐像素比较恰有 5 个像素不同，每个像素仅一个通道相差 1：`(696,248)` R、`(373,256)` G、`(675,263)` R、`(405,276)` B、`(109,327)` R。未推断其原因，也未把这种差异当作主题覆盖证据。
- `d5/verification.txt` 保留历史性能数值，并区分当前 80/79 与历史 48/46 截图统计。`d5/performance-results.md` 开头的旧 “current acceptance” 段落描述当时状态，已由本说明与 `verification.txt` 取代；其中数值仍为历史测量。

## 历史基线二进制

| 历史记录 | 声明大小 | 声明 SHA-256 | 当前可核验状态 |
|---|---:|---|---|
| D0 baseline | 29,762,560 | `496e1457175a5d11be8addcd2a7c43755779672e01a0b736e909acd9e85b9549` | 二进制不存在；仅有 `DESIGN_SYSTEM.md` / `UI_REGRESSION.md` 的历史记录，无法重新计算或验证 |
| D5 baseline | 29,762,560 | `a4db228860aa509c925b17c7babe3166f35d88f1abdcc3c047f271e28f1a0382` | 二进制不存在；历史性能与 Stage JSON 保留该声明，但当前无法重新计算或验证 |

两者大小相同、哈希不同；没有二进制、构建日志或可复现映射足以判断它们是不同构建、同源重建还是记录错误。本文不合并二者，也不选其一作为已独立验证的当前基线。D5 原始 JSON 中的 `verified=true` 是当时脚本输出，不等于本次重新验证。

## 输入素材来源与限制

以下只能证明文件当前存在于供应包及其字节身份。包内没有作者、生成工具、模型、提示词、生成日期、上游 URL、版本历史或额外许可证记录；因此不补写这些来源，也不把“候选原创”当成已验证事实。

| 文件 | 字节 | SHA-256 | 可确认来源与限制 |
|---|---:|---|---|
| `design/tokens.json` | 2,018 | `33f528c6785c20d19da116b0d6cd63fb8311df67c255cb8b1d7d0e0ab588bf0f` | 包内建议稿，文件自述 `proposed design tokens`、100% DPI 逻辑 px；不是实测 token，也不是代码自动生成物 |
| `design/INTERACTION_SPEC.md` | 3,097 | `e6b3ffffa36bbafcee19788660ec89c186c59005998d446e974556c74c6caf9c` | 包内中文建议稿；组件状态/尺寸/动效为设计约束，不是实现或测试证据 |
| `references/home-before.png` | 849,947 | `195f1b7e5e74ef8d48a8a9304b07bf9f9835fd0e8c9d4e7d1041da824506da26` | 包内标注为原版截图；捕获构建、环境与作者未记录，仅作参考 |
| `references/lab-before.png` | 55,535 | `4a5dee9d14e2d49b5c79c5b90b61af8d22014cf1619a5433e2523346c7843823` | 同上 |
| `references/home-concept.png` | 1,988,045 | `527e3c67b3b9f9688ece7387d16363c91ea83a642853325dafe32ae4053f86af` | 包内 README 称“生成式概念设计图”；生成者/工具/提示词/许可证未记录，不是运行证据 |
| `references/lab-concept.png` | 1,950,800 | `bedf9a794a0e83f5bed24a5b38ee0df5518cd4f4cc2669dee0e449795256a359` | 同上；图中数值、封面和状态不得进入生产或验收声明 |

概念图只作视觉参考，不可作为整窗背景、真实专辑封面、真实曲库统计、音质、日期或功能状态证据。`assets/` 是用户提供的最细资源包素材；2026-11-28 已按原字节接入 `internal/app/assets/`、Windows 应用图标与托盘，未重绘匹配项。包内仍缺作者、生成工具、模型、提示词、生成日期、上游 URL、版本历史或额外许可证记录，因此不补写来源，也不把“候选原创”当成已验证事实。未做商标检索。`wordmark.svg` 依赖系统 Georgia，PNG 只是当前环境渲染结果；无字体文件。supplied ICO 与 MyGo 生成图标缩放不同，未匹配通用图标与 macOS 运行时限制见 `d5/asset-review-20261128/`。

### 候选资产字节身份

| 文件 | 字节 | SHA-256 |
|---|---:|---|
| `assets/app-icon.ico` | 31,758 | `47eeb7292b4cbf8e1707aed8ce5265accff1d04e8badfdc4f466b3e8f6fe132f` |
| `assets/app-icon.png` | 17,836 | `d58192bbce4c9a9f90c999f109ad4b389cc19232b36c4a8c5ab14839507e2178` |
| `assets/app-icon.svg` | 274 | `7a303ba74b852c0b421d4f2de58e928826fe26a12428ca315b50e2a208748966` |
| `assets/brand-mark.png` | 2,810 | `d8d02b7ba4449356fe4f6183487fdf810a2611ee0746b3c176d9e79851d55e4a` |
| `assets/brand-mark.svg` | 270 | `c7d4719aa1dfe19895e192a69e74aa9718ebb9f7cc77b2b04f70e8c4b36a5e89` |
| `assets/cover-placeholder.png` | 89,329 | `3742e612755add0dca685775636ce8b31de58efc03667c0c958aa766dd5f44f2` |
| `assets/cover-placeholder.svg` | 757 | `762114ba8cb9204552a267bc1608f380512b984d9148a899866bc1966ce196f4` |
| `assets/header-wave-dark.png` | 64,564 | `7ee3b363e0c226d75e811d715b004a97af219d1df4537312667aaec066633f4f` |
| `assets/header-wave-dark.svg` | 1,547 | `825c51a4f80ea4e0e5b5c8ddb1c43a07ee240ea07f6c332c76f05fc3c631968c` |
| `assets/header-wave-light.png` | 69,066 | `169aa956d38403f181b058e862c091a116821b870de98e730c79e54fbac1a876` |
| `assets/header-wave-light.svg` | 1,547 | `593e6b4c88162b722ebc70eb61c95b0a43e8494ddddca90865ac1a5edeeb8d53` |
| `assets/icon-cover.svg` | 279 | `b79ac4ab3b7ab9354d0fde713e57e9774133dcd07ee3e06cb10d785600844067` |
| `assets/icon-device.svg` | 243 | `3a64e925b8b6dfdbea0be8926c1f931c478bb2c4aa0b2e9e8728edb07ccf2f58` |
| `assets/icon-flow.svg` | 243 | `2070aa9fdfe1f63b38d5f73d53369a38557a04ec9e49947f37edd1d698605ecd` |
| `assets/icon-lab.svg` | 258 | `07c61b2c6886bb0dfa665db60aa7ed0152c400efc2c52de794bad3e2fd0c54b2` |
| `assets/icon-lens.svg` | 247 | `df0a5613e9475e4ccf95787a1fb97c2c415836d5e5a71e7a3ddb321337ac79a5` |
| `assets/icon-lyrics.svg` | 249 | `3469433e595b36a8bef6c508803ed4ec5d2bfd96a5b383eff0e623cdbb338303` |
| `assets/icon-pulse.svg` | 202 | `b4400750af655fd5d59988c377973ce2e6bb70721e4157f63b4202a636115aea` |
| `assets/icon-quality.svg` | 207 | `ea6d39b5113547767154f5a57c8fd7ccae758bce0eafac605be4645b1b9a5a6d` |
| `assets/icon-queue.svg` | 217 | `c767577db28d9e27765516940defb2af9849f4cdb16592d11c97ee493796b31d` |
| `assets/icon-shield.svg` | 247 | `7d3f2404c9506141dbeb4d2392860de3807b0349a4386dd8dc57e68c14487ac2` |
| `assets/icon-signal.svg` | 340 | `619d4871b6551851f87f208c1283930be9ee9892b3acae8555b85c1924fcfa3e` |
| `assets/icon-vault.svg` | 228 | `c884ceeabcc11cdb5ac52edeecccf04e2c310565392a125b02ce3574140a7a96` |
| `assets/wordmark.png` | 8,518 | `789fb7d6d3a17f8eed1ddbc0d83a58de3d1f0438a7fece5b881b829c662a3570` |
| `assets/wordmark.svg` | 329 | `c8f626cc052f9217520f50736950194240c50dac0d59f4e042b6364c7c95cb2d` |
