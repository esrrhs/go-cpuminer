# 下一轮算法与矿池接入计划

本文是下一轮（阶段 27 起）实现的执行依据。按阶段顺序做，上一阶段的验收通过后再进入下一阶段。

探测日期：2026-12-27。公开矿池会变化，每个阶段开工前要重新确认目标池仍在下发对应算法的任务。阶段 0–26 的旧计划与阶段记录已移除，需要时查 git 历史与 README。

## 背景

- 51 个算法都已支持纯 Go，`-tags cuda` 下全部有 CUDA 内核；默认构建与五平台 CI 保持纯 Go，CUDA 只在 `-tags cuda` + cgo 下编译。
- 迭代 6（阶段 24–26）已完成 RandomX 与 CryptoNight 内核优化：GTX 1070 上 `rx/arq` 806.6 H/s、`rx/0` 107.0 H/s、`cn/gpu` 400.1 H/s、`cn/ccx` 1007.2 H/s，27 个 CryptoNight 算法比迭代 5 快 1.06–2.30 倍；完整 GPU 实测表见 README。
- 剩余问题：
  - CUDA 验收仍以单元测试和假矿池为主，没有在 CUDA 构建下对活矿池做份额提交验证。
  - `astrobwt` CUDA 24.15 H/s（CPU 72.3 H/s 的 0.33 倍），`yespower`/`yescrypt` CUDA 为 CPU 的 2.6–5.4 倍，仍低于或接近 CPU。
  - RandomX CUDA 受共享内存限制（352 线程/SM）、42 条指令 switch 的 warp 分歧与 FP64 定向舍入软件除法/开方拖慢，仍低于 CPU 单线程（`rx/0` 107.0 H/s 对 CPU 172 H/s）。
  - CPU 侧 yescrypt 的 `pwxform` 占耗时约 76%，标量已到吞吐极限；Verus 矿池路径尚未对齐主网 V2_3。

## 目标

- 用 `-tags cuda` 在活矿池上完成至少一次真实份额接受，并记录日期、池、算法与结果。
- 把 CUDA 仍慢于 CPU 的 `astrobwt`、`yespower`/`yescrypt` 优化到超过 CPU；RandomX CUDA 目标接近或超过 CPU 单线程。
- CPU 侧 yescrypt 用 amd64 AVX2 把 `yescryptr16` 降到 20 ms 量级；VerusHash 补 V2_3 并验证矿池路径。
- 保持默认构建与五平台 CI 纯 Go，所有算法结果与现有向量逐位一致。

## 实现约束

