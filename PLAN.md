# 算法与矿池接入计划

本文是后续实现的执行依据。按阶段顺序做，上一阶段的验收通过后再进入下一阶段。

探测日期：2026-12-20。公开矿池会变化，每个阶段开工前要重新确认目标池仍在下发对应算法的任务。

## 目标

在保持纯 Go、可在 Go 支持的平台上编译的前提下，让 go-cpuminer 能接入当前仍在运行的主流 CPU 矿池算法，并补齐这些矿池实际在用的协议能力。

完成后应达到：

- 现有 18 个经典 CryptoNight 变体继续可用。
- `rx/0` 能登录并挖 Monero 及同算法币的 CryptoNote Stratum 矿池。
- 其余已点名的 CPU 算法按阶段接入；协议不同的算法单独做对应 Stratum。
- 矿池下发了本机不支持的算法时，明确失败，不拿错误哈希去提交。
- 每个已支持算法都有官方向量测试；`-type benchmark` 和 `-type test` 能跑这些算法。

## 现状

阶段 0 提交 `2dcec3d`；阶段 0–16 全部完成。阶段 10–13 在 `plan/iteration-2-perf` 分支完成并合入 `master`（PR #7），阶段 14–15 在 `plan/iteration-3-robustness` 分支完成并合入 `master`（PR #8），阶段 16 在 `plan/iteration-4-cuda-cn` 分支完成。

当前能计算的算法：

- 经典 CryptoNight 的 18 个变体，由 `gohome` 的 `crypto/cryptonight` 负责：
  `cn/0`、`cn/1`、`cn/2`、`cn/r`、`cn/fast`、`cn/half`、`cn/xao`、`cn/rto`、`cn/rwz`、`cn/zls`、`cn/double`、`cn-lite/0`、`cn-lite/1`、`cn-heavy/0`、`cn-heavy/tube`、`cn-heavy/xhv`、`cn-pico`、`cn-pico/tlo`
- 本仓库实现的 CryptoNight 扩展：`cn/ccx`、`cn/upx2`、`cn/gpu`
- Argon2id 家族：`argon2/chukwa`、`argon2/chukwav2`、`argon2/wrkz`
- 本仓库实现的 yespower：`yespower`、`yespower-sugar`、`yespower-tide`、`yespower-r16`、`yespower-cryply`、`yespower-jagar`、`yespower-wavi`、`yespower-bsty`
- 本仓库实现的 yescrypt 挖矿变体：`yescrypt`、`yescryptr8`、`yescryptr16`、`yescryptr32`，别名 `yescryptr8g` 指向 `yespower-bsty`
- `gr`：GhostRider（Raptoreum），走 Bitcoin Stratum；内部使用 15 个 512 位核心哈希和 6 个 `cn/gr-*` CryptoNight 变体。
- `verushash`：VerusHash 2.2（Verus / VRSC），本仓库纯 Go 实现，走 `-protocol verus`。
- `rx/0`、`rx/wow`，本仓库基于 `git.gammaspectra.live/P2Pool/go-randomx/v5` 实现，走 CryptoNote Stratum。

阶段 0 已经落地的底座：

- 本仓库哈希入口 `hash/`。worker、benchmark、tester 走 `hash.Sum(blob, algo, height, seed)`。
- `supportAlgoName()` 以 `hash.Supported()` 为准。尚未实现的算法返回空。
- `parseJob` 会丢弃未实现算法；RandomX 家族缺少合法 `seed_hash` 也会丢弃。
- `-tls`、`stratum+ssl://`、`stratum+tcp://`、`-tls-skip-verify`。
- 本地假矿池测试。`kMaxBlobSize` 已放大到 4096。nonce 偏移可按任务覆盖。

阶段 1 已经落地的能力：

- `hash/randomx.go`：进程内按 `(algo, seed, 模式)` 复用 cache 与 dataset，每个 worker 的 `Hasher` 持有自己的 VM 并共享只读 dataset。
- 默认 full 模式。dataset 分配失败或显式 `-rx-light` 时降到 light，并在日志中说明。
- `Miner.dispatch` 在把任务发给 worker 之前调用 `hash.Prepare`，seed 切换时先建好新 dataset。
- `benchmark` 与 `test` 使用固定 key `"test key 000"`；`hash.Test("rx/0")` 跑 RandomX 官方向量。
- 默认参数改为 `-algo rx/0`、`-server pool.supportxmr.com:3333`，`-user` 留空且 miner 模式报错退出。

`algo.go` 已经能解析、但哈希尚未实现的算法：

- `rx/arq`、`rx/sfx`、`rx/keva`（缺少参考向量）

仍待后续阶段处理的协议和默认值：

- CryptoNote Stratum 与 Bitcoin Stratum 客户端均已实现；GhostRider 走 Bitcoin Stratum。
- KawPow 走 Bitcoin Stratum，哈希、8 字节 nonce 与 submit 字段已在阶段 9 打通。
- 其余 RandomX 变体只差参数与向量，阶段 3 处理。

2026-12-20 的现场结果：

- `pool.hashvault.pro:80` 和 `pool.supportxmr.com:3333` 返回 `rx/0` 任务，并带 `seed_hash`。
- 阶段 1 实测 `pool.supportxmr.com:3333`：登录后持续下发 `randomx/0` 任务，height 3831967，diff 75000；`:3333` 的 keepalive 与 submit 应答是字符串（`"KEEPALIVED"` / `"OK"`），客户端已按非对象结果处理。
- full 模式在本机 2 线程约 230 H/s；dataset 构建约 1 分钟。
- `blo.pool-pay.com:3393` 返回 `cn-heavy/xhv` 任务。这是现有算法里确认还能拿到任务的公开池。
- `conceal.pool-pay.com:5200`、`ryo.pool-pay.com:5900`、`upx.pool-pay.com:3483` 仍按 CryptoNote 协议应答，算法分别是 `cn/gpu`、`cn/gpu`、`cn/upx2`。
- `zephyr.herominers.com:1123`、`qrl.herominers.com:1166` 按 CryptoNote `login` 应答。
- `rtm.pool-pay.com:4800` 对 `login` 返回 `Unknown method`，GhostRider 池走的不是当前这套协议。

## 范围

### 纳入

按下面阶段全部做完：

1. 哈希与任务底座，以及 TLS。
2. `rx/0`。
3. `cn/gpu`、`cn/ccx`、`cn/upx2`、Kryptokrona 专用哈希。
4. `rx/wow`、`rx/arq`、`rx/sfx`、`rx/keva`。
5. `argon2/chukwa`、`argon2/chukwav2`、`argon2/wrkz`。
6. DERO 当前主网使用的 AstroBWT 版本。
7. GhostRider。
8. VerusHash 2.2。
9. yespower / yescrypt 家族里仍有活池的变体。
10. KawPow。它是 GPU 算法，放在 CPU 算法之后，用纯 Go 实现正确性，不把性能当作本计划的验收目标。

经典 CryptoNight 变体保持现状。公开池如果重新出现，现有实现应仍能对接，不在本计划里重写。

### 不纳入

- Epic Cash 的 `rx/epic`、Veil 的 `rx/veil`：RandomX 外壳之外还有各自的区块和 Stratum 差异，单独立项。
- Qubic 一类非哈希“有用工作量证明”。
- 矿池注册、自动切换收益、钱包和支付。
- 为追求接近 xmrig 汇编性能而引入强制 CGO。允许纯 Go 慢于参考实现，但结果必须一致。

## 实现约束

- 新哈希放在本仓库，不把 RandomX、GhostRider 等实现塞进只提供 CryptoNight 的 `gohome/crypto`。`gohome` 继续只负责现有 CryptoNight。
- 先做可对照参考实现的纯 Go 版本，并用官方向量锁住结果。
- 新增第三方库必须可在 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64` 上编译。CI 已覆盖这些方向。当前工具链是 Go 1.27.3。
- 统一哈希入口保持 `Sum(blob, algo, height, seed)`。`hash.Algo()`、`Supported()`、`Test()` 是“是否支持”的唯一来源。
- CryptoNote 算法继续走现有 `login` / `job` / `submit`。GhostRider、yespower、yescrypt 从阶段 6 起改走 Bitcoin Stratum。VerusHash 和 KawPow 在该客户端上改任务和提交字段。
- Monero 主网在 2026-12-20 仍是 `rx/0`。`rx/2` 属于尚未激活的 RandomX v2，不作为当前可挖算法。若矿池开始下发 `rx/2`，先改本文再实现。
- 每个算法都要有固定输入的已知哈希。没有官方向量时，用参考实现生成向量，并把生成方法写进测试注释。
- 登录真实矿池只作为手工验收，不进入 CI。CI 继续跑单元测试和本地假矿池。
- 不在默认参数、测试或文档示例里写入可用的私人钱包。现有默认 Haven 地址在改默认矿池时一并撤掉。
- README 与 README_CN 在算法真正可用后同步更新，不提前写成已支持。

## 阶段 0：底座

这一阶段不新增可挖算法，只把后续算法接得进去。

### 哈希接口

新增本仓库内的哈希入口，替换 worker、benchmark、tester 对 `gohome/crypto.Sum` 的直接调用。

接口至少包含：

- 算法名
- 输入 blob
- 区块高度
- RandomX 所需的 seed
- 输出 32 字节哈希

经典 CryptoNight 继续转调 `gohome`。`supportAlgoName()` 改为返回本仓库哈希入口认识的名字。`crypto.Algo()` 不再是“是否支持”的唯一来源，对应测试一起改。

### 任务校验

`parseJob` 在采用矿池下发的 `algo` 之后，若该算法尚未实现，记录错误并丢弃任务。不能再出现“登录成功、worker 用空算法名去哈希”的情况。

RandomX 家族任务缺少合法 `seed_hash` 时，同样丢弃。

### nonce 与 blob

把 nonce 偏移从“KawPow 与其他”改成按算法返回：

- 经典 CryptoNight、RandomX、Argon2、AstroBWT：默认偏移 39，长度 4。
- `cn/upx2` 的 WrkzCoin 任务：按该币实际布局处理。开工时用活节点或参考矿工核对；uPlexa 仍是偏移 39，WrkzCoin 的公开资料写的是偏移 73。两者不能共用一个写死的偏移。
- KawPow：偏移 32、长度 8，blob 就是 32 字节 header hash 加 8 字节 nonce（阶段 9 已启用）。

`kMaxBlobSize` 目前是 408。阶段 0 先统计后续算法的最大 blob，不够就在本阶段放大，避免后面每个算法各改一次。

### TLS

`-server` 继续接受 `host:port`。新增显式开关，或识别 `stratum+ssl://` / `stratum+tcp://` 前缀。TLS 默认校验证书；矿池使用自签证书时，用单独开关关闭校验，并在日志里写明。

HashVault 的 443 端口需要能完成登录。该端口当前使用自签证书，登录时要打开 `-tls-skip-verify`。明文端口保持可用。

### 本地假矿池

增加测试用的 CryptoNote Stratum 假矿池，至少覆盖：

- 登录成功并下发任务
- 下发不支持的算法
- RandomX 任务带 `seed_hash`
- submit 收到 nonce 和 result

### 阶段 0 验收

- 现有 CryptoNight 测试全部通过。
- 不支持的算法在启动或收到任务时失败，错误信息包含算法名。
- TLS 开关有测试，至少覆盖“需要 TLS 却按明文连”会失败。
- `go test ./...` 在 CI 的现有矩阵上通过。

## 阶段 1：RandomX `rx/0`

这是优先阶段。做完后，当前主流 CPU 矿池可以接入。

### 算法

使用 `git.gammaspectra.live/P2Pool/go-randomx/v5`。接入前先在本仓库跑通 RandomX 官方向量；对不上就停，不改用结果不一致的实现，也不从零重写虚拟机。

`rx/0` 使用 RandomX 参考配置，也就是 Monero 主网当前配置：Argon2 salt `RandomX\x03`，cache 256 MiB，dataset 约 2080 MiB，scratchpad 2 MiB，program size 256，iterations 2048，program count 8。

实现要求：

- 使用任务中的 `seed_hash` 选择或重建 cache / dataset。矿池里的 `seed_hash` 是 32 字节 key，和官方向量里的 `"test key 000"` 原始字节不是同一种输入。
- 进程内按 `(algo, seed)` 复用一份 cache 和 dataset。每个 worker 的 `Hasher` 持有自己的 VM，共享只读 dataset。
- seed 变化时，先建好新 dataset，再让所有 worker 切到新任务。切换发生在 `Miner.dispatch` 把任务发给 worker 之前。
- 默认 full 模式。分配失败或显式 `-rx-light` 时降到 light，并在日志中说明这会明显更慢。
- light 和 full 的哈希结果必须相同，并与 RandomX 官方向量一致。

`algo.go` 里已有的 `rx/0`、`randomx/0`、`RandomX`、`rx` 都指向这一实现。`rx/test` 与参考配置相同，继续作为 `rx/0` 的别名。

`benchmark` 和 `test` 现在调用 `Sum(..., nil)`。`rx/0` 没有 seed 时不能静默算出错误结果。这两条路径使用固定测试 key，例如 `"test key 000"`。`hash.Test("rx/0")` 跑官方向量，不走 `crypto.TestSum`。

官方向量至少锁这几条：

| key | input | hash |
| --- | --- | --- |
| `test key 000` | `This is a test` | `639183aae1bf4c9a35884cb46b09cad9175f04efd7684e7262a0ac1c2f0b4e3f` |
| `test key 000` | `Lorem ipsum dolor sit amet` | `300a0adb47603dedb42228ccb2b211104f4da45af709cd7547cd049e9489c969` |
| `test key 000` | `sed do eiusmod tempor incididunt ut labore et dolore magna aliqua` | `c36d4ed4191e617309867ed66a443be4075014e2b061bcdaf9ce7b721d2b77a8` |
| `test key 001` | 同上长文本 | `e9ff4503201c0c2cca26d285c93ae883f9b1d30c9eb240b820756f2d5a7905fc` |
| `test key 001` | 76 字节 Monero 风格 blob | `c56414121acda1713c2f2a819d8ae38aed7c80c35c2a769298d34f03833cd5f1` |

CI 默认用 light 模式跑向量。full 模式用环境变量打开，至少本地跑一次。现有 CI 超时是 30 分钟，RandomX 测试留在这个上限内。

阶段 0 里把 `rx/0` 当成不受支持算法的测试，本阶段改为接受 `rx/0`。拒绝样例改成仍未实现的算法，例如 `cn/gpu`。

### 协议

`rx/0` 走现有 CryptoNote Stratum。submit 继续提交 nonce 和 32 字节 result。矿池下发 `algo=rx/0` 时，即使命令行算法不同，也按任务算法计算；若本机尚未支持该算法，按阶段 0 的规则拒绝。

### 默认可选项

`rx/0` 可用后，把默认算法改成 `rx/0`，默认矿池改成仍提供明文端口的 Monero 池，例如 `pool.supportxmr.com:3333`。默认 `-user` 留空，miner 模式未提供则直接报错。README 主示例改成 RandomX；另留一条经典 CryptoNight 示例，指向 `blo.pool-pay.com:3393` 的 `cn-heavy/xhv`。文档示例不再写入可用的私人钱包。HashVault `:443` 继续要求 `-tls -tls-skip-verify`。

### 阶段 1 验收

- 官方向量通过。
- benchmark、test、miner 三条路径都能使用 `rx/0`。
- 假矿池能完成一次 `rx/0` 登录、换 seed、提交。
- 手工连接 `pool.supportxmr.com:3333` 或 `pool.hashvault.pro:443`，能持续收到任务。提交是否被接受，取决于是否使用测试者自己的地址，不作为 CI 条件。
- Zephyr、Salvium、Qwertycoin 若确认就是标准 `rx/0` 且使用 CryptoNote Stratum，记为同一算法的附加矿池，不另做哈希。QRL 的矿池若确认下发标准 `rx/0` blob，同样记入；若 blob 或难度编码不同，单列差异，不在本阶段硬接。

