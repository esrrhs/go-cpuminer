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
- Optional CUDA backend for `kawpow/rvn`, every CryptoNight algorithm (`cn/gpu`, `cn/ccx`, `cn/upx2`, the 18 classic variants and the six `cn/gr-*` rounds), the three Argon2 algorithms, `astrobwt`, `verushash`, all yespower variants, the four yescrypt variants, GhostRider (`gr`, with its 15 core hashes and six CN rounds) and the five RandomX variants (`rx/0`, `rx/wow`, `rx/arq`, `rx/sfx`, `rx/keva` in full-memory mode) behind the `cuda` build tag (cgo + NVIDIA driver; kernels are compiled at runtime with NVRTC, with embedded compute_61 PTX as fallback); the default build stays pure Go. RandomX light mode (`-rx-light`) stays on the CPU
- Jobs for unimplemented algorithms are rejected instead of hashed with the wrong function

## Build

```
go build
```

Optional CUDA build (KawPow, CryptoNight, Argon2, AstroBWT, VerusHash, yespower/yescrypt, GhostRider and RandomX):

```
go build -tags cuda
```

The CUDA build needs cgo and a C compiler at build time. At runtime it loads `nvcuda.dll` / `libcuda.so.1` dynamically and only needs the NVIDIA driver; if an NVRTC library is present (`CPUMINER_NVRTC` or a CUDA Toolkit install) the kernels are compiled for the current GPU at startup, otherwise it falls back to the embedded compute_61 PTX. `CPUMINER_CUDA_NO_NVRTC=1` forces the embedded PTX. KawPow runs in batches of 8192 nonces; CryptoNight keeps one scratchpad per hash in VRAM (sized by the variant: 128 KiB to 4 MiB) and chooses a batch size from free VRAM (with a 1 GiB margin), the resident thread limit and SM balance, so an 8 GB GTX 1070 runs 2880 hashes per launch for 2 MiB variants, 3840 for 1 MiB and smaller scratchpads, and 1536 for 4 MiB `cn-heavy/*`. Argon2 keeps its 256 KiB or 1 MiB memory blocks per hash in the same shared scratchpad and picks a batch of up to 8192 hashes from free VRAM. AstroBWT needs about 10.3 MiB of workspace per hash (two stages of Salsa20 bytes plus two index arrays), so its batch is at most 512 hashes (about 5.1 GiB) on an 8 GB card and shrinks with free VRAM. VerusHash keeps a 9472-byte key workspace per hash (the 8832-byte CLHash key plus 640 bytes of keyed round constants) and batches up to 4096 hashes (about 37 MiB) on an 8 GB card; it uses software AES T-tables and CLMUL on GPUs without hardware AES. yespower/yescrypt keep the S-box slices (8 KiB for yespower 0.5, 96 KiB for yespower 1.0), the b/x blocks and the N*r*128-byte V array per hash (2 MiB to 16 MiB), so their batch size is computed from free VRAM with a 1 GiB margin and capped at 4096 (on an 8 GB card about 3079 for r=8/N=2048, 770 for r=32/N=2048, 772 for r=16/N=4096 and 386 for N=4096/r=32; 32-thread blocks, 16-thread blocks below 480 hashes). The kernel keeps pwxform scalars in registers, uses uint4 S-box/b/x accesses, a rolling SHA-256 schedule and fast PBKDF2 paths. GhostRider keeps a 64-byte ring per round and per hash (18 rounds) and uses the largest GhostRider CN scratchpad (2 MiB) per hash for its three CN rounds, batching up to 1024 hashes (about 2 GiB). RandomX runs in full-memory mode only: the ~2 GiB dataset is pinned in VRAM and replaced when the seed or variant changes, and each hash needs a scratchpad slot (L3 plus the 4 KiB compiled program and 2.2 KiB entropy buffers, about L3 + 6.1 KiB). Each thread keeps its 256-byte register file in shared memory (32-thread blocks, 264-byte stride, 8448 bytes of dynamic shared memory); compiled programs are stored transposed across the batch so threads at the same pc fetch contiguous instructions, the interpreter hoists the single scratchpad load per VM instruction and prefetches the next instruction, and the batch is rounded down to a multiple of 32 that fits next to the dataset with a 480 MiB margin and within the kernel's resident thread capacity (11 blocks per SM, 5280 threads, on a GTX 1070), so an 8 GB card gets 5280 for `rx/arq`, 4608 for `rx/wow`/`rx/keva` and 2304 for `rx/0`/`rx/sfx`; light mode (`-rx-light`) and VM configurations other than the fixed ones compiled into the kernel stay on the CPU. All of them fall back to the CPU if VRAM is insufficient. The default build and the release matrix stay pure Go and do not enable CUDA.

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
| `-server` | `pool.supportxmr.com:3333` | pool address; a comma separated list or a repeated flag enables failover |
| `-user` | | wallet / username; required in miner mode |
| `-pass` | `x` | password |
| `-thread` | `1` | worker threads |
| `-protocol` | `auto` | pool protocol: `auto`/`cryptonote`/`bitcoin`/`verus`/`solo` |
| `-tls` | `false` | connect with TLS; `stratum+ssl://` also enables TLS |
| `-tls-skip-verify` | `false` | skip TLS certificate verification; needed for self-signed pools such as HashVault `:443` |
| `-rx-light` | `false` | RandomX light mode: no dataset, much slower |
| `-gpu` | `false` (`true` in a `cuda` build) | enable CUDA GPU hashing for supported algorithms |
| `-gpu-device` | `0` | CUDA device index |
| `-nolog` | `0` | `>0` disables log file |
| `-noprint` | `0` | `>0` disables stdout |
| `-loglevel` | `info` | log level |
| `-profile` | `0` | pprof HTTP port |
| `-cpuprofile` | | CPU profile file |
| `-memprofile` | | heap profile file |
| `-config` | | JSON config file; command line flags take precedence over it |