- 默认构建不启用 CUDA；CUDA 只在 `-tags cuda` + cgo 下编译，动态加载驱动 API，保留 NVRTC 运行时编译与 compute_61 内嵌 PTX 回退。
- 新哈希放在本仓库，不把 RandomX、GhostRider 等实现塞进只提供 CryptoNight 的 `gohome/crypto`。
- 所有算法改动必须保持与现有向量和 CPU 结果逐位一致；没有官方向量时用参考实现生成，并把生成方法写进测试注释。
- 新增第三方库必须可在 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64` 上编译；当前工具链 Go 1.27.3。
- 统一哈希入口保持 `Sum(blob, algo, height, seed)`；`hash.Algo()`、`Supported()`、`Test()` 是“是否支持”的唯一来源。
- 登录真实矿池只作为手工验收，不进入 CI；CI 继续跑单元测试和本地假矿池。
- 不在默认参数、测试或文档示例里写入可用的私人钱包；公开池地址不硬编码进测试。
- README 与 README_CN 在能力或数据变化后同步更新，不提前写成已支持；PLAN 用中文，代码注释用英文。
- 每个阶段单独提交；若目标池协议与本文不符，先改本文对应阶段，再改代码。

## 阶段 27：CUDA 端到端矿池验证

背景：迭代 6 后 `cn/gpu` 400.1 H/s、`cn/ccx` 1007.2 H/s、`cn-heavy/0` 523.2 H/s、`rx/0` 107.0 H/s 已具备实际提交能力，但 CUDA 验收仍以单元测试与假矿池为主。

要做的事：

- 开工前用 DNS/TCP 重新确认目标池仍在下发对应任务：`pool.supportxmr.com:3333`（`rx/0`）、`blo.pool-pay.com:3393`（`cn-heavy/xhv`）、`conceal.pool-pay.com:5200` / `ryo.pool-pay.com:5900`（`cn/gpu`）、`upx.pool-pay.com:3483`（`cn/upx2`）。
- 用 `-tags cuda` 构建，分别在 `-gpu=true` 下运行上述算法，使用测试钱包或公开低难度地址，记录登录、任务、GPU 批大小与 `HashSpeed` 日志。
- 至少对 `cn/gpu`、`cn-heavy/xhv` 或 `cn/ccx` 之一拿到真实份额接受（`accepted`/`OK`），并与 `-gpu=false` 的 CPU 行为对比。
- 若某池已停服或协议变化，记录日期、结果与替代池；不把活池地址写进测试或默认参数。
- 核对 GPU 批处理下提交的 nonce/mix 与 worker 行为（`cn/gpu` 的 4 字节 nonce、`gr` 的 76 偏移已有测试，真实池补充端到端证据）。

验收：

- 至少两个不同算法家族在活池上完成登录与任务接收；至少一个 GPU 批处理算法有真实份额接受记录（日期、池、算法、难度、结果）。
- 默认纯 Go 构建与 CUDA 构建在相同任务下都能正常提交；显存不足或内核失败时回退 CPU 的日志路径符合预期。
- 记录写入本文阶段记录与 README（若涉及能力或限制变化）。

## 阶段 28：CUDA 剩余性能短板（AstroBWT、yespower/yescrypt）

背景：迭代 5 全量实测 `astrobwt` 24.15 H/s（CPU 72.3 H/s，0.33 倍），`yespower`/`yescrypt` 为 CPU 的 2.6–5.4 倍（`yespower-tide` 424.72 H/s、`yescrypt` 351.53 H/s、`yespower-wavi` 26.52 H/s）。

要做的事：

- AstroBWT：定位 8 位 LSD 基数排序与 10.3 MiB 工作区访问的瓶颈；减少每哈希 32 线程 block 的同步与共享内存往返，复用工作区并尝试按 warp 处理；保持 SHA3-256、Salsa20 与稳定排序逐位一致。
- yespower/yescrypt：优化 `pwxform` 与 S 盒访问（共享内存/常量缓存、寄存器压力、按占用率选择批大小）；按变体（r8/r16/r32、N=2048/4096）分别测量。
- 重新生成 compute_61 内嵌 PTX，记录 ptxas 寄存器、共享内存与栈用量。
- 用 `-type benchmark` 对比迭代 6 数值，更新 README/README_CN 的 GPU 实测表。

验收：

- `astrobwt` 超过 CPU 单线程（> 72.3 H/s）；yespower/yescrypt 12 个变体均明显高于迭代 5，目标 ≥ 8–10 倍 CPU，至少所有变体 > 5 倍并记录上限。
- NVRTC 与内嵌 PTX 两条路径的官方向量与批内 nonce 与 CPU 逐位一致；`go test ./...`、`go test -tags cuda ./...` 通过。

## 阶段 29：RandomX CUDA 进一步优化

背景：迭代 6 后 `rx/0` 107.0 H/s、`rx/arq` 806.6 H/s；每 SM 仅 352 线程（11 块 × 32，共享内存 8448 B/块限制），解释器 42 条指令大 switch 有 warp 分歧，FP64 定向舍入的软件除法/开方开销大，仍低于 CPU 单线程（`rx/0` 172 H/s）。

要做的事：

- 尝试把每线程共享内存步长从 264 降到 256 字节（常驻 12 块/SM，约 +9% 线程）并复测 bank 冲突；或改为 block 64 / 调整共享内存布局降低块开销。
- 分析解释器指令分布与热点，为高频指令或程序片段做快速路径，减少 switch 分歧；评估软件 FP64 除法/开方是否可缓存或替换为等价实现（必须逐位一致）。
- 尝试按 warp 拆分指令流或调整编译器提示（`#pragma unroll`、`__launch_bounds__`），降低寄存器/栈（当前 128 寄存器、416 字节栈）。
- 重新生成 compute_61 内嵌 PTX，批大小继续按显存与占用率选择。

