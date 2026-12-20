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
- 矿池下发尚未实现的算法时直接拒绝任务，不会用错误哈希去提交

## 编译

```
go build
```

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
| `-server` | `pool.supportxmr.com:3333` | 矿池地址 |
| `-user` | | 钱包 / 用户名；miner 模式必填 |
| `-pass` | `x` | 密码 |
| `-thread` | `1` | 工作线程数 |
| `-protocol` | `auto` | 矿池协议：`auto`/`cryptonote`/`bitcoin`/`verus` |
| `-tls` | `false` | 使用 TLS 连接；`stratum+ssl://` 也会启用 TLS |
| `-tls-skip-verify` | `false` | 跳过 TLS 证书校验；HashVault `:443` 这类自签证书矿池需要打开 |
| `-rx-light` | `false` | RandomX light 模式：不建 dataset，速度明显变慢 |
| `-nolog` | `0` | `>0` 时不写日志文件 |
| `-noprint` | `0` | `>0` 时不输出到 stdout |
| `-loglevel` | `info` | 日志级别 |
| `-profile` | `0` | pprof HTTP 端口 |
| `-cpuprofile` | | CPU profile 文件 |
| `-memprofile` | | 内存 profile 文件 |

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

KawPow 在这里的作用是验证算法，不是用 CPU 挖矿：单线程大约 70 H/s，与 GPU 矿机差几个数量级。KawPow 任务带 32 字节 header hash 和区块高度，矿工对 `header_hash || nonce`（8 字节 nonce）做哈希，提交字段是 `[user, job_id, nonce, mix_hash]`；难度只比较哈希高 64 位。

### Fennec（yescryptr16）

```
./go-cpuminer -server fnnc.pool-pay.com:4100 -user <你的 Fennec 钱包地址> -pass x -algo yescryptr16 -protocol bitcoin
```

yescrypt 系列（`yescrypt`、`yescryptr8`、`yescryptr16`、`yescryptr32`）与 yespower 系列都走 Bitcoin Stratum。这类矿池下发的分片难度是比特币标准的 65536 倍，所以程序会先把 `mining.set_difficulty` 除以 65536 再算 target；不做这一步，提交的 share 会全部被拒。纯 Go 的 yescryptr16 单线程约 18 H/s，远低于 SIMD 矿工，适用场景是验证正确性而不是追求算力。

### Verus（VerusHash 2.2）

```
./go-cpuminer -server <verus 矿池地址> -user <你的 Verus 钱包地址> -pass x -algo verushash -protocol verus
```

Verus 矿池也用 Stratum，但任务不是比特币任务：coinbase 与 merkle 树由矿池自己组装，所以 `mining.notify` 不再给 coinb1/coinb2 与 merkle 分支，而是直接给头部字段；`mining.subscribe` 只回 `[null, extranonce1]`。以下字段在 `pool.verus.io:9999` 上实测确认：

```
mining.notify: [job_id, version, prevhash, merkleroot, saplingroot, ntime, bits, clean, extra]
mining.set_target: 32 字节大端份额 target（没有 mining.set_difficulty）
mining.submit: [user, job_id, ntime, extranonce2, extra]
```

参与哈希的内容是 140 字节头部加上矿池给的尾部数据：

```
version(4) prevhash(32) merkle(32) sapling(32) ntime(4) bits(4) nonce(32) extra
```

所有哈希和数值字段都已按头部字节序给出，32 字节 nonce 由 subscribe 返回的 extranonce1（4 字节）与矿工自己的 extranonce2（28 字节）拼成，所以任务的计数器从偏移 112 开始，一个任务覆盖 2^32 个哈希。份额比较按小端 256 位整数，因此实现里只比较摘要的高 64 位。与 CryptoNote 池相比没有可变 nonce 偏移的 blob，与普通 Bitcoin Stratum 相比难度系数是 1。`-type benchmark -algo verushash` 在本机单线程约 2300 H/s，所以这是以正确性为先的实现，不追求速度。

注意：节点在哈希前会把 nSolution 按 compact-size 前缀序列化，而该矿池所用的池端软件是直接把头部与尾部拼接后哈希。本实现跟随矿池，因为接受或拒绝份额的是矿池；如果要直接对接 Verus 节点自带的 getblocktemplate，则需要带前缀的形式。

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

| 算法 | H/s | 算法 | H/s |
| --- | ---: | --- | ---: |
| `rx/0` | 171.7 | `cn-pico` | 222.9 |
| `rx/wow` | 178.2 | `cn-pico/tlo` | 214.5 |
| `rx/arq` | 1131.7 | `cn/ccx` | 13.1 |
| `rx/sfx` | 193.9 | `cn/gpu` | 0.25 |
| `rx/keva` | 221.6 | `cn/upx2` | 321.7 |
| `argon2/chukwa` | 531.3 | `cn/gr-dark` | 67.2 |
| `argon2/chukwav2` | 206.5 | `cn/gr-dark-lite` | 73.0 |
| `argon2/wrkz` | 731.6 | `cn/gr-fast` | 16.9 |
| `astrobwt` | 72.3 | `cn/gr-lite` | 28.0 |
| `gr` | 36.4 | `cn/gr-turtle` | 157.2 |
| `kawpow/rvn` | 48.4 | `cn/gr-turtle-lite` | 163.6 |
| `verushash` | 6011.4 | `yespower` | 24.9 |
| `cn/0` | 15.8 | `yespower-cryply` | 19.6 |
| `cn/1` | 15.9 | `yespower-jagar` | 11.9 |
| `cn/2` | 15.0 | `yespower-wavi` | 10.3 |
| `cn/r` | 2.9 | `yespower-bsty` | 75.0 |
| `cn/fast` | 30.9 | `yespower-sugar` | 26.0 |
| `cn/half` | 27.6 | `yespower-tide` | 91.4 |
| `cn/xao` | 9.1 | `yespower-r16` | 24.0 |
| `cn/rto` | 16.6 | `yescrypt` | 65.6 |
| `cn/rwz` | 21.6 | `yescryptr8` | 76.3 |
| `cn/zls` | 20.5 | `yescryptr16` | 17.6 |
| `cn/double` | 7.6 | `yescryptr32` | 9.9 |
| `cn-lite/0` | 47.5 | | |
| `cn-lite/1` | 47.8 | | |
| `cn-heavy/0` | 9.5 | | |
| `cn-heavy/tube` | 9.4 | | |
| `cn-heavy/xhv` | 10.2 | | |

`verushash` 在把 Haraka 的 AES 轮换成 T 表之后从约 2730 H/s 提升到 6000 H/s 以上；`yescryptr16` 这一类内存困难的算法受标量吞吐限制，`pwxform` 占了七成以上时间，再往上需要 SIMD。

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