### Config file

`-config` reads a JSON file and applies only the keys it contains:

```
{"algo": "rx/0", "user": "<your-monero-wallet>", "server": ["pool-a:3333", "pool-b:3333"], "thread": 4, "protocol": "auto"}
```

Only the keys present in the file are applied, and a flag given on the command line always wins over the file. `server` accepts a single string or an array of strings. Unknown keys are rejected, and YAML is not supported.

### Failover and reconnects

`-server` takes one pool, a comma separated list, or the flag repeated. The miner keeps one connection at a time and tries the list in order:

```
./go-cpuminer -server pool-a:3333,pool-b:3333 -user <your-monero-wallet> -pass x -algo rx/0
```

A pool is abandoned after three consecutive failures, where a failure is a failed dial/login or a rejected share; an accepted share resets the streak, so a pool that rejects everything is dropped even though the socket stays open. Retries back off exponentially from 1s to 60s, and the delay drops back to 1s once a connection has stayed up for 30s, so a pool restart does not leave the miner waiting a minute. The log says which case happened: `pool closed the connection` means the remote end hung up, `network error: ...` means the dial or the socket failed.

A pool that keeps the socket open but sends no job or target update for 120 seconds is dropped by a watchdog and redialled through the same loop, so the workers do not keep hashing a stale job when a pool hangs. Three such drops in a row count as failures and move on to the next server.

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

KawPow exists here to validate the algorithm on a CPU: one thread produces roughly 70 H/s, against GPU rigs several orders of magnitude faster. A KawPow pool job carries a 32-byte header hash and a block height, so the miner hashes `header_hash || nonce` (8-byte nonce) and submits `[user, job_id, nonce, mix_hash]`. Only the top 64 bits of the hash are compared against the share target.

With `-tags cuda`, `kawpow/rvn` runs on an NVIDIA GPU by default (`-gpu=false` disables it, `-gpu-device` picks the card). The GPU builds the epoch DAG in VRAM: current mainnet epochs need about 6 GiB, and if the GPU cannot fit the DAG (or no CUDA device is available) the miner logs the reason once and keeps hashing on the CPU. Measured on a GTX 1070 (8 GB, compute 6.1, epoch 0, batch of 8192 nonces): about 0.83 MH/s under desktop load and about 1.25 MH/s on an idle GPU. Workers share one GPU and batches run one at a time, so `-thread 1` is usually fastest. Every other algorithm in this repository also has a CUDA path in a `cuda` build (see Build above for batch and VRAM limits); RandomX light mode stays on the CPU.