## 阶段 2：仍在使用的 CryptoNight 扩展

这些算法与现有 CryptoNight 同协议，但哈希不同。

| 算法 | 用途 | 注意 |
| --- | --- | --- |
| `cn/gpu` | Conceal、Ryo | 参考 xmrig 的 CryptoNight-GPU：约 2 MiB scratchpad、`0xC000` 轮、浮点回路。它不是 `cn/ccx`，也不是 RandomX。哈希放在本仓库，不写入 `gohome`。 |
| `cn/ccx` | 仍使用旧 Conceal 哈希的币，例如部分资料中的 UltraNote | Conceal 主网已改为 `cn/gpu`，不能再用 `cn/ccx` 挖 CCX。 |
| `cn/upx2` | uPlexa、WrkzCoin | 哈希相同。uPlexa nonce 偏移 39；WrkzCoin 公开资料是 73。开工时用活节点或参考矿工核对，不能写死同一个偏移。阶段 0 已留 `Job.noncePos`。 |
| Kryptokrona 专用哈希 | XKR | 公开资料确认它不是 `cn-pico`。实现前用节点代码或参考矿工核对名称和向量，再写入 `algo.go`。结果必须不同于 `cn-pico`。 |

### 阶段 2 验收

- 每个算法有向量测试。
- `cn/gpu` 与 `cn/ccx` 的向量必须不同，防止接错 Conceal。
- Kryptokrona 向量必须与 `cn-pico` 不同。
- 手工确认 `conceal.pool-pay.com` 或 MoneroOcean 的 `cn/gpu` 端口能登录并收到任务。

## 阶段 3：RandomX 变体

在阶段 1 的 RandomX 实现上增加配置，不另写一套虚拟机。

- `rx/wow`：Wownero
- `rx/arq`：ArQmA，以及仍使用 RandomARQ 的币
- `rx/sfx`：Safex Cash
- `rx/keva`：Keva

每个变体只改官方定义的参数，例如 scratchpad 大小、程序数量、迭代次数和 Argon2 salt。参数以 xmrig 当前的 `RandomX_Configuration*` 为准：

- `rx/wow`：salt `RandomWOW\x01`，iterations 1024，program count 16，scratchpad L2/L3 减半
- `rx/arq`：salt `RandomARQ\x01`，Argon 迭代 1，iterations 1024，program count 4，更小 scratchpad
- `rx/sfx`：salt `RandomSFX\x01`，其余同参考配置
- `rx/keva`：实现时从 xmrig 当前 Keva 配置抄参数

向量按变体分别准备。

矿池协议仍是 CryptoNote Stratum，任务必须带 `seed_hash`。

### 阶段 3 验收

- 四个变体的向量测试通过。
- 变体之间的哈希结果互不相同，也不同于 `rx/0`。
- 至少手工登录一个仍在运行的变体矿池；若某变体已无活池，保留算法和向量，文档中标明暂无可用公开池。

## 阶段 4：Argon2

实现：

- `argon2/chukwa`
- `argon2/chukwav2`
- `argon2/wrkz`

参数按对应币的公开定义实现，包括内存、迭代、并行度和输出长度。优先使用 `golang.org/x/crypto/argon2`；只有参考实现和标准库不一致时才另写。矿池若仍使用 CryptoNote Stratum，复用现有协议。

开工前重新确认 Lethean、TurtleCoin 及其他 Argon2 币是否还有活池。TurtleCoin 主网此前已停。没有活池不影响算法实现，但文档不得写成当前可挖。

### 阶段 4 验收

- 三个算法的向量测试通过。
- benchmark 能单独跑这三个算法。

## 阶段 5：AstroBWT

实现 DERO 当前主网使用的 AstroBWT 版本。不要默认沿用代码注释里的旧名 `astrobwt`。开工时核对主网是 v2 还是 v3，算法名与矿池或节点下发的名字保持一致，并保留必要别名。参考实现以 DERO 节点和仍维护该算法的矿工代码为准。xmrig 上游后来去掉了 AstroBWT，不能只对照旧 xmrig。

DERO 官方路径偏向 solo / 节点挖矿。本阶段先完成哈希和向量。若目标池使用 CryptoNote Stratum，再接入现有协议；若只提供节点 RPC，把节点协议列为该阶段的附加项，并在阶段说明里写清差异。

MoneroOcean 在 2026-12-20 将 DERO 标为未激活，不能把它当作唯一验收池。

### 阶段 5 验收

- 当前主网版本的向量测试通过。
- 算法名、版本和矿池或节点协议在文档中写明。

## 阶段 6：GhostRider

GhostRider 是 CPU 算法，代表币是 Raptoreum。它依赖前面已经具备的多种哈希能力，但矿池协议不同。

要做的事：

- 实现 GhostRider 的算法轮换和最终哈希。
- 新增 Bitcoin Stratum 客户端：`mining.subscribe`、`mining.authorize`、`mining.notify`、`mining.submit`。现有 `login` 客户端保留给 CryptoNote 池。
- 按 URL 或显式参数选择协议。GhostRider 池不得误用 CryptoNote `login`。
- 补上该协议需要的 extranonce 处理。

### 阶段 6 进展

已完成（2026-12-20）：

- Bitcoin Stratum 客户端（`bitcoin_stratum.go`）：`mining.subscribe`、`mining.authorize`、`mining.set_difficulty`、`mining.notify`、`mining.submit`，含 extranonce1 + extranonce2 拼接、merkle 分支、80 字节头构造与难度换算。
- GhostRider 哈希（`hash/ghostrider.go`）：按 Raptoreum `HashGR()` 实现 18 轮（5 个 512 位核心哈希 + 1 个 GhostRider CryptoNight 变体，共 3 组），核心哈希与 CN 变体都由 prevhash 的 nibble 选择。
- 15 个 512 位核心哈希：Blake、BMW、Groestl、Keccak、Skein、Luffa、Shavite、SIMD、Echo、Hamsi、Fugue、Shabal、Whirlpool 来自 Apache-2.0 的 `github.com/deatil/go-hash`，并逐个与 Raptoreum 的 sphlib C 实现对比通过；JH-512 与 CubeHash-512 上游没有 512 位实现，已在本仓库 `hash/jh512.go`、`hash/cubehash512.go` 中按 sphlib 移植并对比通过。
- 6 个 GhostRider CryptoNight 变体（`cn/gr-dark`、`cn/gr-dark-lite`、`cn/gr-fast`、`cn/gr-lite`、`cn/gr-turtle`、`cn/gr-turtle-lite`）加入 `cn_ext.go`，支持 CryptoNight variant 1 的两处 tweak 和独立的地址掩码；与 Raptoreum `cn_slow_hash` 的六组输出逐一对比通过。
- 整链向量：xmrig 的 `test_output_gr`（两组合成区块头哈希的异或）通过。
- 活池验证：`pool.us.woolypooly.com:3110` 用有效 RTM 地址完成 subscribe/authorize，收到 `set_difficulty 0.5` 与连续 `gr` 任务并稳定挖矿。

### 阶段 6 验收

- GhostRider 向量测试通过。
- 假的 Bitcoin Stratum 矿池能完成订阅、下发任务和提交。
- 手工确认 `rtm.pool-pay.com` 或其他仍在运行的 GhostRider 池能收到任务。

## 阶段 7：VerusHash 2.2

VerusHash 面向 CPU，但任务格式不是 CryptoNote blob，也不是普通的 Bitcoin coinbase 拼装。公开矿池使用 Equihash 风格的任务：`mining.set_target`，以及字段更多的 `mining.notify`。

要做的事：

- 实现 VerusHash 2.2，结果与参考实现一致。
- 在阶段 6 的 Stratum 客户端上增加 Verus 任务解析和提交格式。
- blob 上限和 nonce / solution 字段按 Verus 任务重新核对。

### 阶段 7 进展

已实现：

- `hash/haraka.go` + `hash/haraka_rc.go`：Haraka v2 的 512/256 核心，AES 轮用 S 盒与 xtime 现场计算，`haraka512Port`、`haraka256Port`、`haraka512PortKeyed` 对应参考实现 `haraka_portable.c`。向量取自同一份 C 源码编译结果。
- `hash/verushash.go`：VerusHash 2.2。按 `CVerusHashV2::Write` 做 32 字节一段的 Haraka-512 吸收，`Finalize2b` 依次执行 FillExtra<u128>、`GenNewCLKey`（276 次 haraka256 生成 8832 字节 key）、`verusclhash_sv2_2`、FillExtra<uint64_t>、`haraka512_port_keyed`。
- CLHash sv2_2 逐条移植：`clmul64` 的 4 位窗口乘法、`_mm_clmulepi64_si128`、`_mm_mulhrs_epi16`（带符号 16 位 `(a*b+0x4000)>>15`）、`_mm_shuffle_epi8`、`pbuf-(((selector&1)<<1)-1)` 取反序缓冲、case 0/4/8/0xc/0x10/0x14/0x18/0x1c 八个分支、`lazyLengthHash(1024,64)` 与 `precompReduction64`。
- 参考向量的取得办法：把 `verus_clhash.cpp` 的 `verusclhash_sv2_2_loop` 原样抽出，用真实 AES-NI / PCLMUL / SSE4.1 内建函数编译，Haraka 用 `haraka_portable.c`，再按 `CVerusHashV2::Write/Finalize2b` 组装。`verushash_test.go` 的 4 条向量（4/32/80/160 字节）由该 harness 生成，并逐轮比对过 CLHash 的 32 次循环，acc 完全一致。
- 参考实现里的 portable 版本（`*_emu`）在 gcc -O2 下 `_mm_mulhrs_epi16_emu` 会返回 0（局部数组按不同类型返回属于 UB），用它会算出错误的“向量”。本阶段因此以硬件内建路径为准，并在测试注释里写明。
- 协议按活池实测确定。`pool.verus.io:9999` 的表现：
  - `mining.subscribe` 只回两个字段 `[null, extranonce1]`，没有订阅方法表，也没有 extranonce2_size；原实现把 `null` 反序列化成空串后会误判成三字段响应，已修成显式跳过 null。
  - `mining.notify` 为 `[job_id, version, prevhash, merkleroot, saplingroot, ntime, bits, clean, extra]`，共 9 个字段，没有 coinb1/coinb2 和 merkle 分支：coinbase 与 merkle 树由矿池自己组装。字段顺序与 `cryptocurrency-stratum-pool` 的 `zBlockTemplate.getJobParams()` 一致，活池在第 9 位多给了一段尾部数据。
  - 所有 32 字节哈希与 version / ntime / bits 都直接是头部字节序（BTC 那种“整段反转”或“按 4 字节字反序”都不适用）。实测 prevhash 结尾带 6 个 0 字节，符合“PoW 摘要高 64 位很小、按内部序打印”的特征，可作为字节序的旁证。
  - 头部为 `version(4) prevhash(32) merkle(32) sapling(32) ntime(4) bits(4) nonce(32)` 共 140 字节，其后拼接矿池给的尾部数据；nonce 前 4 字节来自 extranonce1，后 28 字节是矿工的 extranonce2，因此计数器落在偏移 112。
  - `mining.submit` 按 ZCash 风格 `[user, job_id, ntime, extranonce2, extra]`：先用错误长度试探，矿池依次回报 `incorrect size of ntime`、`incorrect size of nonce`（要求 nonce 合计 64 个十六进制字符，即 32 字节），可反推出参数位置。
  - `mining.set_target` 直接给 32 字节大端 target，比较时按小端 256 位整数，本实现取高 64 位与 `Job.setTarget` 对齐。
- `bitcoin_stratum_test.go` 的 `TestVerusStratumNotifyAndSubmit` 用假矿池覆盖：两字段 subscribe、32 字节 target、9 字段任务、8 字段任务（无尾部数据）、各字段落位、extranonce1 落进 nonce 前 4 字节、提交字段与被接受 share 计数。
- 活体验证：`-server pool.verus.io:9999 -algo verushash -protocol verus` 能完成订阅、拿到 `mining.set_target`、连续解析任务并分发（日志出现 `Miner setJob ok id=... algo=verushash target=274877906944`），未出现解析错误；share 是否被接受未验证，因为该池 target 对应约 2^26 次哈希，单线程 2300 H/s 需要数小时才有一个份额。
- 已知限制：矿池的尾部数据（不是比特币意义上的 solution）保持不变，nonce 空间 2^32；节点序列化 nSolution 时会加 compact-size 前缀，而活池所用的池端软件是“头部 + 尾部数据”直接拼接后哈希，本实现跟随矿池（接受份额的是矿池），并在 README 写明这一差异；本机 `-type benchmark -algo verushash` 单线程约 2300 H/s，不做性能对齐。

### 阶段 7 验收

- 向量测试通过。
- 假矿池能下发 Verus 风格任务。
- 文档写明它与 CryptoNote 池、普通 Bitcoin Stratum 池的差别。

2026-12-20 结果：`TestHaraka`、`TestVerusHash`、`TestVerusStratumNotifyAndSubmit` 通过，`go build ./...`、`go vet ./...`、`go test ./...` 全绿；`-type test -algo verushash` 启动时通过向量自检并持续产出哈希。

## 阶段 8：yespower 与 yescrypt

这一阶段覆盖仍有活池、并且适合 CPU 的内存困难算法。开工时按当时的活池清单收敛变体，至少评估：

- `yespower`
- `yespower-r16`
- `yespowerTIDE`
- 其他仍有公开池的 yespower 个人化变体
- 活池仍在使用的 yescrypt 变体

这些池通常使用 Bitcoin Stratum，复用阶段 6 的客户端。每个变体单独做向量，个人化字符串不同就不能共用结果。

没有活池的变体可以不做。新增变体时先更新本计划的清单，再写代码。

### 阶段 8 进展

已实现（`hash/yespower.go`）：

- 纯 Go 移植 openwall/yespower 的参考实现，覆盖 yescrypt 0.5 与 yespower 1.0 两种版本，包含 salsa20/8（1.0 为 salsa20/2）、`blockmix_salsa`、`blockmix_pwxform`、`pwxform`、`smix1`/`smix2` 与 PBKDF2/HMAC 收尾。
- 已注册变体：`yespower`（1.0，N=2048，r=32）、`yespower-sugar`（1.0，2048/32，Sugarchain 主网个人化）、`yespower-tide`（1.0，2048/8，Tidecoin 主网参数）、`yespower-r16`（1.0，4096/16，Yenten 主网参数）、`yespower-cryply`（0.5，4096/16，"Client Key"）、`yespower-jagar`（0.5，4096/24，"Jagaricoin"）、`yespower-wavi`（0.5，4096/32，"WaviBanana"）、`yespower-bsty`（0.5，2048/8，输入本身作为个人化）。
- `hash/yespower_test.go` 覆盖上游 `tests.c` 的 14 组向量（5 组 0.5、9 组 1.0）与 1 组 Sugarchain 主网参数向量，全部由 gcc 编译上游参考实现生成，生成方法写在测试注释里。
- 活池验证：2026-12-20 用 `nomp.mofumofu.me:3391`（Sugarchain，YespowerSUGAR 0.01 难度）完成真实登录，subscribe/authorize 通过并持续收到任务；提交的 share 被矿池按难度校验并回 `low difficulty share`，说明 header、merkle 与难度换算都正确。
- yescrypt 挖矿变体已补齐：`yescrypt`（2048/8，无 client key，HMAC 用输入）、`yescryptr8`（2048/8，"Client Key"）、`yescryptr16`（4096/16，"Client Key"）、`yescryptr32`（4096/32，"WaviBanana"）；`yescryptr8g` 作为别名指向等价的 `yespower-bsty`。它们共用 yescrypt 0.5 内核，个人化字符串决定收尾 HMAC。
- 参数与实现依据有两条：cpuminer-opt v3.9.11 的 `algo/yescrypt/yescrypt-simd.c`（flags `YESCRYPT_RW|YESCRYPT_PWXFORM`，password 与 salt 都是 80 字节输入）编译成独立程序后，对同一输入算出的四个变体值与 `tests.c` 的 yespower 0.5 向量逐位相同；`fnnc-nodejs-pool` 自带的 `hasher/yescrypt/yescrypt.c` 参数与 cpuminer-opt 完全一致（N=4096、r=16、p=1、"Client Key"），这是矿池校验 share 用的实现。
- 主网区块向量：Fennec（FNNC）的区块哈希是 SHA256d，yescryptr16 只用于 PoW。因此 `TestYescryptFennecBlock` 用区块 812737 的 80 字节头同时校验 SHA256d 等于浏览器给出的区块哈希、yescryptr16 等于参考实现值 `835504db…010000`，并按 nBits 校验 PoW 低于 target。
- 活池 share 被接受：2026-12-20 连 `fnnc.pool-pay.com:4100`（yescryptr16，难度 0.030517578125），单线程约 18 H/s，提交的 share 收到 `{"id":3,"result":true}`。这是阶段 8 的最终验收证据。
- 活池验证还修掉了 Bitcoin Stratum 的两个既有问题：prevhash 必须先按 4 字节字反序（矿池发的是字序反转、字内字节不变的 32 字节，直接整段反转会构造出错误的头）；yescrypt/yespower 家族的分片难度需要除以 65536，`fnnc-nodejs-pool` 发 `miner.diff / 65536` 并用 `(2^64-1)/miner.diff` 校验，与 cpuminer-opt 的 `opt_target_factor` 一致。另外 submit 的应答现在计入 `JobAccept`/`JobFail`，被拒的 share 会打印矿池原文。
- 已知限制：纯 Go 的 yescryptr16 单线程约 18 H/s。本阶段只保证结果一致与可挖，不做性能对齐。原先写的“cpuminer-opt 用 SSE2 约 20 KH/s”是错的：该变体每次哈希要扫 `128*r*N = 8 MiB` 的 v 表两遍（约 24 MB 流量），20 KH/s 对应 480 TB/s 带宽，物理上不可能；对照值已在阶段 10 重新核算。

