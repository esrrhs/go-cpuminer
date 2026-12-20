# go-cpuminer

> **Disclaimer.** This project is intended only for educational research, CPU benchmarking, and authorized self-owned hardware testing. Do not deploy it on systems you do not own or lack explicit authorization to operate, or use it in violation of local laws or regulations. The authors accept no liability for misuse.

[<img src="https://img.shields.io/github/license/esrrhs/go-cpuminer">](https://github.com/esrrhs/go-cpuminer)
[<img src="https://img.shields.io/github/languages/top/esrrhs/go-cpuminer">](https://github.com/esrrhs/go-cpuminer)
[<img src="https://img.shields.io/github/v/release/esrrhs/go-cpuminer">](https://github.com/esrrhs/go-cpuminer/releases)
[<img src="https://img.shields.io/github/downloads/esrrhs/go-cpuminer/total">](https://github.com/esrrhs/go-cpuminer/releases)
[<img src="https://img.shields.io/docker/pulls/esrrhs/go-cpuminer">](https://hub.docker.com/repository/docker/esrrhs/go-cpuminer)
[<img src="https://img.shields.io/github/actions/workflow/status/esrrhs/go-cpuminer/go.yml?branch=master">](https://github.com/esrrhs/go-cpuminer/actions)

English | [中文](./README_CN.md)

CPU miner written in pure Go.

## Features

- Pure Go, builds on any platform Go supports
- Algorithms: `rx/0` (RandomX), `rx/wow` (RandomWOW), `rx/arq` (RandomARQ), `rx/sfx` (RandomSFX), `rx/keva` (RandomKEVA), `cn/0`, `cn/1`, `cn/2`, `cn/r`, `cn/fast`, `cn/half`, `cn/xao`, `cn/rto`, `cn/rwz`, `cn/zls`, `cn/double`, `cn-lite/0`, `cn-lite/1`, `cn-heavy/0`, `cn-heavy/tube`, `cn-heavy/xhv`, `cn-pico`, `cn-pico/tlo`, `cn/ccx`, `cn/gpu`, `cn/upx2`, `argon2/chukwa`, `argon2/chukwav2`, `argon2/wrkz`, `astrobwt`, `yespower`, `yespower-cryply`, `yespower-jagar`, `yespower-wavi`, `yespower-bsty`, `yespower-sugar`, `yespower-tide`, `yespower-r16`, `yescrypt`, `yescryptr8`, `yescryptr16`, `yescryptr32`, `gr`, `kawpow/rvn`, `verushash`
- Kryptokrona uses CryptoNight Lite v1, so mine it with `-algo cn-lite/1`
- Stratum 2.0 over plain TCP or TLS; Bitcoin Stratum (`-protocol bitcoin`) implements `mining.subscribe`/`authorize`/`notify`/`submit` for `gr`, `kawpow/rvn`, `verushash`, the yescrypt variants and the yespower family; Verus pools (`-protocol verus`) use the same calls with the extra sapling root and solution header fields
- RandomX uses a 256 MiB cache and a ~2 GiB dataset by default; `-rx-light` skips the dataset at a large speed cost
- Jobs for unimplemented algorithms are rejected instead of hashed with the wrong function

## Build

```
go build
```

Cross-compile all platforms and zip artifacts:

```
./pack.sh
```

## Usage

| Flag | Default | Description |
| --- | --- | --- |
| `-v`, `-version` | | print version, git commit, branch, and build time |
| `-type` | `miner` | `miner` / `benchmark` / `test` |
| `-algo` | `rx/0` | algorithm name |
| `-server` | `pool.supportxmr.com:3333` | pool address |
| `-user` | | wallet / username; required in miner mode |
| `-pass` | `x` | password |
| `-thread` | `1` | worker threads |
| `-protocol` | `auto` | pool protocol: `auto`/`cryptonote`/`bitcoin`/`verus` |
| `-tls` | `false` | connect with TLS; `stratum+ssl://` also enables TLS |
| `-tls-skip-verify` | `false` | skip TLS certificate verification; needed for self-signed pools such as HashVault `:443` |
| `-rx-light` | `false` | RandomX light mode: no dataset, much slower |
| `-nolog` | `0` | `>0` disables log file |
| `-noprint` | `0` | `>0` disables stdout |
| `-loglevel` | `info` | log level |
| `-profile` | `0` | pprof HTTP port |
| `-cpuprofile` | | CPU profile file |
| `-memprofile` | | heap profile file |

### Monero (RandomX)

```
./go-cpuminer -server pool.supportxmr.com:3333 -user <your-monero-wallet> -pass x -algo rx/0
```

The first job builds the RandomX dataset, which takes a while and uses about 2 GiB of memory. If the dataset cannot be allocated the miner falls back to light mode and says so in the log. To force light mode:

```
./go-cpuminer -server pool.supportxmr.com:3333 -user <your-monero-wallet> -pass x -algo rx/0 -rx-light
```

HashVault on `:443` uses a self-signed certificate:

```
./go-cpuminer -server pool.hashvault.pro:443 -user <your-monero-wallet> -pass x -algo rx/0 -tls -tls-skip-verify
```

### CryptoNight (Haven)

```
./go-cpuminer -server blo.pool-pay.com:3393 -user <your-haven-wallet> -pass x -algo cn-heavy/xhv
```

### Ravencoin (KawPow)

```
./go-cpuminer -server rvn.2miners.com:6060 -user <your-ravencoin-wallet> -pass x -algo kawpow/rvn -protocol bitcoin
```

KawPow exists here to validate the algorithm, not to mine on a CPU: one thread produces roughly 70 H/s, against GPU rigs several orders of magnitude faster. A KawPow pool job carries a 32-byte header hash and a block height, so the miner hashes `header_hash || nonce` (8-byte nonce) and submits `[user, job_id, nonce, mix_hash]`. Only the top 64 bits of the hash are compared against the share target.

### Fennec (yescryptr16)

```
./go-cpuminer -server fnnc.pool-pay.com:4100 -user <your-fennec-wallet> -pass x -algo yescryptr16 -protocol bitcoin
```

The yescrypt algorithms (`yescrypt`, `yescryptr8`, `yescryptr16`, `yescryptr32`) and the yespower family run on Bitcoin Stratum. Their pools send a share difficulty 65536 times the Bitcoin value, so the miner divides `mining.set_difficulty` by 65536 before building the target; without that every share is rejected. The pure Go hash is around 18 H/s per thread for yescryptr16, far behind the SIMD miners, so use it where correctness matters more than hashrate.

### Verus (VerusHash 2.2)

```
./go-cpuminer -server <verus-pool>:<port> -user <your-verus-wallet> -pass x -algo verushash -protocol verus
```

Verus pools speak Stratum, but their jobs are not Bitcoin jobs. The pool builds the coinbase and the merkle tree itself, so `mining.notify` sends no coinb1/coinb2 and no merkle branches; it sends the finished header fields instead, and `mining.subscribe` answers with just `[null, extranonce1]`. Verified against `pool.verus.io:9999`:

```
mining.notify: [job_id, version, prevhash, merkleroot, saplingroot, ntime, bits, clean, extra]
mining.set_target: 32-byte big-endian share target (no mining.set_difficulty)
mining.submit: [user, job_id, ntime, extranonce2, extra]
```

The hashed header is 140 bytes plus the pool's trailing payload:

```
version(4) prevhash(32) merkle(32) sapling(32) ntime(4) bits(4) nonce(32) extra
```

All hashes and the numeric fields already arrive in header byte order, and the 32-byte nonce is `extranonce1` (4 bytes, from subscribe) followed by `extranonce2` (28 bytes, swept by the miner), so the job's counter sits at offset 112 and a job covers 2^32 hashes. Shares are compared against the target as a little-endian 256-bit number, which is why the miner only weighs the top 64 bits of the digest. Unlike CryptoNote pools there is no blob with a variable nonce offset, and unlike plain Bitcoin Stratum the difficulty factor is 1. `-type benchmark -algo verushash` reports roughly 2300 H/s per thread here, so this is a correctness-first implementation rather than a competitive one.

Caveat: the daemon serialises `nSolution` with a compact-size length prefix before hashing, while the pool software the live pool is based on hashes header and payload back to back. This miner follows the pool, since the pool is what accepts or rejects shares; mining directly against a Verus daemon would need the prefixed form.

### Benchmark / test

```
./go-cpuminer -type benchmark -algo rx/0
./go-cpuminer -type benchmark -algo cn-heavy/xhv
./go-cpuminer -type benchmark -algo all
./go-cpuminer -type test -algo rx/0
```

### Docker

```
docker run --name go-cpuminer -d --restart=always esrrhs/go-cpuminer ./go-cpuminer -server pool.supportxmr.com:3333 -user <your-monero-wallet> -pass x -algo rx/0
```

## Performance

Single-thread hashrate vs [xmrig](https://github.com/xmrig/xmrig) 6.26.0 on Windows amd64, Intel Core i7-6700K @ 4.00GHz. Both miners used 1 thread; xmrig was run with `--no-huge-pages`. Reproduce the go-cpuminer column with `./go-cpuminer -type benchmark -algo all`. RandomX is not in this table; measure it with `-type benchmark -algo rx/0`.

| Algorithm | xmrig (H/s) | go-cpuminer (H/s) | go / xmrig |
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

go-cpuminer is generally slower than xmrig because it is pure Go rather than hand-tuned assembly. The largest gap is `cn/r`.

### Every algorithm, single thread

Measured on 2026-12-20 on the same i7-6700K, one process per algorithm, one warm-up hash outside the timer, then the mean of the last three 8-second samples. Reproduce a row with `-type benchmark -algo <name>`. Run-to-run spread on this machine is about ±30% (frequency scaling and background load), so treat these as orders of magnitude, not precise numbers.

| Algorithm | H/s | Algorithm | H/s |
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

`verushash` went from about 2730 H/s to over 6000 H/s once Haraka's AES round used T-tables. The memory-hard yescrypt/yespower variants are limited by scalar throughput: `pwxform` accounts for more than 70% of their time, so closing that gap needs SIMD.

## References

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