### Fennec (yescryptr16)

```
./go-cpuminer -server fnnc.pool-pay.com:4100 -user <your-fennec-wallet> -pass x -algo yescryptr16 -protocol bitcoin
```

The yescrypt algorithms (`yescrypt`, `yescryptr8`, `yescryptr16`, `yescryptr32`) and the yespower family run on Bitcoin Stratum. Their pools send a share difficulty 65536 times the Bitcoin value, so the miner divides `mining.set_difficulty` by 65536 before building the target; without that every share is rejected. On amd64 the pure Go build now runs yescrypt 0.5 `pwxform` in an AVX2 assembly kernel (`internal/yespoweravx`, runtime CPUID/XGETBV detection, scalar fallback when AVX2 is unavailable or on other architectures/platforms), lifting yescryptr16 to about 49 H/s per thread (20.3 ms per hash) and the other yescrypt/yespower 0.5 variants by roughly 1.8-2x; the yespower 1.0 variants keep the scalar path. It is still far behind dedicated SIMD miners, so use it where correctness matters more than hashrate.

### Verus (VerusHash 2.2 / 2.3)

```
./go-cpuminer -server <verus-pool>:<port> -user <your-verus-wallet> -pass x -algo verushash -protocol verus
```

Verus pools speak Stratum, but their jobs are not Bitcoin jobs. The pool builds the coinbase and the merkle tree itself, so `mining.notify` sends no coinb1/coinb2 and no merkle branches; it sends the finished header fields instead, and `mining.subscribe` answers with just `[null, extranonce1]`. Verified against `pool.verus.io:9999`:

```
mining.notify: [job_id, version, prevhash, merkleroot, saplingroot, ntime, bits, clean, extra]
mining.set_target: 32-byte big-endian share target (no mining.set_difficulty)
mining.submit: [user, job_id, ntime, extranonce2, solution]
```

The hashed blob is the full serialized header plus solution:

```
version(4) prevhash(32) merkle(32) sapling(32) ntime(4) bits(4) nonce(32) fd4005 solution(1344)
```