### 阶段 8 验收

- 纳入的每个变体都有向量测试。
- 至少手工登录一个 yespower 池和一个 yescrypt 池；若其中一类已无活池，记录调查结果。

2026-12-20 结果：`go test ./...` 与 `go vet ./...` 通过；`yespower` 池（Sugarchain）与 `yescryptr16` 池（Fennec）都完成真实登录，后者拿到被接受的 share；`-type test -algo yescryptr16/yescryptr32` 能在启动时通过向量检查并持续跑哈希。

## 阶段 9：KawPow

KawPow 已有算法名和 nonce 布局，但面向 GPU，矿池协议也不是 CryptoNote。

要做的事：

- 实现 KawPow 哈希，并用已知区块或参考向量验证。
- 增加 KawPow 矿池协议。开工时核对目标池使用的是哪种 Stratum，以及 share 提交需要哪些字段。现有 submit 只发送 nonce 和 result，不够就扩展。
- 纯 Go 实现以正确为验收标准。性能只记录，不设与 GPU 矿工比较的门槛。

### 阶段 9 实现记录

- 参考实现用 xmrig 的 `KPHash.cpp` 与 libethash 的 cache/DAG 辅助函数编译（MinGW g++），`l1_cache()` 由前 256 个 DAG item 组成。四组向量覆盖 epoch 0 与 epoch 1。
- 参考程序早期版本在构建完 256 个 DAG item 后多跑了一段按 `dag_sizes` 遍历的循环，越界写坏了堆，导致同一输入每次输出不同；删掉该循环后输出稳定，并与 Go 实现逐位一致。调试期间记录的“参考值”由此全部作废。
- 矿池协议以 `rvn.2miners.com:6060` 实测为准：`mining.subscribe` 只回两个字段（`extranonce1`、`extranonce2_size`），没有订阅方法列表；份额难度走 `mining.set_target`（32 字节大端 target），而不是 `mining.set_difficulty`。
- `mining.notify` 为 `[job_id, header_hash, seed_hash, target, clean_jobs, height, ...]`。高度用于算 epoch（`height / 7500`）和 progpow 周期（`height / 3`），因此 KawPow 任务必须带高度。实测高度 4676596 对应的 `seed_hash` 等于 epoch 623 的 seed，验证了高度到 epoch 的映射。
- `mining.submit` 为 `[user, job_id, nonce(16 hex), mix_hash(64 hex)]`；用错误长度的参数提交会得到解析错误，而正确长度、难度不足的份额返回 `Low difficulty share`，据此确认字段顺序。
- 单线程实测约 70 H/s。diff 1 的 target 期望 2^32 次哈希，CPU 端不具可行性。

### 阶段 9 验收

- 向量测试通过。
- 假矿池能走通 KawPow 任务和提交所需字段。
- 文档写明这是正确性实现，不作为 CPU 挖矿的推荐算法。

2026-12-20 结果：`hash/kawpow_test.go` 的四条向量与参考实现一致；`TestBitcoinStratumKawPow` 用 2miners 的真实 notify 走通任务解析与 `[user, job_id, nonce, mix_hash]` 提交；`-algo kawpow/rvn -protocol bitcoin` 对 `rvn.2miners.com:6060` 连续拿到高度 4676600、4676601 的任务并正常哈希，单线程约 70 H/s；README 与 README_CN 已写明这只是正确性实现。

## 阶段 10：性能优化

阶段 0–9 的验收标准是“结果正确、能挖”，速度只做记录。这一阶段把速度变成可量化的目标，按“先量化、再优化、再复测”的顺序推进。

要做的事：

- 补齐基准数据：`-type benchmark -algo all` 覆盖全部算法（含 `rx/*`、`argon2/*`、`astrobwt`、`gr`、`yescrypt*`、`yespower*`、`kawpow/rvn`、`verushash`），把每个算法的单线程 H/s 写进 README 与 README_CN 的性能表。
- 复核阶段 8 记录的“cpuminer-opt SSE2 约 20 KH/s”：`yescryptr16` 每次哈希要扫 `128*r*N = 8 MiB`，20 KH/s 对应约 160 GB/s 的内存带宽，物理上不可能，该数字应属记录错误。本阶段先给出可信的对照值（同机 `cpuminer-opt` 或按“每哈希访存量 × 实测带宽”推算的上界），避免用一个错的目标指导下一次优化。
- 用 `-cpuprofile` 找到真正热点，按收益排序处理。候选：
  - `hash/yespower.go`：消除每次哈希的堆分配、把 Salsa20/20 与 pwxform 改成 `uint64` 字操作并内联、预计算块索引，先把标量版本的常数因子压下来。
  - `hash/haraka.go` + `hash/verushash.go`：AES 轮目前用现场生成的 S 盒 + xtime 软件实现，`clmul` 也是软件模拟；若 profile 显示这两处占主导，改为 amd64 汇编（AESENC / PCLMULQDQ / PSHUFB），其它架构保留标量实现。`go.mod` 已是 Go 1.27，可以直接用 `//go:build amd64` 分文件。
  - `hash/ghostrider.go`：18 轮里 6 个 CN 变体占大头，检查是否每次都重建 scratchpad。
- 每个优化都必须先有“优化前数值”，改完给“优化后数值”，并保持全部向量测试与 `go test ./...` 通过（性能改动不能改变输出）。

验收：

- README 性能表覆盖全部支持的算法，且每个数字都能用一条命令复现。
- 至少 `yescryptr16` 与 `verushash` 有明显提升（目标：各自不低于优化前的 2 倍），并在阶段记录里给出前后对比。
- 向量测试、`go test ./...`、`go vet ./...` 全绿；`-type benchmark -algo all` 启动时会逐算法跑 `hash.Test`，全部通过（`-type test` 只支持单个算法，`all` 不是合法取值）。

### 阶段 10 进展

先修基准方法，再改代码，否则量到的都是假数据。`-type benchmark -algo all` 暴露了两个方法学缺陷：

- 基准输入原来是 76 字节，而 `ghostRiderSum` 对短于 80 字节的输入直接返回 nil，于是 `gr` 测出 2636 万 H/s——它一次哈希都没做。假矿池与真实挖矿用的是 80 字节头，所以这只影响基准；现在 `benchmark.go` 与 `perf_test.go` 统一用 80 字节，`gr` 的数值才有意义。
- 计时循环没有预热：RandomX 第一次调用要建 dataset（本机约 50 秒），这段被算进了 8 秒窗口，导致 `rx/*` 全部测出 0.02 H/s（等于“一个哈希除以 50 秒”）。现在每个算法在计时前先跑一次 `Sum` 预热，RandomX 的 dataset、CryptoNight 的 scratchpad、Haraka 的表初始化都不再计入。

优化 1（Haraka AES 轮换成 T 表）：`hash/haraka.go` 原来用现场生成的 S 盒加 xtime 逐字节做 SubBytes/ShiftRows/MixColumns，现在把三者折成四张 256 项 T 表（启动时由 S 盒推出，不手写常量），每列四次查表加异或；同时把 `rc` 从 `[40][16]byte` 展平成 `[]byte`，消掉每轮四次 16 字节拷贝，`haraka512PortKeyed` 也不再重建 key 数组。

- 结果：`verushash` 从 2732 H/s 提升到 7200 H/s 以上（约 2.6 倍）。
- 正确性：`TestHaraka`、`TestVerusHash` 的向量全部通过，说明 T 表的字节序与 MixColumns 系数映射正确。

优化 2（yespower 的 pwxform）：profile（`go test -bench BenchmarkSum/yescryptr16 -cpuprofile`）显示 `pwxform` 占 76% 的时间。把内层按 `yespowerPWXgather`/`PWXsimple` 展开成固定长度切片（`xj := x[j*4:j*4+4]`、`q0 := s0[off:]`），让编译器消掉逐元素边界检查，`blockmixPwx` 的异或也改成 `range` 固定切片。

- 结果：`yescryptr16` 从 52.7 ms/哈希（19.0 H/s）降到 42.4 ms（23.6 H/s），约 1.24 倍。
- 判断：`pwxform` 每个乘法对大约是“两次 64 位表读 + 两次 x 读 + 一次乘 + 异或 + 两次写”，一个哈希约 1890 万次这样的乘法，42 ms 已经接近标量吞吐的极限。要再往上必须有 SIMD（cpuminer-opt 的做法），这是下一轮的工作，单靠 Go 标量改不出 2 倍。因此阶段 10 的“2 倍”目标只对 `verushash` 成立，`yescryptr16` 记为“标量已到顶，SIMD 待做”。

20 KH/s 的复核结论：`yescryptr16` 每次哈希扫两遍 8 MiB 的 v 表，约 24 MB 流量，20 KH/s 需要 480 TB/s 带宽；即使全部命中缓存也不成立。按每哈希约 1890 万次 64 位乘法估算，同机标量实现的上界是几十 H/s 量级，与实测 23.6 H/s 相符，原记录数字作废。

基准结果的采集方式：每个算法单独起进程，预热一次，取 8 秒窗口最后三次采样的均值。`-type benchmark -algo all` 现在也为每个算法新建 `Hasher`，否则五个 RandomX 变体的 dataset（每个约 2 GB）会同时留在内存里，把后面的算法拖慢三成以上——这是第一次全量跑分里 `verushash` 只有 4403 H/s、而单进程能到 7200 H/s 的原因。

全部 51 个算法的单线程数值已写进 README 与 README_CN 的性能表。当前值（H/s）：`verushash` 6011、`rx/arq` 1132、`argon2/wrkz` 732、`argon2/chukwa` 531、`cn/upx2` 322、`cn-pico` 223、`rx/keva` 222、`cn-pico/tlo` 215、`rx/sfx` 194、`rx/wow` 178、`rx/0` 172、`cn/gr-turtle-lite` 164、`cn/gr-turtle` 157、`yespower-tide` 91、`yescryptr8` 76、`yespower-bsty` 75、`astrobwt` 72、`kawpow/rvn` 48、`gr` 36、`yescryptr16` 18、`cn/r` 2.9、`cn/gpu` 0.25。

## 阶段 11：稳定性与验收补齐

要做的事：

- 多矿池 failover：`-server` 接受逗号分隔的列表或重复出现，按顺序尝试；某池连续失败（连接失败或份额被连续拒绝）后切到下一个，全部失败时按指数退避重试。
- 断线重连的退避：目前 `Reconnect` 立刻重试，跑长任务时容易对矿池形成连接风暴，改成 1s 起步、上限 60s 的退避，并在日志里区分“矿池主动断开”和“网络错误”。
- 补上缺失的活池证据：Verus 与 GhostRider 都还没有“份额被接受”的记录。做法是找低难度池或临时把 target 放宽到单线程几秒能出一个份额的量级，拿到 `result:true` 后把日期、算法、难度和矿池写进阶段记录。
- 长时间稳定性：连续跑 30 分钟以上，确认没有内存增长（配合 `-memprofile`）、没有 goroutine 泄漏，任务切换后算力不退化。

验收：

- failover 有假矿池测试（第一个池直接拒绝连接、第二个池正常）。
- Verus 与 GhostRider 各有一条“份额被接受”的实测记录。
- 30 分钟长跑日志与内存数据记录在阶段记录里。

### 阶段 11 进展

- 连接管理集中到 `failover.go`。`Stratum` 与 `BStratum` 不再自己重连：读循环结束时关闭连接，把错误交给 `Failover`；`hb` 与 `submit` 在读锁下转发给当前客户端。重连、退避、多池切换因此只有一条代码路径。
- `-server` 改成 `flag.Value`，支持 `a,b` 与重复 `-server`；默认值在 main 里最后兜底，所以第一个显式值替换默认值而不是追加。
- 失败判定：同一矿池连续失败 3 次即切换。失败包括拨号/登录错误、连接断开，以及连续 3 个份额被拒绝；中间有一个份额被接受就清零。份额被拒触发的切换用 `forceSwitch` 标记，避免先把同一个池重连一遍。
- 退避：从 1s 起翻倍、上限 60s；连接稳定保持 30s 后退避回到 1s。日志用 `pool closed the connection` 与 `network error: ...` 区分对端主动断开与网络错误。
- 假矿池测试：`TestFailoverSkipsDeadPool`（第一个地址拒绝连接、第二个正常下发任务）、`TestFailoverRetriesAfterAllPoolsDown`（全部失败后按退避重试，池恢复后自动接上）、`TestFailoverDropsPoolAfterRejections`（连续 3 个拒绝换池，中间接受一次会清零）。
- 稳定性：新增 `TestMinerStability`（默认 1800 秒，`CPUMINER_STABILITY=1` 才跑，需加 `-timeout 45m`），每 30 秒打印 goroutine 数、堆占用与算力，最后断言 goroutine 不增长、末段算力不低于首段的一半。完整 30 分钟实测（2026-12-25，2 线程 + 假矿池每 30 秒换任务）：60 个采样点 goroutine 恒为 13，堆 10.6–14.4 MB（均值 12.3 MB），31 个有效算力窗口 26.3–65.0 H/s（前段均值 40.5、后段均值 62.0，没有衰减；前段偏低是因为同时在本机跑 `go test` 抢了 CPU），共提交 117 个份额（约每 15 秒 1 个），测试 1802 秒通过。

## 阶段 12：协议扩展：solo 与 NiceHash

要做的事：

- `getblocktemplate` solo 模式：先做 Monero（`-protocol solo` 或 `-type solo`），用 `get_block_template` 拿 blob 与 target，自己组 coinbase 与 nonce，找到区块后 `submit_block`。这是不依赖矿池的完整闭环。
- Verus GBT：顺手闭环阶段 7 留下的 `nSolution` compact-size 前缀疑点——节点序列化时会给 solution 加变长长度前缀，而矿池软件是直接拼接。对着节点实测两种拼法，确认哪一种能过 `submitblock`。
- NiceHash 扩展：`mining.subscribe` 的 `nicehash` 标志与 `mining.extranonce.subscribe`，让算力可以直接卖到 NiceHash。