验收：

- 五个 RandomX 变体在 NVRTC 与内嵌 PTX 两条路径逐位一致；`rx/0` 吞吐明显高于 107.0 H/s（目标接近或超过 CPU 172 H/s），`rx/arq`/`rx/wow`/`rx/keva` 不退化。
- 全量 `go test ./...` 与 `go test -tags cuda ./...` 通过，README/README_CN 数据同步。

## 阶段 30：CPU 侧 yescrypt AVX2 SIMD

背景：`pwxform` 占 yescrypt 耗时约 76%，标量已到吞吐极限；`yescryptr16` 当前 42.4 ms/哈希。

要做的事：

- 新增 amd64 AVX2 实现（`//go:build amd64`，保留纯 Go 回退），重写 `pwxform` 内层乘法对与 S 盒读写。
- 确认 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64` 仍可编译，CI 默认路径保持纯 Go；必要时提供 `purego` 构建开关或运行时 CPU 特性检测。
- 用现有官方向量与 `-type benchmark -algo all` 验证逐位一致。

验收：

- `yescryptr16` 从 42.4 ms 降到 20 ms 量级（约 2 倍），其余 yescrypt/yespower 变体不退化。
- 五平台 `go build ./...` 通过，纯 Go 回退与 AVX2 路径向量一致；README/README_CN 更新。

## 阶段 31：VerusHash V2_3 与矿池对齐

背景：阶段 14 用真实区块确认节点布局是“头部 + CompactSize 前缀 + solution”，主网 solution 描述符版本 9 选择 VerusHash V2_3，本仓库仅 V2_2；`pool.verus.io` 的 `extra` 为 281 字节，矿池路径未验证。

要做的事：

- 补 V2_3 的 CLHash 变体（按 Verus 参考实现与当前主网区块），用真实区块 2000000 及后续区块验证区块哈希与 target。
- 确认 `pool.verus.io:9999` 的 `extra` 281 字节是完整 solution 还是需要补前缀/尾部数据；本地复现矿池任务哈希，必要时调整 `-protocol verus` 的 submit 字段。
- 更新 `hash/verus_realblock_test.go` 或新增向量测试，记录生成方法与区块高度。

验收：

- 当前主网区块在 V2_3 下哈希与 target 校验通过；`pool.verus.io` 活池登录、取任务并至少一次份额被接受（或记录明确阻塞原因与本地复现结果）。
- 纯 Go 与 CUDA 路径（若有）结果一致；README/README_CN 同步。

## 每个阶段的共同完成标准

一个阶段只有同时满足下面条件才算完成：

- 代码、测试、README、README_CN 一致。
- `go test ./...` 通过；涉及 CUDA 时 `go test -tags cuda ./...` 通过，并分别验证 NVRTC 与 `CPUMINER_CUDA_NO_NVRTC=1` 内嵌 PTX 两条路径。
- 新算法或性能变化出现在 `-type benchmark -algo all` 中，数值更新到 README 性能表。
- 计划中的手工矿池检查已经做完，并把日期和结果补回本文阶段记录。
- 每个阶段单独提交，便于回退。

## 建议提交顺序

1. 阶段 27：CUDA 端到端矿池验证。
2. 阶段 28：CUDA 剩余性能短板（AstroBWT、yespower/yescrypt）。
3. 阶段 29：RandomX CUDA 进一步优化。
4. 阶段 30：CPU 侧 yescrypt AVX2 SIMD。
5. 阶段 31：VerusHash V2_3 与矿池对齐。

## 阶段记录

| 阶段 | 状态 | 记录 |
| --- | --- | --- |
| 27 CUDA 端到端矿池验证 | 完成 | 2026-12-27：用 `-tags cuda` 构建（GTX 1070，NVRTC）与本地生成的临时测试地址（XMR 前缀 18、XHV 0x5af4、CCX 0x7ad4、UPX 0x161f23、RYo 0x2ce192；未写入仓库）实测：`blo.pool-pay.com:3393` `cn-heavy/xhv`（diff 5000）3/3 份额接受，HashSpeed 486.4 H/s；`conceal.pool-pay.com:5200` `cn/gpu`（diff 5000）5/5 接受，240–288 H/s；`upx.pool-pay.com:3483` `cn/upx2`（diff 5000–10000）41 接受、3 个切任务在途份额 `Job expired`，连续 3 次拒绝触发 failover 断开重连；`ryo.pool-pay.com:5900` `cn/gpu` 登录与任务正常；`pool.supportxmr.com:3333` `rx/0`（diff 75000，高度 3837120–3837123）登录、任务与自动重连正常，10 分钟未命中份额。发现：`blo` 登录后首个 keepalive（id=2）与登录竞争返回一次 Unauthenticated，不影响份额；`upx` 高算力切任务时会触发连续 Job expired 并被 failover 判失败；`supportxmr` 30 秒任务轮换与区块高度更新会丢弃在途 19 秒 GPU 批次，有效速度 34–68 H/s（benchmark 107 H/s），且约 5 分钟无份额时池关闭连接后自动重连。未改代码，以上作为后续优化项。 |
| 28 CUDA 剩余性能短板 | 完成 | 2026-12-28：AstroBWT 内核改为 256 线程/块、`__launch_bounds__(256,2)`、两遍 10 位桶排序 + 每 warp 低 10 位分组 + 插入排序、标量寄存器 Keccak（SHA3 从 412ms 降到 71.9ms/批），GTX 1070 空闲实测 250.42 H/s（CPU 72.3 H/s，3.46 倍）；yespower/yescrypt 重写内核（滚动 SHA-256、快速 PBKDF2、uint4 S 盒/b/x、标量 pwxform、v10 展开、`__noinline__` 热函数）并把批大小改为按空闲显存减 1 GiB 余量直接计算（不再限制为 2 的幂，yescrypt r8 约 3079、r32 约 386，小于 480 用 16 线程块），ptxas：AstroBWT 128 寄存器、208 字节栈、40992 字节静态共享内存、0 spill；yespower 253 寄存器、2144 字节栈、0 spill；12 个变体空闲 GPU 实测 yescrypt 612.28、yescryptr8 615.65、yescryptr16 175.66、yescryptr32 130.91、yespower 214.80、yespower-sugar 215.42、yespower-tide 894.43、yespower-r16 215.66、yespower-cryply 176.40、yespower-jagar 118.02、yespower-wavi 131.51、yespower-bsty 618.63 H/s。相对迭代 6 README 的 CPU 基线（65.6/76.3/17.6/9.9/24.9/26.0/91.4/24.0/19.6/11.9/10.3/75.0 H/s）为 8.07–13.22 倍，全部 >8 倍；但阶段 30 的 AVX2 与同一空闲主机重测后 CPU 数值升高（yescrypt 204.4、r8 222.9、r16 49.2、r32 26.4、yespower 39.4、sugar 42.2、tide 158.6、r16 41.4、cryply 60.0、jagar 40.0、wavi 30.9、bsty 229.6 H/s），按当前 CPU 为 2.7–5.6 倍（记录为限制；GPU 端已受每哈希 S 盒/V 数组显存与单线程标量 pwxform 吞吐约束，继续提升需更多显存或不同算法布局）。NVRTC 与内嵌 PTX 两条路径的 12 变体向量/批内 nonce 均通过，纯 Go 与 CUDA 全量测试通过，五平台纯 Go 交叉编译通过。 |
| 29 RandomX CUDA 进一步优化 | 完成 | 2026-12-28：程序按批转置存放（同一 pc 连续取指），解释器把每条 VM 指令唯一可能的一次 scratchpad 读取提到 opcode switch 外并把寄存器读写合并为一次写回，随后加入下一条指令预取；ptxas 保持 128 寄存器、416 字节栈、0 spill。批大小改为在 480 MiB 显存余量与常驻线程上限内向下取 32 的倍数（GTX 1070：rx/arq 5280、rx/wow/rx/keva 4608、rx/0/rx/sfx 2304；worker 支持非 2 幂批）。未改 264 字节共享内存步长：264 对 64 位共享访问已是 2-way 最小冲突，而占用率受显存（每线程 L3+6.1 KiB）而非共享内存限制，降到 256 只会增加 bank 冲突且不增加常驻块。空闲 GPU 实测：rx/0 172.0（CPU 171.7，1.00 倍，较 107.0 提升 1.6 倍）、rx/wow 267.1（1.50 倍）、rx/arq 1217.6（1.08 倍）、rx/sfx 170.1（0.88 倍）、rx/keva 262.8（1.19 倍），全部不回退；NVRTC 与内嵌 PTX 的 5 变体向量与批内 nonce 逐位一致，全量测试通过。 |
| 30 CPU 侧 yescrypt AVX2 SIMD | 完成 | 2026-12-28：新增独立包 `internal/yespoweravx`（`//go:build amd64`，因 Go 不允许 cgo 包内含汇编文件而拆包），用 AVX2 gather/32×32→64 乘法一次并行 4 组 pwxform 6 轮，入口/出口做 4×4 转置；运行时 CPUID + XGETBV 检测 AVX2，不支持或非 amd64 平台回退原标量 Go 实现，yespower 1.0 仍走标量。`yescryptr16` 从 42.4 ms/哈希降到约 20.3 ms（benchmark 49.2 H/s，原 17.6 H/s，约 2.8 倍；相对本轮 profile 的 43.23 ms 约 2.1 倍），其余 yescrypt 0.5 变体同步提升，yespower 1.0 不变；全部 yespower/yescrypt 向量逐位通过；另外临时强制 `avx2OK=false` 在 amd64 上跑同一批 yespower 向量也通过，确认标量回退与 AVX2 路径逐位一致；五平台纯 Go 交叉编译通过。 |
| 31 VerusHash V2_3 与矿池对齐 | 完成 | 2026-12-28：CPU 与 CUDA 的 CLHash 循环均加入 V2_3 每轮额外 CLMUL 累加；V2_3 PBaaS 区块按节点规则清除非规范头部字段（prevhash/merkle/sapling/bits/nonce）与描述符 MMR 根后哈希，version/time/PBaaS 头部/solution 尾部保留。真实主网区块 4382500（descriptor 9，3 个 PBaaS 头部，bits 0x1b23d59b）哈希与 target 校验通过，区块 2000000（V2_2）保持通过。确认 `pool.verus.io:9999` 的 `extra` 是裁剪掉尾部零的 1344 字节 solution（实测 281 字节）：矿工补齐 1344 字节，写入 `fd4005` 前缀，把 extranonce1 放在 solution 尾部 1329–1332，4 字节计数器放在 1333–1336（blob 偏移 1476，任务 1487 字节），submit 发送完整 2694 十六进制字符 solution；`-protocol verus` 旧 V2_2 布局保留。2026-12-28 用 `-tags cuda` 连接活池（本地生成的临时地址，未写入仓库，share target `0000004000000000...`）实测 2/2 份额接受、0 失败，速度约 598–619 kH/s；故意提交未达 target 份额得到池返回 low difficulty share 0.0002114350809988354，本地摘要算得 0.000211，确认哈希一致。GPU 基准 665,353 H/s；纯 Go、CUDA NVRTC 与内嵌 PTX 测试全部通过。 |
