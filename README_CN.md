# go-cpuminer

[<img src="https://img.shields.io/github/license/esrrhs/go-cpuminer">](https://github.com/esrrhs/go-cpuminer)
[<img src="https://img.shields.io/github/languages/top/esrrhs/go-cpuminer">](https://github.com/esrrhs/go-cpuminer)
[<img src="https://img.shields.io/github/v/release/esrrhs/go-cpuminer">](https://github.com/esrrhs/go-cpuminer/releases)
[<img src="https://img.shields.io/github/downloads/esrrhs/go-cpuminer/total">](https://github.com/esrrhs/go-cpuminer/releases)
[<img src="https://img.shields.io/docker/pulls/esrrhs/go-cpuminer">](https://hub.docker.com/repository/docker/esrrhs/go-cpuminer)
[<img src="https://img.shields.io/github/actions/workflow/status/esrrhs/go-cpuminer/go.yml?branch=master">](https://github.com/esrrhs/go-cpuminer/actions)

[English](./README.md) | 中文

用纯 Go 实现的 CPU 挖矿工具。

## 特性

- 纯 Go 实现，可编译到 Go 支持的任意平台
- 算法：`rx/0`（RandomX）、`rx/wow`（RandomWOW）、`rx/arq`（RandomARQ）、`rx/sfx`（RandomSFX）、`rx/keva`（RandomKEVA）、`cn/0`、`cn/1`、`cn/2`、`cn/r`、`cn/fast`、`cn/half`、`cn/xao`、`cn/rto`、`cn/rwz`、`cn/zls`、`cn/double`、`cn-lite/0`、`cn-lite/1`、`cn-heavy/0`、`cn-heavy/tube`、`cn-heavy/xhv`、`cn-pico`、`cn-pico/tlo`、`cn/ccx`、`cn/gpu`、`cn/upx2`、`argon2/chukwa`、`argon2/chukwav2`、`argon2/wrkz`、`astrobwt`、`yespower`、`yespower-cryply`、`yespower-jagar`、`yespower-wavi`、`yespower-bsty`、`yespower-sugar`、`yespower-tide`、`yespower-r16`、`yescrypt`、`yescryptr8`、`yescryptr16`、`yescryptr32`、`gr`、`kawpow/rvn`、`verushash`
- Kryptokrona 的共识算法是 CryptoNight Lite v1，用 `-algo cn-lite/1` 即可
- 支持 Stratum 2.0 协议，可用明文 TCP 或 TLS；另实现 Bitcoin Stratum（`-protocol bitcoin`）的订阅/授权/任务/提交，支持 `gr`、`kawpow/rvn`、yescrypt 系列与 yespower 系列；Verus 池走 `-protocol verus`，任务比普通 Bitcoin Stratum 多出 sapling root 与 solution 两个头部字段
- RandomX 默认使用 256 MiB cache 和约 2 GiB dataset；`-rx-light` 跳过 dataset，速度会明显变慢
- 可选的 CUDA 后端，用 `cuda` 构建标签隔离（cgo + NVIDIA 驱动；内核在运行时用 NVRTC 编译，找不到 NVRTC 时回退到内嵌的 compute_61 PTX），覆盖 `kawpow/rvn`、全部 CryptoNight 算法（`cn/gpu`、`cn/ccx`、`cn/upx2`、18 个经典变体和 6 个 `cn/gr-*` 轮）、三个 Argon2 算法、`astrobwt`、`verushash`、全部 yespower 变体、四个 yescrypt 变体、GhostRider（`gr`，含 15 个核心哈希与 6 个 CN 轮）以及五个 RandomX 变体（`rx/0`、`rx/wow`、`rx/arq`、`rx/sfx`、`rx/keva`，仅 full-memory 模式）；默认构建仍是纯 Go。RandomX light 模式（`-rx-light`）仍在 CPU 上计算
- 矿池下发尚未实现的算法时直接拒绝任务，不会用错误哈希去提交

## 编译

```
go build
```

可选的 CUDA 构建（KawPow、CryptoNight、Argon2、AstroBWT、VerusHash、yespower/yescrypt、GhostRider 与 RandomX）：

```
go build -tags cuda
```

CUDA 构建在编译时需要 cgo 和 C 编译器。运行时动态加载 `nvcuda.dll` / `libcuda.so.1`，只依赖 NVIDIA 驱动；如果系统里有 NVRTC（通过 `CPUMINER_NVRTC` 指定或安装了 CUDA Toolkit），启动时会按当前显卡架构编译内核，否则回退到内嵌的 compute_61 PTX。设置 `CPUMINER_CUDA_NO_NVRTC=1` 可强制使用内嵌 PTX。KawPow 按 8192 个 nonce 一批计算；CryptoNight 每个哈希在显存中占一份 scratchpad（按变体为 128 KiB 到 4 MiB），批大小同时受空闲显存（保留 1 GiB 余量）、内核常驻线程上限与 SM 均衡约束，8 GB 的 GTX 1070 对 2 MiB 变体取 2880、对 1 MiB 及更小 scratchpad 取 3840、对 4 MiB 的 `cn-heavy/*` 取 1536。Argon2 复用同一块共享 scratchpad 存放每个哈希的 256 KiB 或 1 MiB 内存块，按空闲显存最多取 8192 个哈希一批。AstroBWT 每个哈希需要约 10.3 MiB 工作区（两阶段 Salsa20 数据加两个索引数组），8 GB 显卡上最多 512 个哈希一批（约 5.1 GiB），并随空闲显存缩减。VerusHash 每个哈希保留 9472 字节 key 工作区（8832 字节 CLHash key 加 640 字节 keyed 轮常量），8 GB 显卡上最多 4096 个哈希一批（约 37 MiB）；在没有硬件 AES 的显卡上使用软件 AES T 表与 CLMUL。yespower/yescrypt 每个哈希保留 S 盒片（yespower 0.5 为 8 KiB，yespower 1.0 为 96 KiB）、b/x 块以及 N*r*128 字节的 V 数组（2 MiB 到 16 MiB），批大小按空闲显存减去 1 GiB 余量计算并限制在 4096（8 GB 显卡上 r=8/N=2048 约 3079，r=32/N=2048 约 770，r=16/N=4096 约 772，N=4096/r=32 约 386；使用 32 线程 block，不足 480 个哈希时改用 16 线程 block）。内核把 pwxform 标量保留在寄存器，S 盒与 b/x 块用 uint4 访问，并使用滚动 SHA-256 调度和快速 PBKDF2 路径。GhostRider 每个哈希保留每轮 64 字节、共 18 轮的环形缓冲，并在三个 CN 轮中使用最大的 GhostRider CN 工作区（2 MiB），8 GB 显卡上最多 1024 个哈希一批（约 2 GiB）。RandomX 只支持 full-memory 模式：约 2 GiB 的 dataset 固定在显存中，seed 或变体变化时替换；每个哈希需要一份 scratchpad 槽位（L3 加上 4 KiB 编译后程序和 2.2 KiB 熵缓冲，约 L3 + 6.1 KiB）。每线程的 256 字节寄存器文件放在共享内存（32 线程 block、264 字节步长、动态共享内存 8448 字节），编译后的程序按批转置存放，使同一 pc 的线程能连续取指；解释器把每条 VM 指令唯一可能的一次 scratchpad 读取提到 opcode switch 之外，并预取下一条指令；批大小向下取 32 的倍数，同时满足“与 dataset 一起放下并保留 480 MiB 余量”和“不超过内核常驻线程上限”（GTX 1070 每 SM 11 块、共 5280 线程），8 GB 显卡上 `rx/arq` 取 5280、`rx/wow`/`rx/keva` 取 4608、`rx/0`/`rx/sfx` 取 2304；light 模式（`-rx-light`）以及内核固定编译选项之外的 VM 配置留在 CPU。显存不足时都会回退 CPU。默认构建和发布矩阵仍是纯 Go，不启用 CUDA。

交叉编译各平台并打包：

```
./pack.sh
```

## 用法

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-v`、`-version` | | 打印版本、git commit、分支和编译时间 |
| `-type` | `miner` | `miner` / `benchmark` / `test` |
| `-algo` | `rx/0` | 算法名称 |
| `-server` | `pool.supportxmr.com:3333` | 矿池地址；逗号分隔的列表或重复该参数即可启用 failover |
| `-user` | | 钱包 / 用户名；miner 模式必填 |
| `-pass` | `x` | 密码 |
| `-thread` | `1` | 工作线程数 |
| `-protocol` | `auto` | 矿池协议：`auto`/`cryptonote`/`bitcoin`/`verus`/`solo` |
| `-tls` | `false` | 使用 TLS 连接；`stratum+ssl://` 也会启用 TLS |
| `-tls-skip-verify` | `false` | 跳过 TLS 证书校验；HashVault `:443` 这类自签证书矿池需要打开 |
| `-rx-light` | `false` | RandomX light 模式：不建 dataset，速度明显变慢 |
| `-gpu` | `false`（`cuda` 构建默认 `true`） | 对支持的算法启用 CUDA GPU 计算 |
| `-gpu-device` | `0` | CUDA 设备序号 |
| `-nolog` | `0` | `>0` 时不写日志文件 |
| `-noprint` | `0` | `>0` 时不输出到 stdout |
| `-loglevel` | `info` | 日志级别 |
| `-profile` | `0` | pprof HTTP 端口 |
| `-cpuprofile` | | CPU profile 文件 |
| `-memprofile` | | 内存 profile 文件 |
| `-config` | | JSON 配置文件；命令行参数优先于它 |

### 配置文件

`-config` 读取一个 JSON 文件，只应用文件里出现的键：

```
{"algo": "rx/0", "user": "<你的门罗钱包地址>", "server": ["pool-a:3333", "pool-b:3333"], "thread": 4, "protocol": "auto"}
```

文件里出现的键才会生效，命令行上给出的参数永远优先于文件。`server` 既可以是一个字符串，也可以是字符串数组。未知的键会被拒绝，不支持 YAML。

### 多矿池与断线重连

`-server` 可以给一个矿池、逗号分隔的列表，或重复写多次。miner 同一时间只保持一条连接，按列表顺序尝试：

```
./go-cpuminer -server pool-a:3333,pool-b:3333 -user <你的门罗钱包地址> -pass x -algo rx/0
```

连续失败三次就放弃当前矿池。失败包括连接/登录失败和份额被拒绝；中间只要有一个份额被接受就重新计数，因此“连接还在但全部拒绝”的矿池同样会被换掉。重试间隔按指数退避，从 1s 起、上限 60s；连接稳定保持 30s 后退避回到 1s，避免矿池重启后要等一分钟才连上。日志会区分两种情况：`pool closed the connection` 表示对端主动断开，`network error: ...` 表示拨号或套接字出错。

如果矿池保持连接但 120 秒内没有下发 job 或 target 更新，看门狗会主动断开并按同一套流程重连，避免矿池挂死时 worker 一直算陈旧任务。连续三次这样的断开同样计为失败，会切换到下一个矿池。

### Monero（RandomX）

```
./go-cpuminer -server pool.supportxmr.com:3333 -user <你的门罗钱包地址> -pass x -algo rx/0
```

第一个任务会构建 RandomX dataset，耗时较长并占用约 2 GiB 内存。分配失败时 miner 会自动退到 light 模式并写日志。需要强制 light 模式时：

```
./go-cpuminer -server pool.supportxmr.com:3333 -user <你的门罗钱包地址> -pass x -algo rx/0 -rx-light
```

HashVault 的 `:443` 使用自签证书：

```
./go-cpuminer -server pool.hashvault.pro:443 -user <你的门罗钱包地址> -pass x -algo rx/0 -tls -tls-skip-verify
```

### CryptoNight（Haven）

```
./go-cpuminer -server blo.pool-pay.com:3393 -user <你的 Haven 钱包地址> -pass x -algo cn-heavy/xhv
```

### Ravencoin（KawPow）

```
./go-cpuminer -server rvn.2miners.com:6060 -user <你的 Ravencoin 钱包地址> -pass x -algo kawpow/rvn -protocol bitcoin
```

KawPow 在 CPU 上的作用是验证算法：单线程大约 70 H/s，与 GPU 矿机差几个数量级。KawPow 任务带 32 字节 header hash 和区块高度，矿工对 `header_hash || nonce`（8 字节 nonce）做哈希，提交字段是 `[user, job_id, nonce, mix_hash]`；难度只比较哈希高 64 位。

用 `-tags cuda` 构建后，`kawpow/rvn` 默认走 NVIDIA GPU（`-gpu=false` 关闭，`-gpu-device` 选择显卡）。GPU 会在显存里生成当前 epoch 的 DAG：当前主网 epoch 约需 6 GiB，显存不足或找不到 CUDA 设备时会记录一次原因并继续用 CPU 计算。GTX 1070（8 GB，compute 6.1，epoch 0，批大小 8192）实测桌面有其他程序占用 GPU 时约 0.83 MH/s，GPU 空闲时约 1.25 MH/s。多个 worker 共享同一块 GPU，批处理串行执行，通常 `-thread 1` 最快。仓库中的其余算法在 `cuda` 构建下也都有 CUDA 路径（批大小与显存限制见上文编译一节）；RandomX light 模式仍在 CPU 上计算。

### Fennec（yescryptr16）

```
./go-cpuminer -server fnnc.pool-pay.com:4100 -user <你的 Fennec 钱包地址> -pass x -algo yescryptr16 -protocol bitcoin
```

yescrypt 系列（`yescrypt`、`yescryptr8`、`yescryptr16`、`yescryptr32`）与 yespower 系列都走 Bitcoin Stratum。这类矿池下发的分片难度是比特币标准的 65536 倍，所以程序会先把 `mining.set_difficulty` 除以 65536 再算 target；不做这一步，提交的 share 会全部被拒。在 amd64 上，纯 Go 构建现在用 AVX2 汇编内核（`internal/yespoweravx`，运行时 CPUID/XGETBV 检测，不支持 AVX2 或其他架构/平台时回退标量路径）执行 yescrypt 0.5 的 `pwxform` 热点，yescryptr16 单线程提升到约 49 H/s（每个哈希 20.3 ms），其他 yescrypt/yespower 0.5 变体约提升 1.8–2 倍；yespower 1.0 变体仍走标量路径。与专用 SIMD 矿工相比仍有差距，适用场景是验证正确性而不是追求算力。

### Verus（VerusHash 2.2 / 2.3）

```
./go-cpuminer -server <verus 矿池地址> -user <你的 Verus 钱包地址> -pass x -algo verushash -protocol verus
```

Verus 矿池也用 Stratum，但任务不是比特币任务：coinbase 与 merkle 树由矿池自己组装，所以 `mining.notify` 不再给 coinb1/coinb2 与 merkle 分支，而是直接给头部字段；`mining.subscribe` 只回 `[null, extranonce1]`。以下字段在 `pool.verus.io:9999` 上实测确认：

```
mining.notify: [job_id, version, prevhash, merkleroot, saplingroot, ntime, bits, clean, extra]
mining.set_target: 32 字节大端份额 target（没有 mining.set_difficulty）
mining.submit: [user, job_id, ntime, extranonce2, solution]
```

参与哈希的是完整序列化头部加 solution：

```
version(4) prevhash(32) merkle(32) sapling(32) ntime(4) bits(4) nonce(32) fd4005 solution(1344)
```

当前 V2_3 PBaaS 任务中，`mining.notify` 的 `extra` 是 daemon 的 1344 字节 solution 去掉尾部零（在 `pool.verus.io:9999` 上实测为 281 字节）。矿工把它补齐回 1344 字节，将矿池 `extranonce1` 写入保留的 15 字节尾部（solution 字节 1329–1332），并在 solution 字节 1333–1336 放置 4 字节小端计数器，因此任务计数器在 blob 偏移 1476，一个任务覆盖 2^32 个哈希。`mining.submit` 提交完整的 `fd4005` + 1344 字节 solution（2694 个十六进制字符）；矿池自己重建头部（daemon nonce 不下发给矿工），并要求 `extranonce1` 出现在最后 15 字节中。对带 PBaaS 头部的 V2_3 区块，daemon/矿池哈希的是规范化副本：清除非规范头部字段（prevhash、merkle root、sapling root、bits、nonce）和描述符中的 MMR 根，保留 version、time、PBaaS 头部和 solution 尾部；当输入是 140+3+1344 的完整区块 blob 时 `verusHash` 会自动做这一清除。旧 V2_2 任务（solution 版本 <= 6）仍按 140 字节头部 + `extra` 布局，计数器在偏移 112。

所有哈希和数值字段都已按头部字节序给出。份额比较按小端 256 位整数，因此实现里只比较摘要的高 64 位。`-type benchmark -algo verushash` 在本机单线程约 6000 H/s；使用 `cuda` 构建并开启 `-gpu` 时，VerusHash（V2_2 与 V2_3）在 GPU 上批量计算，结果与 CPU 逐位一致（GTX 1070 配内嵌 compute_61 PTX 约 665,000 H/s）。

验证：主网区块 2000000（描述符版本 6，V2_2）和主网区块 4382500（描述符版本 9，带 3 个 PBaaS 头部，显示哈希 `000000000006209d7ad26f730eb8f1bc58c3b3f7c53e04486803b71af7f668f8`，bits `0x1b23d59b`）都能复现区块哈希并通过 target（见 `hash/verus_realblock_test.go`）。2026-12-28 用 `-tags cuda` 构建连接 `pool.verus.io:9999`（本地生成、未写入仓库的测试地址，share target `0000004000000000...`）实测 2/2 份额被接受、0 失败，速度约 598–619 kH/s；对故意不满足 target 的份额，矿池返回的 low difficulty share 值为 0.0002114350809988354，与本地摘要算出的 0.000211 一致，说明本地与矿池哈希一致。

### solo 模式（直连门罗节点）

```
./go-cpuminer -server http://127.0.0.1:18081 -user <你的门罗钱包地址> -pass x -algo rx/0 -protocol solo
```

solo 模式没有矿池：`-server` 是节点的 JSON-RPC 地址，miner 用 `-user` 的钱包调用 `get_block_template`，coinbase 直接付给该钱包。每 30 秒以及节点返回的区块模板变化时都会刷新任务并重新开始 nonce 搜索；找到的区块用 `submit_block` 提交，而不是提交份额。哈希 blob 是 76 字节（major/minor、5 字节 varint 时间戳、32 字节前块哈希、4 字节 nonce、32 字节 merkle root），nonce 在偏移 39；写回找到的 nonce 时，模板 blob 用的也是同一偏移。

门罗主网难度约 3x10^11，CPU 挖不到块，这个模式请配测试链或自己可控的节点使用。节点需要 HTTP basic auth 时，把凭据写在 `-server` 里即可，例如 `http://user:pass@127.0.0.1:18081`；RPC 端口请只监听本机或放在反向代理后面。

solo 模式也支持多个节点（`-server a,b` 或重复写多次）：启动时选第一个可用的节点，某次 RPC 失败会切到下一个节点重试，成功的节点会保持为当前节点。

### NiceHash

Bitcoin Stratum 矿池如果在订阅结果里列出 `mining.set_extranonce`（NiceHash 的代理会这样），miner 会在握手阶段发 `mining.extranonce.subscribe`，之后跟随 `mining.set_extranonce` 的轮换重建 coinbase 与 merkle root，不必等新任务。CryptoNote 一侧的 `nicehash` 扩展也已处理：最高字节的 nonce 不动，保留代理分配的三个字节。

### 性能测试 / 挖矿测试

```
./go-cpuminer -type benchmark -algo rx/0
./go-cpuminer -type benchmark -algo cn-heavy/xhv
./go-cpuminer -type benchmark -algo all
./go-cpuminer -type test -algo rx/0
```

### Docker

```
docker run --name go-cpuminer -d --restart=always esrrhs/go-cpuminer ./go-cpuminer -server pool.supportxmr.com:3333 -user <你的门罗钱包地址> -pass x -algo rx/0
```

### 任务长度限制

任务必须能放进固定缓冲区，放不下就直接丢弃，不会拿去哈希：

- **Blob**：CryptoNote/RandomX/Argon2/AstroBWT 任务为 76 字节（nonce 在偏移 39，共 4 字节）；比特币头部 80 字节（nonce 在 76）；KawPow 为 40 字节（32 字节 header hash 加偏移 32 处的 8 字节 nonce）；Verus V2_3 为 1487 字节（140 字节头部 + `fd4005` + 1344 字节 solution，4 字节 nonce 在偏移 1476 的 solution 保留尾部），旧 V2_2 为 140 字节头部加 `extra`、nonce 在偏移 112。硬上限 `kMaxBlobSize = 4096` 字节，更长的任务直接丢弃。
- **Seed**：RandomX 系列固定 32 字节（`kMaxSeedSize = 32`）；没有合法 `seed_hash` 的 RandomX 任务会被丢弃。
- **Nonce**：除 KawPow（8 字节）外都是 4 字节。任务可以覆盖 nonce 偏移（WrkzCoin 的布局用 73），NiceHash 的 CryptoNote 扩展会把序号掩到 3 字节。
- **Target**：4 字节小端难度 target、8 字节原始 target，或 32 字节 target（KawPow 与 Verus）；比较时只看哈希高 64 位。

## 性能

单线程哈希速度对比 [xmrig](https://github.com/xmrig/xmrig) 6.26.0。测试环境：Windows amd64，Intel Core i7-6700K @ 4.00GHz，均为 1 线程；xmrig 使用 `--no-huge-pages`。go-cpuminer 一列可用 `./go-cpuminer -type benchmark -algo all` 复现。

| 算法 | xmrig (H/s) | go-cpuminer (H/s) | go / xmrig |
| --- | ---: | ---: | ---: |
| `cn/0` | 41.9 | 15.5 | 37% |
| `cn/1` | 39.6 | 25.3 | 64% |
| `cn/2` | 47.4 | 31.3 | 66% |
| `cn/r` | 28.1 | 5.0 | 18% |
| `cn/fast` | 67.8 | 53.8 | 79% |
| `cn/half` | 76.7 | 54.7 | 71% |
| `cn/xao` | 19.2 | 17.5 | 91% |
| `cn/rto` | 39.2 | 31.6 | 81% |
| `cn/rwz` | 57.6 | 37.0 | 64% |
| `cn/zls` | 55.4 | 33.8 | 61% |
| `cn/double` | 20.0 | 11.1 | 56% |
| `cn-lite/0` | 102.2 | 75.8 | 74% |
| `cn-lite/1` | 119.4 | 82.9 | 69% |
| `cn-heavy/0` | 27.3 | 16.9 | 62% |
| `cn-heavy/tube` | 22.2 | 17.0 | 77% |
| `cn-heavy/xhv` | 21.1 | 17.8 | 84% |
| `cn-pico` | 612.3 | 327.9 | 54% |
| `cn-pico/tlo` | 628.5 | 345.7 | 55% |

go-cpuminer 整体慢于 xmrig，因为它是纯 Go 实现，而 xmrig 使用手写汇编。差距最大的是 `cn/r`。

### 全部算法单线程实测

下表是 2026-12-20 在同一个 i7-6700K 上按“每个算法单独起进程、预热一次后取 8 秒窗口的最后三次采样均值”得到的，解法见 `-type benchmark -algo <算法名>`。同一台机器上跨次运行会因频率与后台负载相差 ±30%，所以只用于判断数量级与相对快慢，不要当成精确基准。

#### RandomX

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `rx/0` | 171.7 | 门罗等 CryptoNote 矿池；默认算法 |
| `rx/wow` | 178.2 | Wownero；无公开矿池，只能 solo |
| `rx/arq` | 1131.7 | ArQmA；无可用公开矿池 |
| `rx/sfx` | 193.9 | Safex Cash；无可用公开矿池 |
| `rx/keva` | 221.6 | Keva；无可用公开矿池 |

使用 `-tags cuda` 时五个变体也可以在 GPU 上以 full-memory 模式计算（dataset 在显存中，与 CPU 逐位一致）。内核把每线程寄存器文件放在共享内存，把编译后的程序按批转置以实现连续取指，把每条 VM 指令唯一可能的一次 scratchpad 读取提到 opcode switch 之外，并预取下一条指令；批大小向下取 32 的倍数，受 480 MiB 显存余量与常驻线程上限约束（8 GB 显卡上 `rx/arq` 取 5280、`rx/wow`/`rx/keva` 取 4608、`rx/0`/`rx/sfx` 取 2304）。2026-12-28 在测试用 GTX 1070（内嵌 PTX，P0 加速约 2.0 GHz，GPU 空闲）上实测：`rx/arq` 1217.6 H/s、`rx/wow` 267.1 H/s、`rx/keva` 262.8 H/s、`rx/sfx` 170.1 H/s、`rx/0` 172.0 H/s，约为上表 CPU 单线程数值的 0.88–1.50 倍（`rx/0` 比此前内核快约 1.6 倍）；仍是每哈希单线程、受延迟限制的解释器，定位为 CPU 的补充路径而非大幅加速。

#### CryptoNight（经典）

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `cn/0` | 15.8 | 无可用矿池 |
| `cn/1` | 15.9 | 无可用矿池 |
| `cn/2` | 15.0 | 无可用矿池 |
| `cn/r` | 2.9 | 无可用矿池 |
| `cn/fast` | 30.9 | 无可用矿池 |
| `cn/half` | 27.6 | 无可用矿池 |
| `cn/xao` | 9.1 | 无可用矿池 |
| `cn/rto` | 16.6 | 无可用矿池 |
| `cn/rwz` | 21.6 | 无可用矿池 |
| `cn/zls` | 20.5 | 无可用矿池 |
| `cn/double` | 7.6 | 无可用矿池 |
| `cn-lite/0` | 47.5 | 无可用矿池 |
| `cn-lite/1` | 47.8 | Kryptokrona 的共识算法 |
| `cn-heavy/0` | 9.5 | 无可用矿池 |
| `cn-heavy/tube` | 9.4 | 无可用矿池 |
| `cn-heavy/xhv` | 10.2 | Haven；可用矿池 blo.pool-pay.com:3393；2026-12-27 GPU 份额被接受 |
| `cn-pico` | 222.9 | 无可用矿池 |
| `cn-pico/tlo` | 214.5 | 无可用矿池 |

#### CryptoNight 扩展

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `cn/ccx` | 13.1 | Conceal 旧哈希；无可用矿池；`-tags cuda` 可用 GPU |
| `cn/gpu` | 0.25 | Conceal 与 Ryo；2026-12-20 实测有可用矿池；2026-12-27 GPU 份额被接受；`-tags cuda` 可用 GPU |
| `cn/upx2` | 321.7 | uPlexa 与 WrkzCoin；2026-12-27 GPU 份额被接受 |
| `cn/gr-dark` | 67.2 | 仅 GhostRider 的一轮，不是矿池算法 |
| `cn/gr-dark-lite` | 73.0 | 仅 GhostRider 的一轮，不是矿池算法 |
| `cn/gr-fast` | 16.9 | 仅 GhostRider 的一轮，不是矿池算法 |
| `cn/gr-lite` | 28.0 | 仅 GhostRider 的一轮，不是矿池算法 |
| `cn/gr-turtle` | 157.2 | 仅 GhostRider 的一轮，不是矿池算法 |
| `cn/gr-turtle-lite` | 163.6 | 仅 GhostRider 的一轮，不是矿池算法 |

用 `-tags cuda` 构建后，全部 CryptoNight 算法（`cn/gpu`、`cn/ccx`、`cn/upx2`、18 个经典变体和 6 个 `cn/gr-*` 轮）走 NVIDIA GPU（`-gpu=false` 关闭）。每个哈希在显存中占一份按变体大小决定的 scratchpad（标准 CryptoNight 2 MiB、lite 1 MiB、heavy 4 MiB、pico 与 `cn/gr-*` 256–512 KiB）；批大小同时受空闲显存（保留 1 GiB 余量）、内核常驻线程上限与 SM 均衡约束，8 GB 的 GTX 1070 对 2 MiB 变体取 2880、对 1 MiB 及更小 scratchpad 取 3840、对 4 MiB 的 `cn-heavy/*` 取 1536。`cn/gpu` 内核把主循环的 16 组计算改为紧凑循环（230 寄存器、9280 字节静态共享内存、400 字节栈），通用内核逐项对齐 gohome 的 CryptoNight 实现，覆盖 variant 1/2 tweak、heavy 初始化与收尾、反向 shuffle、rto/xhv tweak，以及随高度生成的 `cn/r` 随机数学程序。GTX 1070（8 GB，compute 6.1，NVRTC，GPU 加速约 2.0 GHz，2026-12-27 逐算法 benchmark）实测 `cn/ccx` 1007.2 H/s（CPU 13.1 H/s，76.9 倍）、`cn/gpu` 400.1 H/s（CPU 0.25 H/s，1600 倍）；18 个经典变体为 CPU 的 14.8–69.0 倍（`cn/0` 576.2、`cn/r` 199.8、`cn/fast` 1036.6、`cn-lite/0` 1174.6、`cn-heavy/0` 523.2、`cn-pico` 3305 H/s），`cn/upx2` 11884 H/s（36.9 倍），6 个 `cn/gr-*` 轮为 1039–4640 H/s（28.4–61.5 倍），比上一版内核与批大小选择快 1.06–2.30 倍；逐算法完整数据见本节末尾的 GPU 实测表。显存不足或内核失败时会记录一次原因并回退 CPU。

2026-12-27 用 `-tags cuda` 构建（GTX 1070，NVRTC，本地生成且未写入仓库的测试地址）做活池验证：`blo.pool-pay.com:3393`（`cn-heavy/xhv`，diff 5000）3/3 份额被接受，486.4 H/s；`conceal.pool-pay.com:5200`（`cn/gpu`，diff 5000）5/5 接受，240–288 H/s；`upx.pool-pay.com:3483`（`cn/upx2`，diff 5000–10000）41 个接受、3 个切任务时的在途份额返回 `Job expired`，连续 3 次拒绝触发 failover 断开重连；`ryo.pool-pay.com:5900`（`cn/gpu`）登录与任务正常；`pool.supportxmr.com:3333`（`rx/0`，diff 75000）登录与任务正常，但 30 秒任务轮换会丢弃在途 19 秒 GPU 批次，有效速度从 benchmark 的 107 H/s 降到 34–68 H/s，10 分钟内未命中份额（约 5 分钟无份额时池关闭连接，矿工自动重连）。

#### Argon2

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `argon2/chukwa` | 531.3 | Chukwa |
| `argon2/chukwav2` | 206.5 | Chukwa v2 |
| `argon2/wrkz` | 731.6 | WrkzCoin |

用 `-tags cuda` 构建后，三个 Argon2 算法走 NVIDIA GPU（`-gpu=false` 关闭）。每个哈希在显存中保留自己的 Argon2 内存块（`argon2/chukwa` 与 `argon2/chukwav2` 为 256 KiB，`argon2/wrkz` 为 1 MiB）；批大小按空闲显存选择（1 MiB 变体取 4096，256 KiB 变体取 8192，8 GB 显卡上最多约 4 GiB）。内核直接移植 x/crypto/argon2 的 Argon2id 路径（p = 1、版本 0x13），包含 H0 的 BLAKE2b、初始块生成与最终密钥提取，与 CPU 结果逐位一致。GTX 1070（2026-12-27）实测 `argon2/chukwa` 4605.38 H/s（CPU 的 8.7 倍）、`argon2/chukwav2` 1633.27 H/s（7.9 倍）、`argon2/wrkz` 6961.19 H/s（9.5 倍）。

#### AstroBWT

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `astrobwt` | 72.3 | DERO |

用 `-tags cuda` 构建后，`astrobwt` 走 NVIDIA GPU（`-gpu=false` 关闭）。每个哈希由一个 256 线程的 block 处理（`__launch_bounds__(256, 2)`）：Salsa20 生成在 block 内并行，排序改为两遍 10 位桶排序加每 warp 低 10 位分组和插入排序，SHA3-256 由 block 主线程用标量寄存器 Keccak 完成。结果与 CPU 向量逐位一致；每个哈希约占 10.3 MiB 工作区，8 GB 显卡上批大小最多 512。GTX 1070（GPU 空闲，2026-12-28）实测 250.4 H/s，对比 CPU 单线程 72.3 H/s（3.46 倍，从此前的 24.15 H/s 提升）。

#### GhostRider

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `gr` | 36.4 | Raptoreum；可用矿池 pool.us.woolypooly.com:3110；CUDA 后端批 1024 实测 1042.04 H/s（28.6 倍） |

#### VerusHash

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `verushash` | 6011.4 | Verus（VRSC）；支持 V2_2 与 V2_3；可用矿池 pool.verus.io:9999（2026-12-28 实测 2/2 份额接受）；CUDA 后端实测 665353 H/s（110.7 倍） |

#### yespower

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `yespower` | 39.4 | 已确认有可用矿池 |
| `yespower-sugar` | 42.2 | Sugarchain |
| `yespower-tide` | 158.6 | 无可用矿池 |
| `yespower-r16` | 41.4 | 无可用矿池 |
| `yespower-cryply` | 60.0 | 无可用矿池 |
| `yespower-jagar` | 40.0 | 无可用矿池 |
| `yespower-wavi` | 30.9 | 无可用矿池 |
| `yespower-bsty` | 229.6 | 无可用矿池 |

#### yescrypt

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `yescrypt` | 204.4 | Bitcoin Stratum，难度按 65536 倍换算 |
| `yescryptr8` | 222.9 | Bitcoin Stratum，难度按 65536 倍换算 |
| `yescryptr16` | 49.2 | Fennec；已实测提交成功 |
| `yescryptr32` | 26.4 | Bitcoin Stratum，难度按 65536 倍换算 |

#### KawPow

| 算法 | H/s | 说明 |
| --- | ---: | --- |
| `kawpow/rvn` | 48.4 | Ravencoin；CPU 回退路径，属于 GPU 算法 |

用 `-tags cuda` 构建时，`kawpow/rvn` 与全部 CryptoNight 变体（经典、`cn/gpu`、`cn/ccx`、`cn/upx2`、`cn/gr-*`）改为在 NVIDIA GPU 上计算（GTX 1070 在 epoch 0 下 KawPow 桌面有占用时约 0.83 MH/s、空闲时约 1.24 MH/s，约为 CPU 回退路径的 25500 倍；CryptoNight 数值见 CryptoNight 各节）；要求见 Ravencoin 一节。同一构建也会在 GPU 上运行 Argon2、AstroBWT、VerusHash、GhostRider、RandomX 与全部 yespower/yescrypt 变体。2026-12-28 在 GTX 1070（内嵌 compute_61 PTX，GPU 加速约 2.0 GHz，GPU 空闲）上的全量 benchmark 中：`verushash` 665353 H/s（110.7 倍 CPU）、`astrobwt` 250.4 H/s（3.46 倍 CPU）、`gr` 1042.04 H/s（28.6 倍）、`argon2/*` 7.9–9.5 倍、`yespower-tide` 894.4 H/s、`yescryptr8` 615.7 H/s、`yescrypt` 612.3 H/s、`yespower-bsty` 618.6 H/s、`yespower` 214.8 H/s、`yescryptr16` 175.7 H/s、`yespower-wavi` 131.5 H/s、`yespower-jagar` 118.0 H/s；12 个 yespower/yescrypt 变体相对上一版 README 的迭代 6 CPU 基线达到 8.1–13.2 倍，相对上表当前 CPU 数值为 2.7–5.6 倍（低批大小的 r=16/r=32 与 version 0.5 变体提升最大）；五个 RandomX 变体达到 170–1218 H/s（CPU 的 0.88–1.50 倍）。单哈希延迟较高，因为每个线程都在显存中访问自己的 S 盒与 V 数组（GhostRider 单哈希约 0.67 秒），GPU 路径依赖批并行。GhostRider 的 NVRTC 首次编译约 39 秒（3.5 MiB PTX），内嵌 PTX 回退加载约 1 秒。

`verushash` 在把 Haraka 的 AES 轮换成 T 表之后从约 2730 H/s 提升到 6000 H/s 以上，并已支持 V2_3 与 PBaaS 矿池 solution 格式。CPU 侧 yescrypt/yespower 0.5 的 `pwxform` 热点在 amd64 上用 AVX2 汇编实现（运行时检测，纯 Go 回退），yescryptr16 提升到约 49 H/s（20.3 ms/hash）；yespower 1.0 与非 amd64 构建仍走标量路径。

### CUDA GPU 全算法实测（GTX 1070）

2026-12-28 用 `-tags cuda` 构建执行 `-type benchmark`（逐算法运行，内嵌 compute_61 PTX，GPU 处于 P0 加速状态、约 2.0 GHz，GPU 空闲，批大小按空闲显存选择），机器与上面 CPU 表相同（i7-6700K 单线程）。CPU 列重复上面各表的单线程数值（yespower/yescrypt 行是在同一台空闲机器上、AVX2 pwxform 改动后重新测得的），最后一列为 GPU 吞吐除以 CPU 吞吐（小于 1x 表示 GPU 更慢）。跨次运行波动约 ±30%。

| 算法 | CPU H/s | GPU H/s | GPU/CPU |
| --- | ---: | ---: | ---: |
| `rx/0` | 171.7 | 172.0 | 1.00x |
| `rx/wow` | 178.2 | 267.1 | 1.50x |
| `rx/arq` | 1131.7 | 1217.6 | 1.08x |
| `rx/sfx` | 193.9 | 170.1 | 0.88x |
| `rx/keva` | 221.6 | 262.8 | 1.19x |
| `cn/0` | 15.8 | 576.2 | 36.5x |
| `cn/1` | 15.9 | 576.0 | 36.2x |
| `cn/2` | 15.0 | 304.8 | 20.3x |
| `cn/r` | 2.9 | 199.8 | 68.9x |
| `cn/fast` | 30.9 | 1036.6 | 33.5x |
| `cn/half` | 27.6 | 571.3 | 20.7x |
| `cn/xao` | 9.1 | 304.6 | 33.5x |
| `cn/rto` | 16.6 | 575.6 | 34.7x |
| `cn/rwz` | 21.6 | 396.1 | 18.3x |
| `cn/zls` | 20.5 | 396.3 | 19.3x |
| `cn/double` | 7.6 | 156.2 | 20.6x |
| `cn-lite/0` | 47.5 | 1174.6 | 24.7x |
| `cn-lite/1` | 47.8 | 1175.4 | 24.6x |
| `cn-heavy/0` | 9.5 | 523.2 | 55.1x |
| `cn-heavy/tube` | 9.4 | 522.4 | 55.6x |
| `cn-heavy/xhv` | 10.2 | 523.1 | 51.3x |
| `cn-pico` | 222.9 | 3305.0 | 14.8x |
| `cn-pico/tlo` | 214.5 | 3300.0 | 15.4x |
| `cn/ccx` | 13.1 | 1007.2 | 76.9x |
| `cn/gpu` | 0.25 | 400.1 | 1600x |
| `cn/upx2` | 321.7 | 11884.4 | 36.9x |
| `cn/gr-dark` | 67.2 | 2318.7 | 34.5x |
| `cn/gr-dark-lite` | 73.0 | 2343.0 | 32.1x |
| `cn/gr-fast` | 16.9 | 1038.7 | 61.5x |
| `cn/gr-lite` | 28.0 | 1171.4 | 41.8x |
| `cn/gr-turtle` | 157.2 | 4616.1 | 29.4x |
| `cn/gr-turtle-lite` | 163.6 | 4640.4 | 28.4x |
| `argon2/chukwa` | 531.3 | 4605.38 | 8.7x |
| `argon2/chukwav2` | 206.5 | 1633.27 | 7.9x |
| `argon2/wrkz` | 731.6 | 6961.19 | 9.5x |
| `astrobwt` | 72.3 | 250.42 | 3.46x |
| `gr` | 36.4 | 1042.04 | 28.6x |
| `verushash` | 6011.4 | 665353.0 | 110.7x |
| `yescrypt` | 204.4 | 612.28 | 3.0x |
| `yescryptr8` | 222.9 | 615.65 | 2.8x |
| `yescryptr16` | 49.2 | 175.66 | 3.6x |
| `yescryptr32` | 26.4 | 130.91 | 5.0x |
| `yespower` | 39.4 | 214.80 | 5.5x |
| `yespower-sugar` | 42.2 | 215.42 | 5.1x |
| `yespower-tide` | 158.6 | 894.43 | 5.6x |
| `yespower-r16` | 41.4 | 215.66 | 5.2x |
| `yespower-cryply` | 60.0 | 176.40 | 2.9x |
| `yespower-jagar` | 40.0 | 118.02 | 3.0x |
| `yespower-wavi` | 30.9 | 131.51 | 4.3x |
| `yespower-bsty` | 229.6 | 618.63 | 2.7x |
| `kawpow/rvn` | 48.4 | 1235613.67 | 25529x |

## 参考

- https://github.com/sammy007/monero-stratum
- https://github.com/decred/gominer
- https://github.com/xmrig/xmrig
- https://github.com/gurupras/go-cryptonight-miner
- https://github.com/gurupras/go-stratum-client
- https://git.dero.io/DERO_Foundation/RandomX
- https://haven.herominers.com/#how-to-mine-haven-xhv
- https://github.com/tevador/RandomX
- https://medium.com/novamining/in-depth-analysis-on-stratum-protocol-and-its-known-vulnerabilities-3ef139495608
- https://zhuanlan.zhihu.com/p/34441197
- https://github.com/Equim-chan/cryptonight
- https://www.cs.cmu.edu/~dga/crypto/xmr/cryptonight.png