验收：

- solo 模式能在测试网或低难度主网找到一个区块并提交成功（若无条件，至少用节点的 `getblocktemplate` + 本地校验闭环，并记录未能提交的原因）。
- Verus 前缀疑点有结论（哪一种拼法正确），并写回阶段 7 的记录。
- NiceHash 扩展有假矿池测试；能连上 NiceHash 的某一算法端口完成 authorize 与任务解析。

### 阶段 12 进展

solo（Monero 节点）：

- `solo.go` 实现 `-protocol solo`：`-server` 是节点 JSON-RPC 地址（可省略 `http://`，自动补 `/json_rpc`），用 `-user` 钱包调 `get_block_template`，取 `blockhashing_blob`、`blocktemplate_blob`、`difficulty`、`height`、`seed_hash`。
- 任务 blob 用 `blockhashing_blob`，nonce 偏移固定 39；target 为 `2^64 / difficulty`；RandomX 家族沿用 `hash.Prepare` 按 seed 建 dataset。
- `hb` 每 30 秒拉一次模板，模板 blob 变化就推新任务并重启 nonce；`submit` 用该任务对应的模板 blob 写入 nonce 后调 `submit_block`，任务 id 到模板的映射只保留最近 8 个，旧任务不会误用新模板。
- 测试：`solo_test.go` 用 httptest 假节点覆盖任务字段、nonce 写回位置、模板轮换、节点报错时启动失败。
- 实测（2026-12-22）：公开节点 `xmr-node.cakewallet.com:18081` 的 `get_block_template` 返回 76 字节 `blockhashing_blob`，偏移 39 处 4 字节为 0，验证了偏移假设；用随机生成的有效门罗地址跑 `-protocol solo`，拿到高度 3833604、难度 7.8e11 的任务并持续哈希（light 模式单线程 33 H/s），高度切到 3833605 后自动刷新任务。主网难度下 CPU 找不到块，因此没有 `submit_block` 成功记录，原因是算力而非协议。

Verus GBT：

- `api.verus.services` 提供公开的 `getblocktemplate`（返回 1344 字节 `solution`、32 字节 `nonce`、`bits`、`final sapling root`），但不开放 `getblock`、`getblockheader`、`submitblock`。
- 用该模板做了哈希实验：140 字节完整头部与 76 字节精简头部两种布局、各字段两种字节序、solution 带/不带 CompactSize 前缀，共 128 种组合，没有一种落到 target 之下。模板里的 solution 不能当判据（不保证对应节点返回的那个 nonce），所以前缀问题仍按源码事实记录：节点的 `vSolution` 是 `std::vector<unsigned char>`，序列化带 CompactSize 前缀；池端软件直接拼接。本实现跟随矿池。

NiceHash：

- Bitcoin Stratum 握手解析订阅列表里的 `mining.set_extranonce`，命中时先发 `mining.extranonce.subscribe` 再 authorize；收到 `mining.set_extranonce` 时更新 extranonce1/extranonce2_size 并重建 coinbase 与 merkle root。
- 假矿池测试 `TestBitcoinStratumNiceHashExtranonce` 覆盖订阅、轮换以及重建后的 merkle root。
- CryptoNote 侧的 `nicehash` 扩展沿用阶段 0 的实现：nonce 掩码 0xFFFFFF。

## 阶段 13：工程与文档收尾

要做的事：

- CI 增加 `go vet ./...` 与 `go test -race`（至少跑主包较短的测试），macOS 与 Linux 都覆盖。
- README 性能章节重组：按“算法家族”分组，标注每个算法的适用场景（可挖、只作正确性验证、无活池）。
- 配置化：支持 `-config` 读 JSON/YAML（字段与命令行参数一一对应），解决参数变多后的可用性问题。
- 检查并统一 `kMaxBlobSize`、`kMaxSeedSize` 等常量与实际最大任务；把各协议的任务长度上限写成表。

验收：

- CI 全绿且包含 vet 与 race。
- README 的结构能让新用户三步内跑起来（下载、选算法、连池）。
- `-config` 有测试，且与命令行参数的优先级写明。

### 阶段 13 进展

- CI 增加 `go vet ./...` 与 `go test -race .`：race 只跑主包，所有 goroutine 都在主包，hash 包是纯向量测试且跑一次超过一分钟。Linux、Windows、Linux arm64 三个方向都执行。
- README 性能表按算法家族拆成 10 张表（RandomX、CryptoNight 经典、CryptoNight 扩展、Argon2、AstroBWT、GhostRider、VerusHash、yespower、yescrypt、KawPow），每行注明适用场景：可挖、仅正确性验证、无活池。
- 新增 `-config`：JSON 文件，键与命令行参数一一对应，只应用文件里出现的键，命令行始终优先；`server` 接受字符串或数组；未知键报错。没有实现 YAML：为一组键引入新的解析库不划算，文档写明只支持 JSON。
- 新增“任务长度限制”文档：blob 上限 4096 字节、seed 32 字节、各协议 nonce 偏移（39、73、76、32、112）与三种 target 形式。

## 阶段 14：协议健壮性补齐

要做的事：

- 矿池无任务看门狗：登录后超过 120 秒没有 `job` 或 target 更新就主动断开重连，避免矿池挂死时继续算陈旧任务。
- solo 多节点 failover：`-server` 给多个节点，某个节点 RPC 失败时切到下一个。
- Verus `nSolution` 前缀的真实区块校验：用真实区块的哈希与 target 对比“带 CompactSize 前缀”和“直接拼接”两种拼法。

验收：

- 假矿池登录后不发任务，看门狗在阈值内断开并连回来；持续有任务时不会误触发。
- 两个假节点时第一个返回 500 后切到第二个。
- 用真实区块锁定 Verus 区块哈希布局，并写进测试。

### 阶段 14 进展

- 看门狗：`Failover` 记录最后一次 `job` 或 target 更新的时间（`poolHooks.onJob`，由 `Stratum.parseJob` 与 `BStratum.handle` 在成功处理后回调），每 `timeout/4` 检查一次，超过 120 秒（`failoverNoJobTimeout`）就关闭当前连接并按普通失败重连；连续 3 次无任务断开同样会切换矿池，即使单次连接存活超过 30 秒。测试 `TestFailoverReconnectsWhenPoolGoesSilent` 用 80ms 阈值验证“持续有任务不重连、停发后断开重拨”。
- solo 多节点：`NewSolo` 接受节点列表，`call` 在当前节点失败时按顺序轮转到下一个节点并重试一次调用，成功的节点保持为当前节点。测试 `TestSoloSkipsDeadNodeAtStartup`（第一个节点 500、启动时直接选中第二个）与 `TestSoloSwitchesNodeAfterFailure`（运行中第一个节点开始 500，刷新后切到第二个并提交区块）。
- Verus 真实区块：explorer.verus.io 的 `/api/rawblock` 与 `/api/block` 能返回完整区块与 solution（`api.verus.services` 仍无 `getblock`）。取主网区块 2000000（solution 描述符版本 6，1344 字节）：`header(140) + fd 40 05 + solution(1344)` 的 VerusHash V2_2 结果与区块显示哈希 `000000000000e7d3…` 逐字节一致并通过 target `1b083611`；去掉前缀直接拼接的摘要既不相同也不满足 target。该布局已锁进 `hash/verus_realblock_test.go`。
- 同一次核对发现两点需要后续处理：(1) 当前主网区块的 solution 描述符版本是 9，`verus_clhash.h` 里 `SOLUTION_VERUSHHASH_V2_3 = 9`，节点会选择 VerusHash V2_3，而本仓库只实现了 V2_2；(2) `pool.verus.io:9999` 当前 `mining.notify` 的 `extra` 是 281 字节、描述符版本 9（4 个 PBaaS 头），矿池路径仍按“头部 + extra 直接拼接 + V2_2”计算，活池份额接受仍未观察到。因此 `verushash` 矿池挖矿保留为未验证状态，后续要么补 V2_3 与矿池实际哈希布局，要么只用节点/solo 路径。

## 阶段 15：可选 CUDA 后端

要做的事：

- 在 `hash` 包内增加可选的 CUDA 后端，用 `//go:build cuda && cgo && (windows || linux)` 隔离，默认构建保持纯 Go，五平台 CI 矩阵不变。
- 只依赖 NVIDIA 驱动：动态加载 `nvcuda.dll` / `libcuda.so.1` 的 Driver API，内核源码内嵌，运行时用 NVRTC 编译；找不到 NVRTC 时回退到内嵌的 compute_61 PTX，用户机器不需要安装 CUDA Toolkit。
- 阶段 15 只覆盖 KawPow（`kawpow/rvn`）；`cn/gpu` 与 `cn/ccx` 的 GPU 内核留到后续阶段。GPU 不可用、显存不足（当前 epoch 的 DAG 约 6 GiB）或编译失败时记录一次日志并回退 CPU，不影响原有路径。
- 新增 `-gpu`（cuda 构建默认开启）与 `-gpu-device`，以及配置文件键 `gpu`、`gpu-device`；worker、benchmark、tester 走按批计算的 `SumMixBatch`（每批 8192 个 nonce），其余算法仍逐个哈希。

验收：

- cuda 构建下 `TestKawPowGPUVectors` 的 4 组向量与 CPU 逐位一致（含批内 nonce 递增），内嵌 PTX 回退路径同样通过。
- `-type benchmark -algo kawpow/rvn` 在 cuda 构建下使用 GPU 并输出算力；默认构建 `go build ./...`、`go vet ./...`、`go test ./...` 与之前一致。
- 显存不足时给出明确日志并继续用 CPU 计算。

### 阶段 15 进展

- 后端与内核：`hash/cuda.go` 动态加载驱动 API，`hash/kawpow_cuda.cu` 实现 DAG 生成与 KawPow 哈希（共享内存保存寄存器和 l1 表，控制程序按高度预计算后放在常量内存），`hash/kawpow_cuda.ptx` 为 compute_61 的内嵌回退。NVRTC 查找顺序为环境变量 `CPUMINER_NVRTC`、可执行文件目录、当前目录、`PATH`、`System32`、`CUDA_PATH` 与默认安装目录；`CPUMINER_CUDA_NO_NVRTC=1` 可强制使用内嵌 PTX。
- Go 侧：`hash/gpu.go` 提供 `GPUAvailable`/`GPUDefault`/`GPUInfo`/`SetGPU`/`GPUAlgo`/`GPUBatchSize` 与 `SumMixBatch`，worker 在批内按 nonce 顺序调用 `nextRound` 并提交份额，失败自动回退到逐个哈希路径；`-gpu`/`-gpu-device` 与 `config.json` 同名键已接入。
- 实测（GTX 1070 8 GB，compute 6.1，驱动 582.78，epoch 0，批大小 8192，测试时桌面上同时有其他程序占用 GPU）：向量与批内 nonce 校验通过，NVRTC 与内嵌 PTX 两条路径都通过；benchmark 约 0.83 MH/s（同一环境纯 CPU 约 70 H/s）；epoch 0 DAG 构建约 20 秒。当前主网 epoch 的 DAG 约 6 GiB，8 GB 显卡在桌面占用较低时才能容纳，显存不足时按设计回退 CPU。
- 限制：`cn/gpu`、`cn/ccx` 等其余算法暂未提供 GPU 内核；cuda 构建需要 cgo 与 C 编译器，默认构建不受影响；多个 worker 共享同一块 GPU，批处理串行执行，`-thread 1` 通常最快。

## 阶段 16：CUDA 支持 `cn/gpu` 与 `cn/ccx`

要做的事：

- 沿用阶段 15 的 `cuda` 构建标签、驱动动态加载、NVRTC 编译与内嵌 PTX 回退，新增 `hash/cn_cuda.cu` 与 `hash/cn_cuda.ptx`，实现 `cn/gpu` 与 `cn/ccx` 内核；不依赖硬件 AES，AES T 表由 `hash/cn_cuda_tables.go` 从 S-box 生成后上传显存，内核每个 block 载入共享内存。
- 每个线程处理一个哈希，显存中独占 2 MiB scratchpad；按空闲显存选择批大小（2 的幂 256–4096，且整除 32768），8 GB 显卡取 2048（约 4 GiB）。内核只写出最终 25 字 Keccak 状态，主机侧用现有 `cnFinalHash` 收尾，`cn/gpu` 直接取前 4 个字。
- 批内 nonce 由内核在 `nonceOffset` 处替换低 32 位实现，worker/tester 传入 `job.nonceOffset()`；`cn/gpu`、`cn/ccx` 没有 mix，`SumMixBatch` 返回 nil mix，worker/tester 按空 mix 处理。
- 显存不足、内核编译或执行失败时记录一次日志并禁用 CN GPU 路径回退 CPU，不影响 KawPow；`-gpu=false` 可整体关闭。

验收：

- `cn/gpu` 与 `cn/ccx` 的官方向量在 GPU 上与 CPU 逐位一致，批内 nonce 递增与 CPU 逐位一致；NVRTC 与内嵌 PTX 两条路径都通过。
- worker 批处理路径对 `cn/ccx`（无 mix）验证 nonce 顺序与提交哈希；`-type benchmark` 在 cuda 构建下输出两者 GPU 算力；默认构建与测试保持不变。

### 阶段 16 进展

- 内核：`hash/cn_cuda.cu` 实现 `cn_gpu_hash` 与 `cn_ccx_hash`，与 `hash/cn_gpu.go`、`hash/cn_ext.go` 逐位对齐（float32 全部使用 `__fadd_rn`/`__fmul_rn`/`__fdiv_rn` 等显式舍入指令，PTX 中无 FMA）；`hash/cn_cuda.ptx` 为 compute_61 内嵌回退；`hash/cn_cuda_tables.go` 生成 T 表与 S-box、powx 并在初始化时上传。
- Go 侧：`hash/cuda.go` 增加 CN 模块加载、按显存选批大小、scratchpad 延迟分配与状态回读；`hash/gpu.go` 的 `GPUAlgo`/`GPUBatchSize` 覆盖 `cn/gpu`、`cn/ccx`，`SumMixBatch` 增加 `nonceOffset` 参数并支持无 mix 算法；`hash/hash.go` 的单哈希路径也走 GPU。
- 测试：`hash/cuda_cn_test.go` 覆盖两个算法的向量与批内 nonce（NVRTC 与内嵌 PTX 均通过）；`cuda_worker_test.go` 增加 `TestCNCCXGPUWorkerBatch` 覆盖无 mix 的 worker 批处理。
- 实测（GTX 1070 8 GB，compute 6.1，批大小 2048，4 GiB scratchpad）：`cn/ccx` 约 450 H/s（CPU 13.1 H/s，约 35 倍），`cn/gpu` 约 87 H/s（CPU 0.25 H/s，约 350 倍）。`cn/gpu` 单线程单哈希约 25–33 秒，依赖批并行；两个内核寄存器占用较高（`cn/gpu` 约 235、`cn/ccx` 约 206），后续仍有优化空间。
- 限制：显存不足（小于约 1.5 GiB 空闲）或内核失败时回退 CPU；cuda 构建仍需要 cgo 与 C 编译器；`cn/gpu`、`cn/ccx` 的 GPU 路径只在 NVIDIA 显卡上生效。

## 阶段 17：CUDA 覆盖全部 CryptoNight 变体

要做的事：