For the current V2_3 PBaaS jobs (`mining.notify` `extra` is the daemon's 1344-byte solution with trailing zeroes trimmed; observed 281 bytes on `pool.verus.io:9999`), the miner pads `extra` back to 1344 bytes, writes the pool `extranonce1` into the reserved 15-byte tail (solution bytes 1329-1332) and sweeps a 4-byte little-endian counter at solution bytes 1333-1336, so the job counter sits at blob offset 1476 and covers 2^32 hashes. `mining.submit` sends the full `fd4005` + 1344-byte solution as 2694 hex characters; the pool reconstructs the header itself (the daemon nonce is not sent to miners) and requires `extranonce1` in the last 15 bytes. For V2_3 with PBaaS headers the daemon/pool hashes a canonical copy with non-canonical header fields (prevhash, merkle root, sapling root, bits, nonce) and the descriptor MMR roots cleared while keeping version, time, the PBaaS headers and the solution tail; `verusHash` performs that clearing automatically when the blob is a 140+3+1344 serialized block. Older V2_2 pool jobs (solution version <= 6) keep the original 140-byte header + `extra` layout with the counter at offset 112.

All hashes and the numeric fields already arrive in header byte order. Shares are compared against the target as a little-endian 256-bit number, which is why the miner only weighs the top 64 bits of the digest. `-type benchmark -algo verushash` reports about 6000 H/s per thread on the CPU; with the `cuda` build and `-gpu`, VerusHash runs on the GPU in batches (both V2_2 and V2_3) and is bit-identical to the CPU path (about 665,000 H/s on a GTX 1070 with the embedded compute_61 PTX).

Verification: mainnet block 2000000 (descriptor version 6, V2_2) and mainnet block 4382500 (descriptor version 9, V2_3 with three PBaaS headers, display hash `000000000006209d7ad26f730eb8f1bc58c3b3f7c53e04486803b71af7f668f8`, bits `0x1b23d59b`) reproduce the block hash and meet their targets in `hash/verus_realblock_test.go`. A live `-tags cuda` run against `pool.verus.io:9999` on 2026-12-28 (locally generated test address, not stored in the repository, share target `0000004000000000...`) had 2/2 shares accepted with 0 failures at about 598-619 kH/s; the pool's low-difficulty rejection for a deliberately non-matching solution reported 0.0002114350809988354 while the local digest gave 0.000211, confirming the pool and local hash agree.

### Solo mining (Monero daemon)

```
./go-cpuminer -server http://127.0.0.1:18081 -user <your-monero-wallet> -pass x -algo rx/0 -protocol solo
```

In solo mode there is no pool: `-server` is the daemon's JSON-RPC endpoint, and the miner calls `get_block_template` with the wallet from `-user`, so the coinbase pays that wallet directly. Every 30 seconds, and whenever the daemon returns a different block template, the miner refreshes the job and restarts the nonce search; a solved block is sent back with `submit_block` instead of a share. The nonce lives at offset 39 of the 76-byte hashing blob (major/minor, 5-byte timestamp varint, 32-byte prev hash, 4-byte nonce, 32-byte merkle root), the same offset the template blob uses when the found nonce is written back.

Monero mainnet difficulty is around 3x10^11, so a CPU miner will not find a block; use this against a test chain or a daemon you control. A daemon behind HTTP basic auth works by putting the credentials in `-server`, for example `http://user:pass@127.0.0.1:18081`; keep the RPC port on localhost or behind a proxy.

Solo mode also takes several daemons (`-server a,b` or the flag repeated). The first reachable node is used; a failed RPC call rotates to the next node and retries, and the node that answered stays selected.

### NiceHash

Bitcoin Stratum pools that advertise `mining.set_extranonce` (NiceHash proxies do) get a `mining.extranonce.subscribe` request during the handshake. The miner then follows `mining.set_extranonce` rotations and rebuilds the coinbase and merkle root without waiting for a new job. On the CryptoNote side the `nicehash` extension is honoured by leaving the top nonce byte untouched, so the three bytes the proxy assigned stay intact.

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

### Job size limits

A job has to fit the fixed buffers, otherwise it is dropped instead of being hashed:

- **Blob**: 76 bytes for CryptoNote/RandomX/Argon2/AstroBWT jobs (4 nonce bytes at offset 39), 80-byte Bitcoin header (nonce at 76), 40 bytes for KawPow (32-byte header hash plus 8-byte nonce at offset 32), 1487-byte Verus V2_3 blob (140-byte header + `fd4005` + 1344-byte solution, 4 nonce bytes at offset 1476 in the reserved solution tail) or the legacy 140-byte header plus `extra` with the nonce at offset 112 for V2_2 jobs. Hard cap `kMaxBlobSize = 4096` bytes; longer jobs are dropped.
- **Seed**: exactly 32 bytes for the RandomX family (`kMaxSeedSize = 32`); a RandomX job without a valid `seed_hash` is dropped.
- **Nonce**: 4 bytes everywhere except KawPow (8 bytes). A job can override the nonce offset (the WrkzCoin layout uses 73), and the NiceHash CryptoNote extension masks the sequence to 3 bytes.
- **Target**: 4-byte little-endian difficulty target, 8-byte raw target, or 32-byte target (KawPow and Verus); only the top 64 bits of the hash are compared.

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

#### RandomX

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `rx/0` | 171.7 | Monero and other CryptoNote pools; the default |
| `rx/wow` | 178.2 | Wownero; no public pool, solo |
| `rx/arq` | 1131.7 | ArQmA; no active public pool |
| `rx/sfx` | 193.9 | Safex Cash; no active public pool |
| `rx/keva` | 221.6 | Keva; no active public pool |

With `-tags cuda` all five variants also run on the GPU in full-memory mode (dataset in VRAM, bit-exact with the CPU). The kernel keeps each thread's register file in shared memory, transposes the compiled programs across the batch for coalesced instruction fetches, hoists the single possible scratchpad load per VM instruction out of the opcode switch, prefetches the next instruction, and rounds the batch down to a multiple of 32 within the 480 MiB VRAM margin and the resident capacity (5280 for `rx/arq`, 4608 for `rx/wow`/`rx/keva`, 2304 for `rx/0`/`rx/sfx` on an 8 GB card). Measured on the test GTX 1070 (embedded PTX, P0 boost about 2.0 GHz, clean GPU, 2026-12-28): `rx/arq` 1217.6 H/s, `rx/wow` 267.1 H/s, `rx/keva` 262.8 H/s, `rx/sfx` 170.1 H/s and `rx/0` 172.0 H/s, i.e. 0.88-1.50x of the single-thread CPU numbers above (about 1.6x faster than the previous kernel for `rx/0`); it remains a latency-bound single-thread-per-hash interpreter, so treat it as a companion to the CPU rather than a large speedup.

#### CryptoNight (classic)

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `cn/0` | 15.8 | no live pool |
| `cn/1` | 15.9 | no live pool |
| `cn/2` | 15.0 | no live pool |
| `cn/r` | 2.9 | no live pool |
| `cn/fast` | 30.9 | no live pool |
| `cn/half` | 27.6 | no live pool |
| `cn/xao` | 9.1 | no live pool |
| `cn/rto` | 16.6 | no live pool |
| `cn/rwz` | 21.6 | no live pool |
| `cn/zls` | 20.5 | no live pool |
| `cn/double` | 7.6 | no live pool |
| `cn-lite/0` | 47.5 | no live pool |
| `cn-lite/1` | 47.8 | Kryptokrona consensus algorithm |
| `cn-heavy/0` | 9.5 | no live pool |
| `cn-heavy/tube` | 9.4 | no live pool |
| `cn-heavy/xhv` | 10.2 | Haven; live pool at blo.pool-pay.com:3393; GPU share accepted 2026-12-27 |
| `cn-pico` | 222.9 | no live pool |
| `cn-pico/tlo` | 214.5 | no live pool |

#### CryptoNight extensions

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `cn/ccx` | 13.1 | old Conceal hash; no live pool; GPU with `-tags cuda` |
| `cn/gpu` | 0.25 | Conceal and Ryo; live pool verified 2026-12-20; GPU share accepted 2026-12-27; GPU with `-tags cuda` |
| `cn/upx2` | 321.7 | uPlexa and WrkzCoin; GPU share accepted 2026-12-27 |
| `cn/gr-dark` | 67.2 | GhostRider round only, not a pool algorithm |
| `cn/gr-dark-lite` | 73.0 | GhostRider round only, not a pool algorithm |
| `cn/gr-fast` | 16.9 | GhostRider round only, not a pool algorithm |
| `cn/gr-lite` | 28.0 | GhostRider round only, not a pool algorithm |
| `cn/gr-turtle` | 157.2 | GhostRider round only, not a pool algorithm |
| `cn/gr-turtle-lite` | 163.6 | GhostRider round only, not a pool algorithm |

With `-tags cuda`, every CryptoNight algorithm (`cn/gpu`, `cn/ccx`, `cn/upx2`, the 18 classic variants and the six `cn/gr-*` rounds) hashes on an NVIDIA GPU (`-gpu=false` disables it). Each hash keeps one scratchpad in VRAM sized by the variant (2 MiB for standard CryptoNight, 1 MiB for lite, 4 MiB for heavy, 256-512 KiB for pico and `cn/gr-*`); the batch size is chosen from free VRAM (with a 1 GiB margin), the resident thread limit and SM balance, so an 8 GB GTX 1070 runs 2880 hashes per launch for 2 MiB variants, 3840 for 1 MiB and smaller scratchpads, and 1536 for 4 MiB `cn-heavy/*`. The `cn/gpu` kernel loops over the 16 main-loop groups in a compact code path (230 registers, 9280 bytes of static shared memory, 400-byte stack), and the generic kernel is a direct port of gohome's CryptoNight implementations, covering variant 1/2 tweaks, heavy init and implode, the reversed shuffle, rto/xhv tweaks and the height-dependent `cn/r` random math program. Measured on a GTX 1070 (8 GB, compute 6.1, NVRTC, GPU boost about 2.0 GHz, 2026-12-27 targeted per-algorithm benchmark): `cn/ccx` 1007.2 H/s (CPU 13.1 H/s, 76.9x) and `cn/gpu` 400.1 H/s (CPU 0.25 H/s, 1600x); the 18 classic variants reach 14.8-69.0x the CPU (`cn/0` 576.2, `cn/r` 199.8, `cn/fast` 1036.6, `cn-lite/0` 1174.6, `cn-heavy/0` 523.2, `cn-pico` 3305 H/s), `cn/upx2` reaches 11,884 H/s (36.9x), and the six `cn/gr-*` rounds reach 1039-4640 H/s (28.4-61.5x), 1.06-2.30x faster than the previous kernel and batch selection; the full per-algorithm table is at the end of this section. If VRAM is too low or a kernel fails, the miner logs the reason once and falls back to the CPU.

Live pool check on 2026-12-27 with a `-tags cuda` build (GTX 1070, NVRTC, locally generated test addresses that are not stored in the repository): `blo.pool-pay.com:3393` (`cn-heavy/xhv`, diff 5000) 3/3 shares accepted at 486.4 H/s; `conceal.pool-pay.com:5200` (`cn/gpu`, diff 5000) 5/5 accepted at 240-288 H/s; `upx.pool-pay.com:3483` (`cn/upx2`, diff 5000-10000) 41 accepted plus 3 `Job expired` in-flight shares at job rotation, where 3 consecutive rejects made failover drop and redial the pool; `ryo.pool-pay.com:5900` (`cn/gpu`) accepted login and jobs; `pool.supportxmr.com:3333` (`rx/0`, diff 75000) accepted login and jobs, but its 30 s job rotation discards in-flight 19 s GPU batches, lowering the effective rate from the benchmarked 107 H/s to 34-68 H/s, with no share accepted in a 10-minute run (the pool closed the connection after about 5 minutes without shares and the miner reconnected automatically).

#### Argon2

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `argon2/chukwa` | 531.3 | Chukwa |
| `argon2/chukwav2` | 206.5 | Chukwa v2 |
| `argon2/wrkz` | 731.6 | WrkzCoin |

With `-tags cuda`, all three Argon2 algorithms hash on an NVIDIA GPU (`-gpu=false` disables it). Each hash keeps its Argon2 memory blocks (256 KiB for `argon2/chukwa` and `argon2/chukwav2`, 1 MiB for `argon2/wrkz`) in VRAM; the batch size is chosen from free VRAM (4096 hashes for the 1 MiB variant, 8192 for the 256 KiB variants, at most about 4 GiB on an 8 GB card). The kernel is a direct port of x/crypto/argon2's Argon2id path (p = 1, version 0x13), including BLAKE2b for H0, block generation and key extraction, and matches the CPU hashes bit for bit. Measured on a GTX 1070 (2026-12-27): `argon2/chukwa` 4605.38 H/s (8.7x CPU), `argon2/chukwav2` 1633.27 H/s (7.9x) and `argon2/wrkz` 6961.19 H/s (9.5x).

#### AstroBWT

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `astrobwt` | 72.3 | DERO |

With `-tags cuda`, `astrobwt` hashes on an NVIDIA GPU (`-gpu=false` disables it). One block of 256 threads handles one hash (`__launch_bounds__(256, 2)`): Salsa20 generation is parallel across the block, the sort is a 2-pass 10-bit bucket sort with per-warp low-10-bit grouping and insertion sort, and SHA3-256 uses a scalar-register Keccak in the block leader. The result matches the CPU vector bit for bit; each hash needs about 10.3 MiB of workspace, so the batch is at most 512 hashes on an 8 GB card. Measured on a GTX 1070 (clean GPU, 2026-12-28): 250.4 H/s against 72.3 H/s on one CPU thread (3.46x faster than CPU, up from 24.15 H/s).

#### GhostRider

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `gr` | 36.4 | Raptoreum; live pool pool.us.woolypooly.com:3110; 1042.04 H/s with the CUDA backend in batches of 1024 (28.6x) |

#### VerusHash

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `verushash` | 6011.4 | Verus (VRSC); V2_2 and V2_3; live pool pool.verus.io:9999 (2/2 shares accepted 2026-12-28); 665,353 H/s with the CUDA backend (110.7x) |

#### yespower

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `yespower` | 39.4 | live pool verified |
| `yespower-sugar` | 42.2 | Sugarchain |
| `yespower-tide` | 158.6 | no live pool |
| `yespower-r16` | 41.4 | no live pool |
| `yespower-cryply` | 60.0 | no live pool |
| `yespower-jagar` | 40.0 | no live pool |
| `yespower-wavi` | 30.9 | no live pool |
| `yespower-bsty` | 229.6 | no live pool |

#### yescrypt

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `yescrypt` | 204.4 | Bitcoin Stratum, 65536x difficulty scaling |
| `yescryptr8` | 222.9 | Bitcoin Stratum, 65536x difficulty scaling |
| `yescryptr16` | 49.2 | Fennec; live share accepted |
| `yescryptr32` | 26.4 | Bitcoin Stratum, 65536x difficulty scaling |

#### KawPow

| Algorithm | H/s | Notes |
| --- | ---: | --- |
| `kawpow/rvn` | 48.4 | Ravencoin; CPU fallback, GPU algorithm |

With `-tags cuda`, `kawpow/rvn` and all CryptoNight variants (classic, `cn/gpu`, `cn/ccx`, `cn/upx2`, `cn/gr-*`) hash on an NVIDIA GPU instead (KawPow about 0.83 MH/s under desktop load and 1.24 MH/s on an idle GPU in epoch 0 on a GTX 1070, about 25,500x the CPU fallback; CryptoNight numbers in the CryptoNight sections); see the Ravencoin section for requirements. The same build also runs Argon2, AstroBWT, VerusHash, GhostRider, RandomX and all yespower/yescrypt variants on the GPU. In the 2026-12-28 clean-GPU benchmark on a GTX 1070 (embedded compute_61 PTX, GPU boost about 2.0 GHz): `verushash` 665,353 H/s (110.7x CPU), `astrobwt` 250.4 H/s (3.46x CPU), `gr` 1042.04 H/s (28.6x), `argon2/*` 7.9-9.5x, `yespower-tide` 894.4 H/s, `yescryptr8` 615.7 H/s, `yescrypt` 612.3 H/s, `yespower-bsty` 618.6 H/s, `yespower` 214.8 H/s, `yescryptr16` 175.7 H/s, `yespower-wavi` 131.5 H/s and `yespower-jagar` 118.0 H/s; the 12 yespower/yescrypt variants reach 8.1-13.2x the iteration-6 CPU baseline in the previous README (before the stage-30 AVX2 CPU kernel and the cleaner CPU measurements) and 2.7-5.6x the current CPU table above, with the largest GPU gain on the low-batch r=16/r=32 and version-0.5 variants (yespower-tide 894 H/s, yescryptr8/bsty 616-619 H/s). The five RandomX variants now reach 170-1218 H/s (0.88-1.50x of the CPU). Single hashes are slow because each thread walks its own S-box and V array in VRAM (GhostRider single hashes take about 0.67 s), so the GPU path relies on batching. GhostRider's NVRTC compile takes about 39 s the first time (3.5 MiB PTX); the embedded PTX fallback loads in about 1 s.

`verushash` went from about 2730 H/s to over 6000 H/s once Haraka's AES round used T-tables, and now supports V2_3 and the PBaaS pool solution format. On the CPU, the yescrypt/yespower 0.5 `pwxform` hot loop is implemented in AVX2 assembly on amd64 (runtime detected, pure Go fallback), which roughly doubled yescryptr16 to about 49 H/s (20.3 ms); yespower 1.0 and non-amd64 builds remain scalar.

### CUDA GPU throughput (GTX 1070)

Measured on 2026-12-28 with a `-tags cuda` build (`-type benchmark`, per-algorithm, embedded compute_61 PTX, GPU in P0 boost around 2.0 GHz, clean GPU, batch size chosen from free VRAM) on the same machine as the CPU tables above (i7-6700K, single thread). The CPU column repeats the single-thread numbers above (the yespower/yescrypt CPU rows were re-measured on the same clean host after the AVX2 pwxform change); the last column is GPU throughput divided by CPU throughput (below 1x means the GPU is slower). Run-to-run spread is about ±30%.

| Algorithm | CPU H/s | GPU H/s | GPU/CPU |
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