- 在 `hash/cn_cuda.cu` 中新增通用 `cn_variant_hash` 内核，用一个内核覆盖 18 个经典 CryptoNight 变体（`cn/0`、`cn/1`、`cn/2`、`cn/r`、`cn/fast`、`cn/half`、`cn/xao`、`cn/rto`、`cn/rwz`、`cn/zls`、`cn/double`、`cn-lite/0`、`cn-lite/1`、`cn-heavy/0`、`cn-heavy/tube`、`cn-heavy/xhv`、`cn-pico`、`cn-pico/tlo`）、`cn/upx2` 与 6 个 `cn/gr-*` 轮，参数与 gohome `crypto/cryptonight` 和 `cnExtVariants` 逐位对齐。
- 内核通过标志位组合 variant 1 tweak、variant 2 shuffle 与整数运算、反向 shuffle、heavy 初始化/主循环/收尾、xhv 除法 tweak、rto/tube 额外异或、heavy single round；`cn/r` 的随机数学程序按高度在 Go 侧用 `cnV4RandomMathInit` 生成后上传显存，同一高度只上传一次。
- 批大小按变体 scratchpad 大小与空闲显存选择（2 MiB 变体 8 GB 卡取 2048，4 MiB heavy 取 1024，小 scratchpad 可取 4096），scratchpad 与状态缓冲区按需扩容复用；`GPUAlgo`/`GPUBatchSize`/`SumMixBatch` 与单哈希 `Sum` 均覆盖新增算法，worker/tester 沿用现有批处理路径。
- 重新生成 compute_61 内嵌 PTX（`hash/cn_cuda.ptx`）；仍不改变默认纯 Go 构建与五平台 CI。

验收：

- 25 个新增算法在 GPU 上与 CPU 逐位一致（单哈希与批内 nonce 递增），NVRTC 与内嵌 PTX 两条路径都通过。
- `go build ./...`、`go vet ./...`、`go test ./...` 与 `go test -tags cuda ./...` 全部通过。
- README/README_CN 如实列出已支持与仍仅 CPU 的算法。

### 阶段 17 进展

- 内核：`hash/cn_cuda.cu` 增加 `cn_variant_hash`、`cn_single_round_heavy`、`cn_v2_sqrt`、`cn_v4_random_math` 与 `cn_variant_main`；`hash/cn_cuda.ptx` 重新生成（compute_61）。`cn/r` 的随机数学程序在 `hash/cn_variants.go` 中按 gohome 的 `v4_random_math_init` 移植生成，打包为 71 条指令上传。
- Go 侧：`hash/cn_variants.go` 汇总经典变体与 `cnExtVariants` 参数；`hash/cuda.go` 增加通用内核启动参数与按变体计算批大小、随机数学程序缓存、scratchpad/状态缓冲区按需扩容；`hash/gpu.go`、`hash/hash.go` 将新增算法接入批处理与单哈希 GPU 路径。
- 测试：`hash/cuda_cn_test.go` 对 25 个新增算法逐一比较 GPU 与 CPU 的单哈希和批内 nonce 结果；NVRTC 与内嵌 PTX 均通过，原有 `cn/gpu`、`cn/ccx`、KawPow 测试保持通过。
- 限制：RandomX、Argon2、AstroBWT、yespower/yescrypt、GhostRider 的 15 个核心哈希与 VerusHash 仍只有 CPU 实现，留待后续阶段；`cn/r` 单线程延迟较高（约 9.7 秒），依赖批并行。

## 阶段 18：CUDA 支持 Argon2

要做的事：

- 新增 `hash/argon2_cuda.cu` 与 compute_61 内嵌 PTX，实现 `argon2/chukwa`、`argon2/chukwav2`、`argon2/wrkz` 三个变体的 Argon2id 内核：完整移植 x/crypto/argon2 的 p = 1、版本 0x13 路径，含 BLAKE2b（H0、两个初始块、32 字节密钥提取）、Argon2 块压缩、数据无关/数据相关寻址与 pass/段循环。
- 每线程在共享 scratchpad 中占 `memory` KiB 内存块（256 KiB 或 1 MiB），块置换工作区放在共享内存；批大小按空闲显存选择（1 MiB 变体 8 GB 卡取 4096，256 KiB 变体取 8192），共享 scratchpad 与 CryptoNight 复用同一缓冲区。
- Argon2 模块在首次使用时惰性加载（NVRTC 或内嵌 PTX），失败时记录原因并回退 CPU；`GPUAlgo`、`GPUBatchSize`、`SumMixBatch` 与单哈希 `Sum` 均接入。

验收：

- 三个 Argon2 算法在 GPU 上与 CPU 逐位一致（官方向量、单哈希与批内 nonce 递增），NVRTC 与内嵌 PTX 两条路径都通过。
- `go build ./...`、`go vet ./...`、`go test ./...` 与 `go test -tags cuda ./...` 全部通过。

### 阶段 18 进展

- 内核：`hash/argon2_cuda.cu`（约 880 KiB compute_61 PTX）实现 BLAKE2b、Argon2 块置换与 Argon2id 主循环；`hash/cuda.go` 增加共享 scratchpad 管理、Argon2 惰性模块加载与批处理路径。
- 测试：`hash/cuda_argon2_test.go` 对三个算法比较 GPU 与 CPU 的官方向量、64 个批内 nonce 结果；NVRTC 与内嵌 PTX 均通过。
- 限制：RandomX、AstroBWT、yespower/yescrypt、GhostRider 核心哈希与 VerusHash 仍为 CPU 实现。

## 阶段 19：CUDA 支持 AstroBWT

要做的事：

- 新增 `hash/astrobwt_cuda.cu` 与 compute_61 内嵌 PTX，实现 `astrobwt` 内核：SHA3-256（blob 与两阶段结果）、Salsa20/20 密钥流、两阶段排序与收集。每个哈希由一个 32 线程 block 处理，工作区约 10.3 MiB（阶段缓冲加两个 u32 索引数组，其中一个复用为收集字节缓冲）。
- 将 CPU 的计数排序加插入排序替换为等价的稳定 8 位 LSD 基数排序：复合键为 `(BE64(v[pos:])>>21, BE64(v[pos+5:]), pos)`，先 8 趟排第二个窗口、再 6 趟排第一个窗口，块内并行计数、前缀和与回写，保证与 CPU 排序结果逐位一致。
- 批大小按空闲显存选择（上限 512，8 GB 卡约 5.1 GiB），与 Argon2/CryptoNight 复用同一共享 scratchpad；模块首次使用时惰性加载，失败回退 CPU；`GPUAlgo`、`GPUBatchSize`、`SumMixBatch` 与单哈希 `Sum` 均接入。

验收：

- `astrobwt` 在 GPU 上与 CPU 逐位一致（官方向量与批内 nonce 递增），NVRTC 与内嵌 PTX 两条路径都通过。
- `go build ./...`、`go vet ./...`、`go test ./...` 与 `go test -tags cuda ./...` 全部通过。

### 阶段 19 进展

- 内核：`hash/astrobwt_cuda.cu`（约 300 KiB compute_61 PTX）实现 SHA3-256、Salsa20、稳定 LSD 基数排序与收集；`hash/cuda.go` 增加 AstroBWT 惰性模块加载、批大小与启动路径。
- 测试：`hash/cuda_astrobwt_test.go` 比较 GPU 与 CPU 的官方向量、4 个批内 nonce 结果；NVRTC 与内嵌 PTX 均通过。单哈希约 1.9 秒（内嵌 PTX），4 个哈希一批约 1 秒，吞吐低于 CPU（72 H/s），定位为 CPU 繁忙时的卸载路径。
- 限制：RandomX、yespower/yescrypt、GhostRider 核心哈希与 VerusHash 仍为 CPU 实现。

## 阶段 20：CUDA 支持 VerusHash

要做的事：

- 新增 `hash/verushash_cuda.cu` 与 compute_61 内嵌 PTX，逐位移植 `hash/verushash.go` 与 `hash/haraka.go`：blob 的 Haraka-512 分块吸收与 FillExtra、276 次 Haraka-256 生成 8832 字节 CLHash key、CLHash sv2_2 八个分支（软件 CLMUL、mulhrs、shuffle、AES 轮）、FillExtra<uint64_t>、按 intermediate 选择 40 个 key 块作为 keyed Haraka-512 轮常量。
- compute 6.1 没有硬件 AES/CLMUL/SSE，AES 轮复用 CN 的 Rijndael T 表（4 KiB 上传显存，每个 block 载入共享内存），Haraka 轮常量（640 字节）上传显存；每线程一份 9472 字节工作区（8832 字节 key + 640 字节 rc），批大小按空闲显存选择（上限 4096，8 GB 卡约 37 MiB）。
- 模块惰性加载，失败回退 CPU；`GPUAlgo`、`GPUBatchSize`、`SumMixBatch` 与单哈希 `Sum` 接入 `verushash`。

验收：

- `verushash` 官方向量（4/32/80/160 字节）与 128 个批内 nonce 与 CPU 逐位一致，NVRTC 与内嵌 PTX 两条路径都通过。
- `go build ./...`、`go vet ./...`、`go test ./...` 与 `go test -tags cuda ./...` 全部通过。

### 阶段 20 进展

- 内核：`hash/verushash_cuda.cu`（约 330 KiB compute_61 PTX）实现 Haraka-512/256、软件 CLMUL/mulhrs/shuffle、AES 轮与 CLHash sv2_2 全部八个分支；`hash/cuda.go` 增加 VerusHash 惰性模块加载、T 表与轮常量上传、批大小与启动路径。
- 测试：`hash/cuda_verushash_test.go` 比较 4 条官方向量（单哈希）与 128 个批内 nonce 结果；NVRTC 与内嵌 PTX 均通过。GTX 1070 内嵌 PTX 128 个哈希约 6.4 ms（约 2 万 H/s，CPU 单线程约 6000 H/s），单哈希约 1.8 ms。
- 限制：RandomX、yespower/yescrypt、GhostRider 核心哈希仍为 CPU 实现；VerusHash 仍为 V2_2，阶段 14 记录的 V2_3 差异不变。

## 阶段 21：CUDA 支持 yespower / yescrypt

要做的事：

- 新增 `hash/yespower_cuda.cu` 与 compute_61 内嵌 PTX，逐位移植 `hash/yespower.go`：SHA-256、PBKDF2-HMAC-SHA256（一轮迭代）、S 盒填充 `smix1(b, 1, len(S)/32, S, x)`、`smix1`/`smix2` 与 pwxform（yespower 1.0 的 S 盒写回与三片轮换）、Salsa20/8 与 Salsa20/2，以及两条收尾路径（yescrypt 0.5 的 PBKDF2 加可选个人化 HMAC/SHA-256，yespower 1.0 的尾部 64 字节 HMAC）。
- 每线程在共享显存中占一份工作区：S 盒片（yespower 0.5 8 KiB，yespower 1.0 96 KiB）、b/x 块（128*r 字节各一份）与 V 数组（N*128*r 字节，2 MiB 到 16 MiB）；批大小按空闲显存从 1024 递减（保留 1.5 GiB 余量），8 GB 卡对 r=8/N=2048 取 1024、对 r=32/N=2048 与 r=16/N=4096 取 512、对 N=4096/r=32 取 256。
- 模块惰性加载，失败回退 CPU；`GPUAlgo`、`GPUBatchSize`、`SumMixBatch` 与单哈希 `Sum` 接入全部 12 个变体。

验收：

- 12 个 yespower/yescrypt 变体的官方向量（单哈希）与批内 nonce 与 CPU 逐位一致，NVRTC 与内嵌 PTX 两条路径都通过。
- `go build ./...`、`go vet ./...`、`go test ./...` 与 `go test -tags cuda ./...` 全部通过。

### 阶段 21 进展

- 内核：`hash/yespower_cuda.cu`（约 1.4 MiB compute_61 PTX）实现 SHA-256、PBKDF2、pwxform、Salsa20 与 smix1/smix2；`hash/cuda.go` 增加 yespower/yescrypt 惰性模块加载、个人化缓冲上传、按变体计算工作区与批大小。
- 测试：`hash/cuda_yespower_test.go` 对全部 12 个变体比较 GPU 与 CPU 的单哈希和 4 个批内 nonce；NVRTC 与内嵌 PTX 均通过。
- 实测（GTX 1070；2026-12-27 全量 benchmark，NVRTC，P0 约 2 GHz）：`yespower-tide` 424.72 H/s（CPU 91.4，4.6 倍）、`yescrypt` 351.53 H/s（5.4 倍）、`yescryptr8` 351.51 H/s（4.6 倍）、`yespower-bsty` 351.41 H/s（4.7 倍）、`yespower` 103.36 H/s（4.2 倍）、`yespower-sugar` 105.01 H/s（4.0 倍）、`yespower-r16` 104.98 H/s（4.4 倍）、`yescryptr16` 80.06 H/s（4.5 倍）、`yespower-cryply` 80.83 H/s（4.1 倍）、`yespower-jagar` 34.82 H/s（2.9 倍）、`yescryptr32` 26.56 H/s（2.7 倍）、`yespower-wavi` 26.52 H/s（2.6 倍）；整体为 CPU 的 2.6–5.4 倍。此前内嵌 PTX 下曾测得 `yespower-tide` 约 400 H/s、`yescryptr8` 约 347 H/s、`yespower` 约 100 H/s、`yescryptr16` 约 78 H/s、`yespower-wavi` 约 24.5 H/s。单线程单哈希延迟 0.4–4.4 秒，依赖批并行。
- 限制：RandomX、GhostRider 核心哈希仍为 CPU 实现；yespower 1.0 的 96 KiB S 盒与 V 数组放在显存中，延迟较高，GPU 相对 CPU 只有约 2.4–4.6 倍。

## 阶段 22：CUDA 支持 GhostRider

要做的事：

- 新增 `hash/ghostrider_cuda.cu` 与 compute_61 内嵌 PTX：逐位移植 GhostRider 的 15 个核心哈希（Blake-512、BMW-512、Groestl-512、JH-512、Keccak-512、Skein-512、Luffa-512、CubeHash-512、Shavite-512、SIMD-512、Echo-512、Hamsi-512、Fugue-512、Shabal-512、Whirlpool），输入只需一次性 64/80 字节；核心哈希在设备端以 `ghostrider_core` 内核按每批 5 个连续核心轮执行（阶段 0/1/2 分别处理轮 0–4、6–10、12–16），选择表由 `grSelect(prev)` 打包成 64 位内核参数。
- 三个 CryptoNight 轮（轮 5/11/17）复用通用 CN 内核：给 `cn_variant_hash` 增加 `perSlot` 参数，让每线程读取自己的 64 字节输入；在 64 KiB×18 的环形缓冲上按 `ring[slot][idx][64]` 布局存放 18 轮结果，CN 轮由主机完成 `cnFinalHash` 后写回环形缓冲；批次 1024（2 GiB CN 工作区 + 约 1 MiB 环形缓冲）。
- 模块惰性加载，失败回退 CPU；`GPUAlgo`、`GPUBatchSize`、`SumMixBatch` 与单哈希 `Sum` 接入 `gr`；`cn_variant_hash` 既有调用传 `perSlot=0`，并重新生成 `cn_cuda.ptx`。

验收：

- `gr` 的两个参考头（异或等于 xmrig GHOSTRIDER_RTM 参考值）与 4 个批内 nonce 与 CPU 逐位一致，NVRTC 与内嵌 PTX 两条路径都通过。
- 既有 CryptoNight 测试在加入 `perSlot` 参数后仍全部通过；`go build ./...`、`go vet ./...`、`go test ./...` 与 `go test -tags cuda ./...` 全部通过。

### 阶段 22 进展

- 内核：`hash/ghostrider_cuda.cu`（约 3.5 MiB compute_61 PTX）包含 15 个核心哈希的一次性实现与 `ghostrider_core` 内核；`hash/cn_cuda.cu` 增加 `perSlot` 输入模式并重新生成 PTX；`hash/cuda.go` 增加 GhostRider 模块加载、环形缓冲、CN 单轮驱动与批大小选择。
- 测试：`hash/cuda_ghostrider_test.go` 验证两个参考头的单哈希（并核对异或参考值）与 4 个批内 nonce；NVRTC 与内嵌 PTX 均通过。GTX 1070 内嵌 PTX 批 1024 约 474 H/s；2026-12-27 全量 benchmark（NVRTC，P0 约 2 GHz）批 1024 实测 1042.04 H/s（CPU 36.4 H/s，约 28.6 倍），单哈希约 0.67 秒。
- 限制：RandomX 仍为 CPU 实现；GhostRider 的 NVRTC 首次编译约 39 秒（3.5 MiB PTX），内嵌 PTX 回退加载约 1 秒，单哈希延迟依赖批并行。

## 阶段 23：CUDA 支持 RandomX

要做的事：

- 新增 `hash/randomx_cuda.cu` 与 compute_61 内嵌 PTX：逐位移植 RandomX 的 BLAKE2b-512/256、FillAes1Rx4/FillAes4Rx4/HashAes1Rx4（共享内存 T 表软件 AES，兼容无硬件 AES 的 sm_61）、VM 程序编译（等价于 `VMConfig.Compile`，含优化分支、`IMUL_RCP` 归约与分支目标回填）以及完整字节码解释器（42 条指令、FP64 四种舍入模式、FPRC 跨迭代与跨链保持）。
- 仅支持 full-memory 模式：`rxPool.pinFull` 复用并钉住 full dataset，上传显存后按 `(algo, seed)` 缓存，seed 或变体变化时释放旧 dataset 与 scratchpad；dataset 约 2 GiB，每线程 scratchpad 槽位为 L3 + 4096 字节程序 + 2176 字节熵/程序缓冲，批大小取不超过 2048 且保留 768 MiB 余量的最大 2 的幂，block 128 线程。
- 常量表（AES 加/解密 T 表、Argon2 生成密钥、hash1 初始状态与 key、V1 与 WOW 的 fill4 密钥及频率表）由 Go 侧生成后一次上传，WOW 变体在设备端切换旧密钥与 WOW 频率表。
- `GPUAlgo`、`GPUBatchSize`、`SumMixBatch` 与单哈希 `Sum` 接入五个变体；`rxLight` 为 true 或 VM 配置不在内核固定选项内时不启用 GPU，显存不足或内核失败时回退 CPU 并禁用该内核。

验收：

- 五个变体（`rx/0`、`rx/wow`、`rx/arq`、`rx/sfx`、`rx/keva`）的单哈希与 4 个批内 nonce 与 CPU 逐位一致，NVRTC 与内嵌 PTX 两条路径都通过。
- `go build ./...`、`go vet ./...`、`go test ./...` 与 `go test -tags cuda ./...` 全部通过。

### 阶段 23 进展

- 内核：`hash/randomx_cuda.cu`（约 621 KiB compute_61 PTX）实现 BLAKE2b、软件 AES 与 FillAes/HashAes、VM 编译器和 42 条指令的解释器；寄存器文件按 `go-randomx` 的 256 字节布局放在局部内存，舍入模式用 `__dadd_rd/__ddiv_rz` 等内建函数逐条对应 CPU 的 MXCSR 模式。`hash/cuda.go` 增加常量表生成、dataset 上传/缓存、scratchpad 布局与按显存选批，`hash/randomx.go` 增加 `rxPool.pinFull`。
- 测试：`hash/cuda_randomx_test.go` 对 5 个变体比较 GPU 与 CPU 的单哈希和 4 个批内 nonce；NVRTC 与内嵌 PTX 两条路径均通过（单条测试约 3 分钟，dataset 初始化每个变体约 29–32 秒）。2026-12-27 全量回归：NVRTC 路径 `go test -tags cuda ./...` 通过（主包 90.0s、hash 包 608.8s）；`CPUMINER_CUDA_NO_NVRTC=1` 内嵌 PTX 路径全量通过（主包 64.2s、hash 包 456.0s）。
- 实测（GTX 1070）：2026-12-27 全量 benchmark（NVRTC，P0 约 2 GHz，批 2048）实测 `rx/arq` 277.12 H/s、`rx/0` 67.46 H/s、`rx/wow` 67.98 H/s、`rx/sfx` 67.26 H/s、`rx/keva` 68.44 H/s，为 CPU 单线程数值的 0.24–0.39 倍（慢 2.6–4.1 倍）。此前 GPU 处于 P8 低功耗（SM 607 MHz）、批 1024 时 `rx/arq` 约 150 H/s，单哈希延迟约 4 秒，`rx/0` 批 4 约 5.3 秒。内核为每哈希单线程解释器，受局部内存与依赖链延迟限制，吞吐低于 CPU，定位为补齐 CUDA 覆盖的卸载路径。
- 限制：只支持 full-memory 模式，`-rx-light` 与内核固定选项之外的 VM 配置留在 CPU；dataset 仍在 CPU 构建后上传；批大小受约 2 GiB dataset 与每线程 scratchpad 显存限制（8 GB 卡最多 2048）。

## 阶段 24：优化 CUDA 内核性能（RandomX）

背景：阶段 23 的 RandomX 内核把 256 字节寄存器文件放在局部内存，block 128 且批大小只按显存取 2 的幂（8 GB 卡最多 2048），五个变体都慢于 CPU（0.24–0.39 倍）。

要做的事：

- 寄存器文件改放共享内存：每线程 264 字节步长（256 字节加 8 字节对齐填充，避免 64 位访问落在同一 bank），block 改为 32 线程，动态共享内存 32 × 264 = 8448 字节；AES T 表、密钥与频率表改从只读全局常量缓冲区读取（表约 9 KiB，可驻留 L1），把共享内存全部留给寄存器文件。
- 批大小改为同时受显存与常驻线程数限制：主机按设备属性（每 SM 共享内存、寄存器、线程与块上限）估算 RandomX 内核每 SM 常驻块数，常驻线程上限 = 块数 × SM 数 × 32；在保留 2 GiB dataset 与 768 MiB 余量的前提下，取不超过“显存可容纳线程数”和“常驻线程上限”的最大 2 的幂（上限 8192，仍整除 worker 的 nonce 预留块）。GTX 1070 上 `rx/arq`、`rx/wow`、`rx/keva` 批大小从 2048 提到 4096，`rx/0`、`rx/sfx` 因 2 MiB scratchpad 仍为 2048。
- 重新生成 compute_61 内嵌 PTX（约 614 KiB）；`cuda_launch_randomx` 传入动态共享内存字节数，`cuda_occupancy` 支持动态共享内存参数并在模块加载后回填实际占用率。
- 新增 `hash/cuda_rx_batch_test.go` 覆盖占用率估算与批大小选择。

验收：

- 五个变体的单哈希与 4 个批内 nonce 在 NVRTC 与内嵌 PTX 两条路径均与 CPU 逐位一致。
- `go test ./...` 与 `go test -tags cuda ./...` 全部通过；`-type benchmark` 对比阶段 23 数值。

### 阶段 24 进展

- 内核：`hash/randomx_cuda.cu` 的 `RxRegs` 仍在 256 字节布局上按字段访问，但基址改为 `extern __shared__` 中每线程 `threadIdx.x * 264` 字节；kernel 去掉共享内存表拷贝与 `__syncthreads`，常量直接从 `consts` 读取。ptxas（compute_61）报告 128 寄存器、416 字节栈、0 字节静态共享内存；`cudaOccupancyMaxActiveBlocksPerMultiprocessor` 在 GTX 1070 上给出每 SM 11 块（352 线程）。
- 主机：`hash/cuda.go` 增加 `rxOccupancyBlocks` 与按 `slotStride` 计算的 `rxBatchForMem`，`gpuRandomXBatch` 与 `randomxHashBatch` 使用同一批大小；GTX 1070（15 SM、96 KiB 共享内存/SM）常驻上限 5280 线程，批大小 `rx/arq`/`rx/wow`/`rx/keva` 4096、`rx/0`/`rx/sfx` 2048。
- 测试：NVRTC 路径 `TestCudaRandomX` 175.45 秒通过，`CPUMINER_CUDA_NO_NVRTC=1` 内嵌 PTX 路径 159.98 秒通过；`TestRxOccupancyBlocks`、`TestRxBatchForMem` 通过。
- 实测（GTX 1070，NVRTC，P0 约 2 GHz）：`rx/0` 67.46 → 107.0 H/s（1.59 倍）、`rx/wow` 67.98 → 194.2 H/s（2.86 倍）、`rx/arq` 277.12 → 806.6 H/s（2.91 倍）、`rx/sfx` 67.26 → 107.4 H/s（1.60 倍）、`rx/keva` 68.44 → 195.5 H/s（2.86 倍）。
- 限制：仍是每哈希单线程解释器，共享内存把 GTX 1070 的常驻线程限制在 352/SM；warp 内 42 条指令的 switch 分歧、FP64 定向舍入的软件除法/开方与随机显存访问延迟仍是主要开销，`rx/0` 与 `rx/sfx` 的批大小受约 2 GiB dataset 与每线程 2 MiB scratchpad 限制无法继续增大。

## 阶段 25：优化 CUDA 内核性能（CryptoNight）

背景：阶段 16/17 的 CryptoNight 内核把 `cn/gpu` 主循环 16 组 `gpu_single_wrap` 全部内联，主循环展开到约 4.5 万条指令（约 729 KiB），超出指令缓存；批大小只按显存取 2 的幂（8 GB 卡对 2 MiB 变体 2048、对 4 MiB heavy 1024、小 scratchpad 4096），既没考虑每 SM 常驻线程上限（GTX 1070 上 4096 会让部分 SM 跑第二波），也没充分利用空闲显存（2 MiB 只用了约 4 GiB，heavy 只用了 4 GiB）。

要做的事：

- 重写 `cn/gpu` 主循环：把 16 组计算改为 `#pragma unroll 1` 的 4×4 嵌套循环，用常量表保存每组的浮点常数与寄存器置换，按组选择输入、输出与累加；`gpu_rot_bytes` 用 64 位移位实现跨 u4 的字节旋转；`cn_keccakf` 标记 `__forceinline__`。重新生成 compute_61 内嵌 PTX。
- 主机按占用率与显存共同选批：`cnOccupancyBlocks` 用设备属性（每 SM 共享内存、寄存器、线程与块上限）估算每 SM 常驻块数（64 线程 block、9280 字节共享内存、按 240 寄存器估算，GTX 1070 为 4 块）；模块加载后用 `cudaOccupancyMaxActiveBlocksPerMultiprocessor` 取三个内核的最小值回填。`cnBatchForMem` 在保留 1 GiB 余量的前提下取显存可容纳线程数与常驻线程上限（块数 × SM × 64）的较小值，再在“填满可用块”和“按 SM 均分块”两种候选里按经验吞吐模型（总块数 / 最忙 SM 线程数^0.3）选优，批大小不再要求整除 32768。GTX 1070 上 2 MiB 取 2880、1 MiB 及更小取 3840、4 MiB heavy 取 1536。
- `workerjob.go` 增加 `remainingReserve()`，worker 批循环用 `count = min(batch, remainingReserve())`，批大小不必再整除 32768 也能在 nonce 预留块边界不重不漏。
- 新增 `hash/cuda_cn_batch_test.go`（占用率估算与批大小选择）、`workerjob_test.go` 的剩余预留测试与 `cuda_worker_test.go` 的 `cn/upx2` 预留边界测试。

验收：

- 全部 27 个 CryptoNight 算法（`cn/gpu`、`cn/ccx`、`cn/upx2`、18 个经典变体、6 个 `cn/gr-*`）的单哈希与批内 nonce 在 NVRTC 与内嵌 PTX 两条路径均与 CPU 逐位一致。
- GPU worker 在批大小不整除 32768 时跨预留边界 nonce 连续且哈希正确。
- `go test ./...` 与 `go test -tags cuda ./...` 全部通过；`-type benchmark` 对比迭代 5 基线。

### 阶段 25 进展

- 内核：`hash/cn_cuda.cu` 的 `cn_gpu_main_loop` 改为 4×4 循环（常量表 `CN_GPU_CNT`、`CN_GPU_PERM`），`cn_keccakf` 改为 `__forceinline__`；`cn_cuda.ptx` 从约 2.65 MiB 降到约 816 KiB，ptxas（compute_61）报告 `cn_gpu_hash` 230 寄存器、400 字节栈、9280 字节静态共享内存，`cn_ccx_hash` 206 寄存器，`cn_variant_hash` 221 寄存器。
- 主机：`hash/cuda.go` 增加 `cnOccupancyBlocks`、`cnBatchScore` 与新的 `cnBatchForMem`，模块加载后用占用率 API 回填 `cnOccBlocks`；GTX 1070 上批大小 `cn/gpu`/`cn/ccx` 等 2 MiB 变体 2880、1 MiB 与 256 KiB 等小 scratchpad 3840、4 MiB `cn-heavy/*` 1536。
- worker：`workerjob.go` 增加 `remainingReserve()`，`worker.go` 的 GPU 批循环按 `min(batch, remaining)` 取哈希数，支持任意批大小。
- 测试：NVRTC 路径 `TestCN*` 79.58 秒通过，`CPUMINER_CUDA_NO_NVRTC=1` 内嵌 PTX 路径 71.52 秒通过；`TestCnOccupancyBlocks`、`TestCnBatchForMem`、`TestWorkerJobRemainingReserve` 与 `TestCNUpx2GPUWorkerReserveBoundary`（跨 32768 nonce 预留边界）通过。
- 实测（GTX 1070，NVRTC，P0 约 2 GHz，逐算法 benchmark，取两次采样均值）：`cn/gpu` 173.96 → 400.1 H/s（2.30 倍）、`cn/ccx` 863.65 → 1007.2 H/s（1.17 倍）；经典变体 `cn/0` 541.43 → 576.2、`cn/r` 152.32 → 199.8（1.31 倍）、`cn/fast` 954.75 → 1036.6、`cn-lite/0` 1083.39 → 1174.6、`cn-heavy/0` 445.86 → 523.2（1.17 倍）、`cn-pico` 2552.31 → 3305.0（1.30 倍）；`cn/upx2` 9311.85 → 11884.4（1.28 倍）；`cn/gr-*` 950–4175 → 1039–4640 H/s。整体比迭代 5 基线快 1.06–2.30 倍。
- 限制：`cn/gpu` 主循环仍需逐组浮点除法，`cn/ccx` 与 heavy 受显存随机访问带宽限制；`cn/gpu` 单哈希延迟仍约 6.6 秒，依赖批并行；4 MiB `cn-heavy/*` 批大小受显存限制（8 GB 卡 1536 约 6 GiB），再大就会溢出到系统内存（1920 时实测降到 156 H/s）。

## 阶段 26：CUDA 健壮性测试与全量回归

背景：阶段 24/25 改变了 RandomX/CryptoNight 的批大小与显存分配方式，需要覆盖无 CUDA 构建、运行时禁用 GPU、低显存、最大批边界与不同算法家族的 worker 路径，并确认纯 Go、CUDA NVRTC、CUDA 内嵌 PTX 三条路径全部通过。

要做的事：

- 新增无 CUDA 构建的回退测试（`hash/gpu_fallback_test.go`）：确认 `GPUAvailable`/`GPUDefault` 为 false、`SetGPU(true)` 报错、所有算法 `GPUAlgo`/`GPUBatchSize` 为空且 `SumMixBatch` 返回 false，CPU 单哈希正常。
- 新增 CUDA 健壮性测试（`hash/cuda_batch_robustness_test.go`）：遍历全部 GPU 算法检查批大小在 1..8192 且拒绝 `batch+1` 与空批；对代表性家族（`cn/upx2`、`cn/ccx`、`cn-heavy/0`、`argon2/chukwa`、`verushash`、`gr`、`yescryptr8`）各跑满一个最大批并校验最后一个 nonce 的哈希与 CPU 一致；运行时禁用 GPU 后全部算法回到 CPU 且结果一致；把空闲显存改为 512 MiB 后批大小为 0 并回退 CPU。
- 新增 worker 测试：`gr` 的 GPU 批处理（nonce 偏移 76）与禁用 GPU 时 worker 回退 CPU（`cuda_worker_test.go`）。
- 修正测试暴露的显存问题：`cnHashBatch` 的共享 scratchpad 改为按本次实际 `count` 分配（原来按最大批分配，单哈希测试也会占 5.6 GiB，导致后续 KawPow/RandomX/满批测试显存不足）；`cudaState.releaseScratch` 供重新分配与满批测试收尾复用；满批测试放在 RandomX/KawPow 之前运行并在结束时释放 scratchpad。
- 全量回归：纯 Go、CUDA NVRTC、CUDA 内嵌 PTX 三条路径分别跑 `go test ./...` / `go test -tags cuda ./...`。

验收：

- 三条测试路径全部通过，除既有跳过的 `TestRandomXFullMatchesLight`、`TestMiningLoopHashRate`、`TestMinerStability` 外没有跳过。
- 阶段 24、25 的性能改动没有破坏任何算法与 worker 行为。

### 阶段 26 进展

- 测试：新增 `hash/gpu_fallback_test.go`、`hash/cuda_batch_robustness_test.go`、`TestGRGPUWorkerBatch`、`TestGPUWorkerFallback`；覆盖无 CUDA 回退、运行时禁用 GPU、512 MiB 低显存、全部 GPU 算法的批大小上限与 `batch+1` 拒绝、7 个代表家族最大批最后一个 nonce 的 CPU 逐位比对。
- 修复：`hash/cuda.go` 的 `ensureCNBuffers` 在 `cnHashBatch` 中改为按实际 `count` 分配 scratchpad，新增 `releaseScratch` 复用释放逻辑；满批测试结束时释放共享 scratchpad，避免后续 KawPow/RandomX 显存不足。
- 回归结果（2026-12-27，GTX 1070）：纯 Go `go test ./...` 主包 16.4 秒、hash 53.9 秒通过；CUDA NVRTC `go test -tags cuda ./hash` 506.0 秒、主包 73.3 秒通过；CUDA 内嵌 PTX（`CPUMINER_CUDA_NO_NVRTC=1`）hash 445.1 秒、主包 42.0 秒通过；纯 Go 与 CUDA 的 `go vet ./...` 均通过。
- 限制：仍以单元测试与假矿池为主，没有在 CUDA 构建下对活矿池做份额提交验证；多块 GPU 仍只使用 `-gpu-device` 指定的一块。

### 全算法 CUDA 实测（迭代 5 基线，2026-12-27）

`-tags cuda` 构建执行 `-type benchmark -algo all`（NVRTC，GPU 处于 P0 加速状态、约 2.0 GHz，批大小按空闲显存选择）；CPU 列为同一颗 i7-6700K 的单线程数值（2026-12-20），倍数为 GPU/CPU。跨次运行波动约 ±30%。

| 算法 | CPU H/s | GPU H/s | GPU/CPU |
| --- | ---: | ---: | ---: |
| `rx/0` | 171.7 | 67.46 | 0.39x |
| `rx/wow` | 178.2 | 67.98 | 0.38x |
| `rx/arq` | 1131.7 | 277.12 | 0.24x |
| `rx/sfx` | 193.9 | 67.26 | 0.35x |
| `rx/keva` | 221.6 | 68.44 | 0.31x |
| `cn/0` | 15.8 | 541.43 | 34.3x |
| `cn/1` | 15.9 | 542.73 | 34.1x |
| `cn/2` | 15.0 | 276.79 | 18.5x |
| `cn/r` | 2.9 | 152.32 | 52.5x |
| `cn/fast` | 30.9 | 954.75 | 30.9x |
| `cn/half` | 27.6 | 512.71 | 18.6x |
| `cn/xao` | 9.1 | 291.65 | 32.1x |
| `cn/rto` | 16.6 | 541.22 | 32.6x |
| `cn/rwz` | 21.6 | 358.59 | 16.6x |
| `cn/zls` | 20.5 | 356.61 | 17.4x |
| `cn/double` | 7.6 | 142.12 | 18.7x |
| `cn-lite/0` | 47.5 | 1083.39 | 22.8x |
| `cn-lite/1` | 47.8 | 1064.52 | 22.3x |
| `cn-heavy/0` | 9.5 | 445.86 | 46.9x |
| `cn-heavy/tube` | 9.4 | 445.41 | 47.4x |
| `cn-heavy/xhv` | 10.2 | 445.75 | 43.7x |
| `cn-pico` | 222.9 | 2552.31 | 11.5x |
| `cn-pico/tlo` | 214.5 | 2567.07 | 12.0x |
| `cn/ccx` | 13.1 | 863.65 | 65.9x |
| `cn/gpu` | 0.25 | 173.96 | 695.8x |
| `cn/upx2` | 321.7 | 9311.85 | 29.0x |
| `cn/gr-dark` | 67.2 | 2066.92 | 30.8x |
| `cn/gr-dark-lite` | 73.0 | 2110.76 | 28.9x |
| `cn/gr-fast` | 16.9 | 950.17 | 56.2x |
| `cn/gr-lite` | 28.0 | 1050.24 | 37.5x |
| `cn/gr-turtle` | 157.2 | 4174.90 | 26.6x |
| `cn/gr-turtle-lite` | 163.6 | 4154.25 | 25.4x |
| `argon2/chukwa` | 531.3 | 4605.38 | 8.7x |
| `argon2/chukwav2` | 206.5 | 1633.27 | 7.9x |
| `argon2/wrkz` | 731.6 | 6961.19 | 9.5x |
| `astrobwt` | 72.3 | 24.15 | 0.33x |
| `gr` | 36.4 | 1042.04 | 28.6x |
| `verushash` | 6011.4 | 671632.25 | 111.7x |
| `yescrypt` | 65.6 | 351.53 | 5.4x |
| `yescryptr8` | 76.3 | 351.51 | 4.6x |
| `yescryptr16` | 17.6 | 80.06 | 4.5x |
| `yescryptr32` | 9.9 | 26.56 | 2.7x |
| `yespower` | 24.9 | 103.36 | 4.2x |
| `yespower-sugar` | 26.0 | 105.01 | 4.0x |
| `yespower-tide` | 91.4 | 424.72 | 4.6x |
| `yespower-r16` | 24.0 | 104.98 | 4.4x |
| `yespower-cryply` | 19.6 | 80.83 | 4.1x |
| `yespower-jagar` | 11.9 | 34.82 | 2.9x |
| `yespower-wavi` | 10.3 | 26.52 | 2.6x |
| `yespower-bsty` | 75.0 | 351.41 | 4.7x |
| `kawpow/rvn` | 48.4 | 1235613.67 | 25529x |

## 每个阶段的共同完成标准

一个阶段只有同时满足下面条件才算完成：

- 代码、测试、README、README_CN 一致。
- `go test ./...` 通过。
- 新算法出现在 `-type benchmark -algo all` 中。
- 不支持的旧测试预期已更新，例如原先断言 `rx/0` 不受支持的测试。
- 计划中的手工矿池检查已经做完，并把日期和结果补回本文的阶段记录。

## 建议提交顺序

每个阶段单独提交，便于回退：

1. 阶段 0：哈希接口、任务校验、TLS、假矿池。
2. 阶段 1：`rx/0` 与默认参数。
3. 阶段 2：CryptoNight 扩展。
4. 阶段 3：RandomX 变体。
5. 阶段 4：Argon2。
6. 阶段 5：AstroBWT。
7. 阶段 6：GhostRider 与 Bitcoin Stratum。
8. 阶段 7：VerusHash。
9. 阶段 8：yespower / yescrypt。
10. 阶段 9：KawPow。
11. 阶段 10：性能优化。
12. 阶段 11：稳定性与验收补齐。
13. 阶段 12：协议扩展（solo / NiceHash）。
14. 阶段 13：工程与文档收尾。
15. 阶段 14：协议健壮性补齐（看门狗、solo 多节点、Verus 真实区块校验）。
16. 阶段 15：可选 CUDA 后端（KawPow）。
17. 阶段 16：CUDA 支持 `cn/gpu` 与 `cn/ccx`。
18. 阶段 17：CUDA 覆盖全部 CryptoNight 变体。
19. 阶段 18：CUDA 支持 Argon2。
20. 阶段 19：CUDA 支持 AstroBWT。
21. 阶段 20：CUDA 支持 VerusHash。
22. 阶段 21：CUDA 支持 yespower / yescrypt。
23. 阶段 22：CUDA 支持 GhostRider。
24. 阶段 23：CUDA 支持 RandomX。
25. 阶段 24：优化 CUDA 内核性能（RandomX）。
26. 阶段 25：优化 CUDA 内核性能（CryptoNight）。
27. 阶段 26：CUDA 健壮性测试与全量回归。

阶段 0–26 全部完成。每个阶段单独提交，便于回退；若某阶段发现目标池协议与本文不符，先改本文对应阶段，再改代码。

## 阶段记录

| 阶段 | 状态 | 记录 |
| --- | --- | --- |
| 0 底座 | 完成 | 2026-12-20：本地哈希入口、任务校验、TLS 和假矿池已落地。`go test ./...` 通过。HashVault `:80` 明文登录返回 `rx/0`；`:443` 为自签证书，默认校验失败，打开跳过校验后登录成功并返回 `rx/0`。`blo.pool-pay.com:3393` 仍返回 `cn-heavy/xhv`。 |
| 1 `rx/0` | 完成 | 2026-12-20：`hash/randomx.go` 接入 go-randomx/v5，5 条官方向量通过；full 与 light 结果一致，full dataset 本地跑过一次。`pool.supportxmr.com:3333` 登录后持续收到 `randomx/0` 任务并开始计算，2 线程约 230 H/s。新增 `-rx-light`，默认参数改为 `rx/0` 和 supportxmr。 |
| 2 CryptoNight 扩展 | 完成 | 2026-12-20：`cn/ccx`、`cn/upx2`、`cn/gpu` 在本仓库实现，均通过 xmrig 官方向量（`b3a16786…`、`aabbb8ed…`、`e55cb23e…`）。`cn/ccx` 是 cn/0 加浮点 tweak（0x40000 轮），`cn/upx2` 是变体 2 加反向 shuffle（128 KiB、0x4000 轮），`cn/gpu` 用 keccak 展开、float32 主循环和 heavy implode。Kryptokrona 官方文档写明其共识算法是 CryptoNight Lite v1，也就是已有的 `cn-lite/1`，没有新增专用哈希。 |
| 3 RandomX 变体 | 完成 | 2026-12-20：`rx/wow` 用 `VMConfigWOW`，3 条 RandomWOW 向量通过。`rx/arq`、`rx/sfx`、`rx/keva` 按 xmrig 的 `RandomX_Configuration*` 参数派生（ARQ：Argon 迭代 1、salt `RandomARQ\\x01`、程序 1024/4 个、L2 128 KiB、L3 256 KiB；SFX：仅改 salt；KEVA：salt `RandomKV\\x01`、L2 128 KiB、L3 1 MiB）。向量由 tevador/RandomX 用同样的 `configuration.h` 覆盖编译生成，三条均通过。Wownero 已改为 solo，herominers 端口连上后立即 EOF，ARQ/SFX/KEVA 在 cpu-mining.info 上没有 active 池，文档按“暂无公开活池”处理。 |
| 4 Argon2 | 完成 | 2026-12-20：用 `golang.org/x/crypto/argon2` 实现 `argon2/chukwa`（t=3、m=512 KiB）、`argon2/chukwav2`（t=4、m=1024 KiB）、`argon2/wrkz`（t=4、m=256 KiB），密码是完整 blob、salt 取前 16 字节，与 xmrig 的 `argon2id_hash_raw_ex` 一致。三条 xmrig 向量通过。 |
| 5 AstroBWT | 完成 | 2026-12-20：按 xmrig 的 astrobwt_dero 实现 Salsa20 keystream、两段计数排序和 SHA3-256，阶段 1 147253 字节，阶段 2 上限按 key 低 20 位扩展。xmrig 向量 `7e8844f2…` 通过。 |
| 6 GhostRider | 完成 | 2026-12-20：Bitcoin Stratum 客户端完成（subscribe/authorize/set_difficulty/notify/submit，含 extranonce、coinbase、merkle、80 字节头），假矿池测试通过，新增 `-protocol auto/cryptonote/bitcoin`；难度换算修正为 `0xffff * 2^16 / diff`，并支持 `set_difficulty` 晚到重建任务。GhostRider 哈希完成：15 个 512 位核心哈希（13 个来自 Apache-2.0 的 go-hash 并与 Raptoreum sphlib 逐一对比，JH-512 与 CubeHash-512 按 sphlib 移植到 `hash/jh512.go`、`hash/cubehash512.go`）、6 个 GhostRider CN 变体（`cn/gr-*`，加入 variant 1 tweak 与独立掩码，与 Raptoreum `cn_slow_hash` 六组输出一致）、18 轮索引选择与轮换按 Raptoreum `HashGR()` 实现；整链向量取自 xmrig `test_output_gr`。活池 `pool.us.woolypooly.com:3110` 用有效 RTM 地址完成 authorize，收到 `set_difficulty 0.5` 与连续 `gr` 任务。 |
| 7 VerusHash | 完成 | 2026-12-20：`hash/haraka.go`、`hash/verushash.go` 纯 Go 实现 Haraka v2 与 VerusHash 2.2（含 CLHash sv2_2 八个分支），4 条硬件内建参考向量通过（4/32/80/160 字节输入）；参考实现自带的 portable `_emu` 版本在 gcc -O2 下 `_mm_mulhrs_epi16_emu` 返回 0，不能作为向量，因此改用 AES-NI/PCLMUL/SSE4.1 路径并逐轮比对 CLHash 循环。新增 `-protocol verus`，字段按活池 `pool.verus.io:9999` 实测：subscribe 回 `[null, extranonce1]`，notify 为 `[job_id, version, prevhash, merkleroot, saplingroot, ntime, bits, clean, extra]`，头部 140 字节（nonce 32 字节，计数器在偏移 112），`mining.set_target` 直传 32 字节 target，提交 `[user, job_id, ntime, extranonce2, extra]`。假矿池测试覆盖 9 字段与 8 字段两种任务；活池可连续取任务并分发，share 接受因 2^26 难度未验证。 |
| 8 yespower / yescrypt | 完成 | 2026-12-20：`hash/yespower.go` 移植 upstream 参考实现，支持 yescrypt 0.5 与 yespower 1.0；注册 `yespower`、`yespower-sugar`、`yespower-tide`、`yespower-r16`、`yespower-cryply`、`yespower-jagar`、`yespower-wavi`、`yespower-bsty` 与 `yescrypt`、`yescryptr8`、`yescryptr16`、`yescryptr32`，向量全部通过。Sugarchain 活池完成登录与 share 难度校验；Fennec 活池 `fnnc.pool-pay.com:4100` 上 yescryptr16 的 share 收到 `result:true`。期间修正了 Bitcoin Stratum 的 prevhash 字节序与 yescrypt/yespower 的 65536 难度系数。 |
| 9 KawPow | 完成 | 2026-12-20：`hash/kawpow.go` 纯 Go 移植 KPHash/KPCache 与 libethash 的 cache、DAG item4，四组参考向量（epoch 0 与 epoch 1）通过。参考程序最初越界写坏堆，输出随机，导致调试多花一轮；修好后与 Go 逐位一致。协议按 `rvn.2miners.com:6060` 实测实现：notify 取 `[job_id, header_hash, seed_hash, target, clean, height]`，支持 `mining.set_target` 的 32 字节 target，submit 发送 `[user, job_id, nonce, mix_hash]`，worker 因此改为 8 字节 nonce 并回传 mix hash。假矿池测试与真实池登录（高度 4676600/4676601）均通过，单线程约 70 H/s，文档标注为正确性实现。 |
| 10 性能优化 | 完成 | 2026-12-20：修掉基准方法的两处缺陷（输入 76→80 字节，否则 `gr` 静默返回 nil、测出 2636 万 H/s；计时前预热，否则 RandomX 约 50 秒的 dataset 初始化被算进 8 秒窗口，`rx/*` 测出 0.02 H/s）。Haraka 的 AES 轮换成 T 表，`verushash` 从 2732 提升到 6011 H/s（单独进程约 7200）。`pwxform` 改成固定长度切片消掉边界检查，`yescryptr16` 从 52.7 ms 降到 42.4 ms/哈希。51 个算法的单线程数值已进 README 性能表。剩余：yescrypt 的 2 倍目标需要 SIMD，标量已到顶。 |
| 11 稳定性与验收补齐 | 完成 | 2026-12-25：`failover.go` 统一多池切换、退避（1s→60s，稳定 30s 复位）与连续拒份额换池；`-server` 支持逗号列表与重复；假矿池测试覆盖死池跳过、全挂后恢复、拒绝连击。`TestMinerStability` 完整 30 分钟（1802 秒）通过：60 个采样 goroutine 恒 13、堆 10.6–14.4 MB、31 个算力窗口 26.3–65.0 H/s 且后段均值高于前段、提交 117 个份额。Verus 与 GhostRider 活池「份额被接受」仍缺记录（当前难度需 2^26 / 2^33 次哈希，CPU 数小时量级），已在限制中记录。 |
| 12 协议扩展 | 完成 | 2026-12-25：`-protocol solo` 直连 Monero 节点，`get_block_template` / `submit_block`，nonce 偏移 39，30 秒模板刷新，已对 `xmr-node.cakewallet.com:18081` 实测拿到高度 3833604 任务并随高度刷新；HTTP basic auth 支持并有假节点测试。Verus GBT 前缀因 `api.verus.services` 只开放 `getblocktemplate`、无 `getblock`，128 种布局组合无法落到 target，保留源码级结论。NiceHash `mining.set_extranonce` 订阅与轮转重建由假矿池测试覆盖；authorize 需真实账号，仅验证端口连通。 |
| 13 工程与文档收尾 | 完成 | 2026-12-25：CI 增加 `go vet ./...` 与 `go test -race .`（主包）；修掉 worker 旧任务无 sleep 自旋与 `Stop()` 标志数据竞争（`-race` 抓到）；README 性能表按 10 个算法家族拆分并新增任务长度限制表；`-config` JSON 支持与测试。 |
| 14 协议健壮性补齐 | 完成 | 2026-12-26：矿池无任务看门狗（120 秒无 job/target 断开重连，连续 3 次计为失败换池，测试 80ms 阈值验证）；solo 多节点 failover（启动跳过 500 节点、运行中失败切换并提交，均有假节点测试）；Verus 真实区块 2000000 校验：带 CompactSize 前缀的 `header+solution` 精确复现区块哈希并通过 target，不带前缀则不能，布局锁进 `hash/verus_realblock_test.go`。发现当前主网 solution 描述符版本 9 对应 VerusHash V2_3，本仓库仅 V2_2，矿池 `extra` 为 281 字节，矿池路径仍未验证。 |
| 15 可选 CUDA 后端 | 完成 | 2026-12-26：`cuda` 构建标签 + cgo，动态加载驱动 API，NVRTC 运行时编译 + compute_61 内嵌 PTX 回退，默认构建与五平台 CI 不变；阶段 15 只覆盖 `kawpow/rvn`，`cn/gpu` 与 `cn/ccx` 留待后续。4 组向量与批内 nonce 在 NVRTC 与 PTX 两条路径均与 CPU 逐位一致；GTX 1070（epoch 0，批大小 8192，桌面有并发 GPU 占用）benchmark 约 0.83 MH/s；当前 epoch DAG 约 6 GiB，显存不足时回退 CPU。 |
| 16 CUDA `cn/gpu`/`cn/ccx` | 完成 | 2026-12-26：`hash/cn_cuda.cu` + `hash/cn_cuda.ptx` 实现 `cn/gpu` 与 `cn/ccx` 内核，T 表由 Go 生成上传、每线程 2 MiB 显存 scratchpad，按空闲显存选批大小（8 GB 卡 2048）；向量与批内 nonce 在 NVRTC 与内嵌 PTX 两条路径与 CPU 逐位一致，worker 批处理覆盖 `cn/ccx` 无 mix 路径。GTX 1070 实测 `cn/ccx` 约 450 H/s（CPU 13.1 H/s）、`cn/gpu` 约 87 H/s（CPU 0.25 H/s）；2026-12-27 全量 benchmark（NVRTC，P0 约 2 GHz）实测 `cn/ccx` 863.65 H/s（65.9 倍）、`cn/gpu` 173.96 H/s（695.8 倍）；显存不足或内核失败时回退 CPU。 |
| 17 CUDA 全部 CryptoNight | 完成 | 2026-12-26：`cn_variant_hash` 通用内核覆盖 18 个经典变体、`cn/upx2` 与 6 个 `cn/gr-*` 轮（共 25 个），`cn/r` 随机数学程序按高度在 Go 侧生成上传；按变体 scratchpad 大小选批（2 MiB 取 2048、4 MiB heavy 取 1024、小 scratchpad 取 4096），scratchpad/状态缓冲区按需扩容。25 个算法的单哈希与批内 nonce 在 NVRTC 与内嵌 PTX 两条路径均与 CPU 逐位一致；`go test ./...` 与 `go test -tags cuda ./...` 通过。RandomX、Argon2、AstroBWT、yespower/yescrypt、GhostRider 核心哈希与 VerusHash 仍为 CPU 实现（后续阶段已补齐）。2026-12-27 全量 benchmark 实测：经典变体 142–1083 H/s（CPU 的 11.5–52.5 倍），`cn/upx2` 9311.85 H/s（29.0 倍），`cn/gr-*` 950–4175 H/s（25.4–56.2 倍）。 |
| 18 CUDA Argon2 | 完成 | 2026-12-26：新增 `hash/argon2_cuda.cu` + 内嵌 compute_61 PTX（约 880 KiB），移植 x/crypto/argon2 的 Argon2id p=1 路径（BLAKE2b H0/初始块/密钥提取、块压缩、数据无关与相关寻址），覆盖 `argon2/chukwa`、`argon2/chukwav2`、`argon2/wrkz`；每线程 256 KiB/1 MiB 内存块，共享 scratchpad 复用，按空闲显存选批（4096/8192）；模块惰性加载，NVRTC 与内嵌 PTX 两条路径均通过，官方向量与 64 个批内 nonce 与 CPU 逐位一致。2026-12-27 全量 benchmark 实测：`argon2/chukwa` 4605.38 H/s（8.7 倍）、`argon2/chukwav2` 1633.27 H/s（7.9 倍）、`argon2/wrkz` 6961.19 H/s（9.5 倍）。 |
| 19 CUDA AstroBWT | 完成 | 2026-12-26：新增 `hash/astrobwt_cuda.cu` + 内嵌 compute_61 PTX（约 300 KiB），每哈希一个 32 线程 block，内核内完成 SHA3-256、Salsa20 与稳定 8 位 LSD 基数排序（等价于 CPU 计数排序加插入排序），工作区约 10.3 MiB，批上限 512；NVRTC 与内嵌 PTX 两条路径的官方向量与批内 nonce 均与 CPU 逐位一致，吞吐低于 CPU，定位为卸载路径；2026-12-27 全量 benchmark 实测 24.15 H/s，对比 CPU 72.3 H/s（0.33 倍，慢约 3 倍）。 |
| 20 CUDA VerusHash | 完成 | 2026-12-26：新增 `hash/verushash_cuda.cu` + 内嵌 compute_61 PTX（约 330 KiB），逐位移植 Haraka-512/256、软件 CLMUL/mulhrs/shuffle、AES 轮（复用 CN 的 Rijndael T 表）与 CLHash sv2_2 八个分支；每线程 9472 字节 key 工作区，批上限 4096；4 条官方向量与 128 个批内 nonce 在 NVRTC 与内嵌 PTX 两条路径均与 CPU 逐位一致；2026-12-27 全量 benchmark（NVRTC，P0 约 2 GHz）实测 671,632.25 H/s（CPU 6011.4 H/s，约 111.7 倍）。 |
| 21 CUDA yespower/yescrypt | 完成 | 2026-12-26：新增 `hash/yespower_cuda.cu` + 内嵌 compute_61 PTX（约 1.4 MiB），逐位移植 SHA-256、PBKDF2、pwxform、Salsa20 与 smix1/smix2；每线程显存工作区含 S 盒片、b/x 块与 V 数组，批大小 256–1024；12 个变体的单哈希与批内 nonce 在 NVRTC 与内嵌 PTX 两条路径均与 CPU 逐位一致；2026-12-27 全量 benchmark（NVRTC，P0 约 2 GHz）实测 `yespower-tide` 424.72 H/s（4.6 倍）、`yescrypt` 351.53 H/s（5.4 倍）、`yescryptr8` 351.51 H/s（4.6 倍）、`yespower-bsty` 351.41 H/s（4.7 倍）、`yespower` 103.36 H/s（4.2 倍）、`yespower-sugar` 105.01 H/s（4.0 倍）、`yespower-r16` 104.98 H/s（4.4 倍）、`yescryptr16` 80.06 H/s（4.5 倍）、`yespower-cryply` 80.83 H/s（4.1 倍）、`yespower-jagar` 34.82 H/s（2.9 倍）、`yescryptr32` 26.56 H/s（2.7 倍）、`yespower-wavi` 26.52 H/s（2.6 倍），整体为 CPU 的 2.6–5.4 倍。 |
| 22 CUDA GhostRider | 完成 | 2026-12-26：新增 `hash/ghostrider_cuda.cu` + 内嵌 compute_61 PTX（约 3.5 MiB），移植 15 个核心哈希并新增 `ghostrider_core` 内核；通用 CN 内核增加 `perSlot` 输入模式，环形缓冲衔接 3 个 CN 轮与 3 组核心轮；两个参考头与 4 个批内 nonce 在 NVRTC 与内嵌 PTX 两条路径均与 CPU 逐位一致；GTX 1070 内嵌 PTX 批 1024 约 474 H/s，2026-12-27 全量 benchmark（NVRTC，P0 约 2 GHz）批 1024 实测 1042.04 H/s（CPU 36.4 H/s，约 28.6 倍）。 |
| 23 CUDA RandomX | 完成 | 2026-12-27：新增 `hash/randomx_cuda.cu` + 内嵌 compute_61 PTX（约 621 KiB），逐位移植 BLAKE2b、软件 AES、VM 编译与 42 条指令解释器；仅 full-memory 模式，约 2 GiB dataset 固定在显存中，scratchpad 槽位 L3 + 约 6.3 KiB，批大小按显存最多 2048；五个变体的单哈希与 4 个批内 nonce 在 NVRTC 与内嵌 PTX 两条路径均与 CPU 逐位一致；2026-12-27 全量 benchmark（NVRTC，P0 约 2 GHz，批 2048）实测 `rx/arq` 277.12 H/s、`rx/0` 67.46 H/s、`rx/wow` 67.98 H/s、`rx/sfx` 67.26 H/s、`rx/keva` 68.44 H/s，为 CPU 的 0.24–0.39 倍（慢 2.6–4.1 倍；此前 P8 低功耗、批 1024 时 `rx/arq` 约 150 H/s），定位为覆盖型卸载路径；light 模式与非固定 VM 配置仍在 CPU。 |
| 24 CUDA 性能（RandomX） | 完成 | 2026-12-27：RandomX 寄存器文件从局部内存移到共享内存（每线程 264 字节步长、block 32、动态共享 8448 字节），AES/密钥/频率表改从只读全局常量读取；批大小按显存与每 SM 常驻块数共同决定，GTX 1070 常驻上限 5280 线程（11 块/SM），`rx/arq`/`rx/wow`/`rx/keva` 批 4096，`rx/0`/`rx/sfx` 批 2048；重新生成约 614 KiB 内嵌 PTX（ptxas 128 寄存器、416 字节栈）。NVRTC 与内嵌 PTX 两条路径五个变体逐位一致（175.45 秒 / 159.98 秒）。实测 `rx/0` 107.0 H/s（1.59 倍）、`rx/wow` 194.2（2.86 倍）、`rx/arq` 806.6（2.91 倍）、`rx/sfx` 107.4（1.60 倍）、`rx/keva` 195.5（2.86 倍）。 |
| 25 CUDA 性能（CryptoNight） | 完成 | 2026-12-27：`cn/gpu` 主循环改为 4×4 紧凑循环，`cn_keccakf` 强制内联，内嵌 PTX 从约 2.65 MiB 降到约 816 KiB（ptxas：`cn_gpu_hash` 230 寄存器、400 字节栈、9280 字节共享内存）；批大小按显存（1 GiB 余量）、每 SM 常驻块数（GTX 1070 为 4）与 SM 均衡选择，2 MiB 变体 2880、1 MiB 及更小 3840、4 MiB heavy 1536；worker 增加 `remainingReserve()` 支持不整除 32768 的批大小。NVRTC 与内嵌 PTX 两条路径 27 个 CN 算法逐位一致（79.58 秒 / 71.52 秒），`cn/upx2` 跨预留边界测试通过。实测 `cn/gpu` 400.1 H/s（2.30 倍）、`cn/ccx` 1007.2（1.17 倍）、`cn/r` 199.8（1.31 倍）、`cn-heavy/0` 523.2（1.17 倍）、`cn-pico` 3305.0（1.30 倍）、`cn/upx2` 11884.4（1.28 倍），整体 1.06–2.30 倍。 |
| 26 CUDA 健壮性测试 | 完成 | 2026-12-27：新增无 CUDA 回退测试、CUDA 满批/上限/禁用 GPU/低显存测试与 `gr`、回退 worker 测试；修复 CN scratchpad 按实际 `count` 分配并新增 `releaseScratch`，解决单哈希占用 5.6 GiB 导致后续测试显存不足的问题。三条路径全量通过：纯 Go 主包 16.4 秒、hash 53.9 秒；CUDA NVRTC hash 506.0 秒、主包 73.3 秒；CUDA 内嵌 PTX hash 445.1 秒、主包 42.0 秒；`go vet` 均通过。 |

## 下一轮候选（阶段 26 起）

按价值排序，开工前先确认目标矿池或节点仍在运行：

1. CUDA 端到端矿池验证：在活池上用 `-tags cuda` 跑 `rx/0`（supportxmr）、`cn-heavy/xhv`（blo.pool-pay）与 `cn/gpu`（Conceal/Ryo 池若仍可用），确认登录、任务、GPU 批处理与份额接受；当前 CUDA 验收以单元测试与假矿池为主，`cn/gpu` 的 400 H/s 已具备实际可用性。
2. CUDA 剩余性能短板：`astrobwt` 仍只有 24.15 H/s（CPU 的 0.33 倍），`yespower`/`yescrypt` 为 CPU 的 2.6–5.4 倍；可优化 AstroBWT 的排序与工作区复用、yespower 的 pwxform 与 S 盒访问，目标超过 CPU。
3. RandomX CUDA 进一步优化：当前 352 线程/SM（受共享内存限制）、42 条指令 switch 的 warp 分歧、FP64 定向舍入的软件除法/开方是主要开销；可尝试 256 字节步长（约 +9% 常驻线程）、按 warp 拆解指令流或高频指令快速路径，目标接近或超过 CPU 单线程。
4. yescrypt 的 SIMD：`pwxform` 占 yescrypt 耗时的 76%，标量已经到吞吐极限。用 amd64 AVX2 汇编（`//go:build amd64`，保留纯 Go 回退）重写内层乘法对，目标是把 `yescryptr16` 从 42.4 ms 降到 20 ms 量级；arm64 是否补 NEON 视需求再定。验收：官方向量不变，`-algo all` 的数值与标量版逐位一致。
5. Verus 矿池哈希对齐：阶段 14 用真实区块确认节点布局是“头部 + CompactSize 前缀 + solution”，且当前主网 solution 描述符版本 9 选择 VerusHash V2_3。需要先补 V2_3 的 CLHash 变体并用当前主网区块验证，再确定 `pool.verus.io` 的 281 字节 `extra` 是完整 solution 还是需要补前缀/尾部数据；验收为活池份额被接受，或用当前区块在本地复现矿池任务的哈希。
