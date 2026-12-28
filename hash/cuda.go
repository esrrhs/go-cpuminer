//go:build cuda && cgo && (windows || linux)

package hash

/*
#cgo linux LDFLAGS: -ldl
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#ifdef _WIN32
#include <windows.h>
static void *cu_dlopen(const char *name) {
	return (void *)LoadLibraryExA(name, NULL, LOAD_WITH_ALTERED_SEARCH_PATH);
}
static void *cu_dlsym(void *h, const char *name) {
	return (void *)GetProcAddress((HMODULE)h, name);
}
static void cu_dlclose(void *h) {
	if (h) {
		FreeLibrary((HMODULE)h);
	}
}
#else
#include <dlfcn.h>
static void *cu_dlopen(const char *name) {
	return dlopen(name, RTLD_NOW | RTLD_LOCAL);
}
static void *cu_dlsym(void *h, const char *name) {
	return dlsym(h, name);
}
static void cu_dlclose(void *h) {
	if (h) {
		dlclose(h);
	}
}
#endif

#define u32 unsigned int
#define u64 unsigned long long

typedef int (*fn_cuInit)(unsigned int);
typedef int (*fn_cuDeviceGetCount)(int *);
typedef int (*fn_cuDeviceGet)(int *, int);
typedef int (*fn_cuDeviceGetName)(char *, int, int);
typedef int (*fn_cuDeviceGetAttribute)(int *, int, int);
typedef int (*fn_cuCtxCreate)(void **, unsigned int, int);
typedef int (*fn_cuCtxDestroy)(void *);
typedef int (*fn_cuCtxSetCurrent)(void *);
typedef int (*fn_cuCtxSynchronize)(void);
typedef int (*fn_cuMemAlloc)(u64 *, u64);
typedef int (*fn_cuMemFree)(u64);
typedef int (*fn_cuMemcpyHtoD)(u64, const void *, u64);
typedef int (*fn_cuMemcpyDtoH)(void *, u64, u64);
typedef int (*fn_cuMemGetInfo)(u64 *, u64 *);
typedef int (*fn_cuModuleLoadDataEx)(void **, const void *, unsigned int, void **, void **);
typedef int (*fn_cuModuleGetFunction)(void **, void *, const char *);
typedef int (*fn_cuModuleGetGlobal)(u64 *, u64 *, void *, const char *);
typedef int (*fn_cuLaunchKernel)(void *, unsigned int, unsigned int, unsigned int,
                                 unsigned int, unsigned int, unsigned int,
                                 unsigned int, void *, void **, void **);
typedef int (*fn_cuGetErrorString)(int, const char **);
typedef int (*fn_cuOccupancyMaxActiveBlocksPerMultiprocessor)(int *, void *, int, u64);

typedef struct {
	void *lib;
	fn_cuInit cuInit;
	fn_cuDeviceGetCount cuDeviceGetCount;
	fn_cuDeviceGet cuDeviceGet;
	fn_cuDeviceGetName cuDeviceGetName;
	fn_cuDeviceGetAttribute cuDeviceGetAttribute;
	fn_cuCtxCreate cuCtxCreate;
	fn_cuCtxDestroy cuCtxDestroy;
	fn_cuCtxSetCurrent cuCtxSetCurrent;
	fn_cuCtxSynchronize cuCtxSynchronize;
	fn_cuMemAlloc cuMemAlloc;
	fn_cuMemFree cuMemFree;
	fn_cuMemcpyHtoD cuMemcpyHtoD;
	fn_cuMemcpyDtoH cuMemcpyDtoH;
	fn_cuMemGetInfo cuMemGetInfo;
	fn_cuModuleLoadDataEx cuModuleLoadDataEx;
	fn_cuModuleGetFunction cuModuleGetFunction;
	fn_cuModuleGetGlobal cuModuleGetGlobal;
	fn_cuLaunchKernel cuLaunchKernel;
	fn_cuGetErrorString cuGetErrorString;
	fn_cuOccupancyMaxActiveBlocksPerMultiprocessor cuOccupancyMaxActiveBlocksPerMultiprocessor;
} cuda_api;

static cuda_api g_cu;
static void *g_cu_ctx = NULL;

static void *cu_sym(void *lib, const char *primary, const char *fallback) {
	void *p = cu_dlsym(lib, primary);
	if (!p && fallback) {
		p = cu_dlsym(lib, fallback);
	}
	return p;
}

int cuda_api_init(void) {
	if (g_cu.lib) {
		return 0;
	}
	void *lib = NULL;
#ifdef _WIN32
	lib = cu_dlopen("nvcuda.dll");
#else
	lib = cu_dlopen("libcuda.so.1");
	if (!lib) {
		lib = cu_dlopen("libcuda.so");
	}
#endif
	if (!lib) {
		return -1000;
	}
	cuda_api api;
	memset(&api, 0, sizeof(api));
	api.cuInit = (fn_cuInit)cu_sym(lib, "cuInit", NULL);
	api.cuDeviceGetCount = (fn_cuDeviceGetCount)cu_sym(lib, "cuDeviceGetCount", NULL);
	api.cuDeviceGet = (fn_cuDeviceGet)cu_sym(lib, "cuDeviceGet", NULL);
	api.cuDeviceGetName = (fn_cuDeviceGetName)cu_sym(lib, "cuDeviceGetName", NULL);
	api.cuDeviceGetAttribute = (fn_cuDeviceGetAttribute)cu_sym(lib, "cuDeviceGetAttribute", NULL);
	api.cuCtxCreate = (fn_cuCtxCreate)cu_sym(lib, "cuCtxCreate_v2", "cuCtxCreate");
	api.cuCtxDestroy = (fn_cuCtxDestroy)cu_sym(lib, "cuCtxDestroy_v2", "cuCtxDestroy");
	api.cuCtxSetCurrent = (fn_cuCtxSetCurrent)cu_sym(lib, "cuCtxSetCurrent", NULL);
	api.cuCtxSynchronize = (fn_cuCtxSynchronize)cu_sym(lib, "cuCtxSynchronize", NULL);
	api.cuMemAlloc = (fn_cuMemAlloc)cu_sym(lib, "cuMemAlloc_v2", "cuMemAlloc");
	api.cuMemFree = (fn_cuMemFree)cu_sym(lib, "cuMemFree_v2", "cuMemFree");
	api.cuMemcpyHtoD = (fn_cuMemcpyHtoD)cu_sym(lib, "cuMemcpyHtoD_v2", "cuMemcpyHtoD");
	api.cuMemcpyDtoH = (fn_cuMemcpyDtoH)cu_sym(lib, "cuMemcpyDtoH_v2", "cuMemcpyDtoH");
	api.cuMemGetInfo = (fn_cuMemGetInfo)cu_sym(lib, "cuMemGetInfo_v2", "cuMemGetInfo");
	api.cuModuleLoadDataEx = (fn_cuModuleLoadDataEx)cu_sym(lib, "cuModuleLoadDataEx", NULL);
	api.cuModuleGetFunction = (fn_cuModuleGetFunction)cu_sym(lib, "cuModuleGetFunction", NULL);
	api.cuModuleGetGlobal = (fn_cuModuleGetGlobal)cu_sym(lib, "cuModuleGetGlobal_v2", "cuModuleGetGlobal");
	api.cuLaunchKernel = (fn_cuLaunchKernel)cu_sym(lib, "cuLaunchKernel", NULL);
	api.cuGetErrorString = (fn_cuGetErrorString)cu_sym(lib, "cuGetErrorString", NULL);
	api.cuOccupancyMaxActiveBlocksPerMultiprocessor = (fn_cuOccupancyMaxActiveBlocksPerMultiprocessor)cu_sym(lib, "cuOccupancyMaxActiveBlocksPerMultiprocessor", NULL);
	if (!api.cuInit || !api.cuDeviceGetCount || !api.cuDeviceGet || !api.cuDeviceGetName ||
	    !api.cuDeviceGetAttribute || !api.cuCtxCreate || !api.cuCtxDestroy ||
	    !api.cuCtxSetCurrent || !api.cuCtxSynchronize || !api.cuMemAlloc ||
	    !api.cuMemFree || !api.cuMemcpyHtoD || !api.cuMemcpyDtoH ||
	    !api.cuMemGetInfo || !api.cuModuleLoadDataEx || !api.cuModuleGetFunction ||
	    !api.cuModuleGetGlobal || !api.cuLaunchKernel || !api.cuGetErrorString) {
		cu_dlclose(lib);
		return -1001;
	}
	api.lib = lib;
	g_cu = api;
	return 0;
}

static void cuda_ctx_set(void) {
	if (g_cu.cuCtxSetCurrent && g_cu_ctx) {
		g_cu.cuCtxSetCurrent(g_cu_ctx);
	}
}

int cuda_device_count(int *out) {
	int r = g_cu.cuInit(0);
	if (r != 0) {
		return r;
	}
	return g_cu.cuDeviceGetCount(out);
}

int cuda_device_info(int dev, char *name, int nameCap, int *major, int *minor, u64 *totalMem) {
	int d = 0;
	int r = g_cu.cuDeviceGet(&d, dev);
	if (r != 0) {
		return r;
	}
	r = g_cu.cuDeviceGetName(name, nameCap, d);
	if (r != 0) {
		return r;
	}
	r = g_cu.cuDeviceGetAttribute(major, 75, d);
	if (r != 0) {
		return r;
	}
	r = g_cu.cuDeviceGetAttribute(minor, 76, d);
	if (r != 0) {
		return r;
	}
	*totalMem = 0;
	return 0;
}

int cuda_context_create(int dev, void **ctx) {
	int d = 0;
	int r = g_cu.cuDeviceGet(&d, dev);
	if (r != 0) {
		return r;
	}
	r = g_cu.cuCtxCreate(ctx, 0, d);
	if (r != 0) {
		return r;
	}
	g_cu_ctx = *ctx;
	return 0;
}

void cuda_context_destroy(void *ctx) {
	if (!ctx) {
		return;
	}
	if (g_cu_ctx == ctx) {
		g_cu.cuCtxSetCurrent(NULL);
		g_cu_ctx = NULL;
	}
	g_cu.cuCtxDestroy(ctx);
}

int cuda_mem_alloc(u64 *ptr, u64 bytes) {
	cuda_ctx_set();
	return g_cu.cuMemAlloc(ptr, bytes);
}

int cuda_mem_free(u64 ptr) {
	if (!ptr) {
		return 0;
	}
	cuda_ctx_set();
	return g_cu.cuMemFree(ptr);
}

int cuda_memcpy_htod(u64 dst, const void *src, u64 bytes) {
	cuda_ctx_set();
	return g_cu.cuMemcpyHtoD(dst, src, bytes);
}

int cuda_memcpy_dtoh(void *dst, u64 src, u64 bytes) {
	cuda_ctx_set();
	return g_cu.cuMemcpyDtoH(dst, src, bytes);
}

int cuda_mem_info(u64 *freeBytes, u64 *totalBytes) {
	cuda_ctx_set();
	return g_cu.cuMemGetInfo(freeBytes, totalBytes);
}

int cuda_module_load(const void *data, void **module) {
	cuda_ctx_set();
	return g_cu.cuModuleLoadDataEx(module, data, 0, NULL, NULL);
}

int cuda_module_function(void *module, const char *name, void **fn) {
	return g_cu.cuModuleGetFunction(fn, module, name);
}

int cuda_module_global(void *module, const char *name, u64 *ptr, u64 *bytes) {
	return g_cu.cuModuleGetGlobal(ptr, bytes, module, name);
}

int cuda_launch_build_dag(void *fn, unsigned int grid, unsigned int block,
                                 u64 cache, u64 dag, u32 numParents, u32 reciprocal,
                                 u32 increment, u32 shift, u32 dagItems) {
	cuda_ctx_set();
	void *args[] = { &cache, &dag, &numParents, &reciprocal, &increment, &shift, &dagItems };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_launch_kawpow(void *fn, unsigned int grid, unsigned int block,
                       u32 h0, u32 h1, u32 h2, u32 h3, u32 h4, u32 h5, u32 h6, u32 h7,
                       u32 baseNonce0, u32 baseNonce1, u64 dag, u64 l1, u32 dagItems,
                       u32 dagReciprocal, u32 dagIncrement, u32 dagShift,
                       u64 out, u32 mixOffset) {
	cuda_ctx_set();
	void *args[] = { &h0, &h1, &h2, &h3, &h4, &h5, &h6, &h7, &baseNonce0, &baseNonce1,
	                 &dag, &l1, &dagItems, &dagReciprocal, &dagIncrement, &dagShift,
	                 &out, &mixOffset };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_launch_cn(void *fn, unsigned int grid, unsigned int block,
                   u64 blob, u32 blobLen, int nonceOffset, u32 nonceBase,
                   u32 count, u64 tables, u64 scratch, u64 outStates) {
	cuda_ctx_set();
	void *args[] = { &blob, &blobLen, &nonceOffset, &nonceBase, &count,
	                 &tables, &scratch, &outStates };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_launch_cn_variant(void *fn, unsigned int grid, unsigned int block,
                           u64 blob, u32 blobLen, int nonceOffset, u32 nonceBase,
                           u32 count, u32 flags, u32 iterations, u32 mask,
                           u32 memWords, u64 prog, u64 tables, u64 scratch,
                           u64 outStates, int perSlot) {
	cuda_ctx_set();
	void *args[] = { &blob, &blobLen, &nonceOffset, &nonceBase, &count,
	                 &flags, &iterations, &mask, &memWords, &prog,
	                 &tables, &scratch, &outStates, &perSlot };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_launch_ghostrider_core(void *fn, unsigned int grid, unsigned int block,
                                u64 blob, u32 blobLen, int nonceOffset, u32 nonceBase,
                                u32 count, int phase, u64 coreSel, u64 ring) {
	cuda_ctx_set();
	void *args[] = { &blob, &blobLen, &nonceOffset, &nonceBase, &count,
	                 &phase, &coreSel, &ring };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_launch_randomx(void *fn, unsigned int grid, unsigned int block,
                        unsigned int sharedBytes,
                        u64 blob, u32 blobLen, int nonceOffset, u32 nonceBase,
                        u32 count, u64 dataset, u32 l1, u32 l2, u32 l3,
                        u32 dsBase, u32 dsExtra, u32 progCount, u32 progIter,
                        u32 progSize, int wow, u64 consts, u64 scratch, u64 out) {
	cuda_ctx_set();
	void *args[] = { &blob, &blobLen, &nonceOffset, &nonceBase, &count,
	                 &dataset, &l1, &l2, &l3, &dsBase, &dsExtra,
	                 &progCount, &progIter, &progSize, &wow,
	                 &consts, &scratch, &out };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, sharedBytes, NULL, args, NULL);
}

int cuda_launch_argon2(void *fn, unsigned int grid, unsigned int block,
                       u64 blob, u32 blobLen, int nonceOffset, u32 nonceBase,
                       u32 count, u32 time, u32 memory, u64 scratch, u64 out) {
	cuda_ctx_set();
	void *args[] = { &blob, &blobLen, &nonceOffset, &nonceBase, &count,
	                 &time, &memory, &scratch, &out };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_launch_astrobwt(void *fn, unsigned int grid, unsigned int block,
                         u64 blob, u32 blobLen, int nonceOffset, u32 nonceBase,
                         u32 count, u64 scratch, u64 out) {
	cuda_ctx_set();
	void *args[] = { &blob, &blobLen, &nonceOffset, &nonceBase, &count, &scratch, &out };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_launch_verushash(void *fn, unsigned int grid, unsigned int block,
                          u64 blob, u32 blobLen, int nonceOffset, u32 nonceBase,
                          u32 count, int v23, u64 tables, u64 rc, u64 scratch, u64 out) {
	cuda_ctx_set();
	void *args[] = { &blob, &blobLen, &nonceOffset, &nonceBase, &count, &v23,
	                 &tables, &rc, &scratch, &out };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_launch_yespower(void *fn, unsigned int grid, unsigned int block,
                         u64 blob, u32 blobLen, int nonceOffset, u32 nonceBase,
                         u32 count, u64 pers, u32 persLen, int persFromInput,
                         int version, u32 n, u32 r, u64 scratch, u64 out) {
	cuda_ctx_set();
	void *args[] = { &blob, &blobLen, &nonceOffset, &nonceBase, &count,
	                 &pers, &persLen, &persFromInput, &version, &n, &r,
	                 &scratch, &out };
	return g_cu.cuLaunchKernel(fn, grid, 1, 1, block, 1, 1, 0, NULL, args, NULL);
}

int cuda_ctx_sync(void) {
	cuda_ctx_set();
	return g_cu.cuCtxSynchronize();
}

const char *cuda_error_string(int code) {
	const char *s = NULL;
	if (g_cu.cuGetErrorString) {
		g_cu.cuGetErrorString(code, &s);
	}
	return s ? s : "unknown CUDA error";
}

int cuda_device_attr(int dev, int attr, int *out) {
	int d = 0;
	int r = g_cu.cuDeviceGet(&d, dev);
	if (r != 0) {
		return r;
	}
	return g_cu.cuDeviceGetAttribute(out, attr, d);
}

int cuda_occupancy(void *fn, int blockSize, int sharedBytes, int *blocks) {
	if (!g_cu.cuOccupancyMaxActiveBlocksPerMultiprocessor) {
		*blocks = 0;
		return 0;
	}
	return g_cu.cuOccupancyMaxActiveBlocksPerMultiprocessor(blocks, fn, blockSize, sharedBytes);
}

typedef int (*fn_nvrtcCreateProgram)(void **, const char *, const char *, int, const char **, const char **);
typedef int (*fn_nvrtcCompileProgram)(void *, int, const char **);
typedef int (*fn_nvrtcGetProgramLogSize)(void *, size_t *);
typedef int (*fn_nvrtcGetProgramLog)(void *, char *);
typedef int (*fn_nvrtcGetPTXSize)(void *, size_t *);
typedef int (*fn_nvrtcGetPTX)(void *, char *);
typedef int (*fn_nvrtcDestroyProgram)(void **);

int cuda_nvrtc_compile(const char *libPath, const char *src, const char *arch,
                              char **outPtx, size_t *outLen, char *logBuf, size_t logCap) {
	*outPtx = NULL;
	*outLen = 0;
	if (logBuf && logCap > 0) {
		logBuf[0] = 0;
	}
	void *lib = cu_dlopen(libPath);
	if (!lib) {
		return -2000;
	}
	fn_nvrtcCreateProgram create = (fn_nvrtcCreateProgram)cu_dlsym(lib, "nvrtcCreateProgram");
	fn_nvrtcCompileProgram compile = (fn_nvrtcCompileProgram)cu_dlsym(lib, "nvrtcCompileProgram");
	fn_nvrtcGetProgramLogSize logSize = (fn_nvrtcGetProgramLogSize)cu_dlsym(lib, "nvrtcGetProgramLogSize");
	fn_nvrtcGetProgramLog getLog = (fn_nvrtcGetProgramLog)cu_dlsym(lib, "nvrtcGetProgramLog");
	fn_nvrtcGetPTXSize ptxSize = (fn_nvrtcGetPTXSize)cu_dlsym(lib, "nvrtcGetPTXSize");
	fn_nvrtcGetPTX getPtx = (fn_nvrtcGetPTX)cu_dlsym(lib, "nvrtcGetPTX");
	fn_nvrtcDestroyProgram destroy = (fn_nvrtcDestroyProgram)cu_dlsym(lib, "nvrtcDestroyProgram");
	if (!create || !compile || !logSize || !getLog || !ptxSize || !getPtx || !destroy) {
		cu_dlclose(lib);
		return -2001;
	}
	void *prog = NULL;
	int r = create(&prog, src, "kawpow_cuda.cu", 0, NULL, NULL);
	if (r != 0) {
		cu_dlclose(lib);
		return r;
	}
	char opt[64];
	snprintf(opt, sizeof(opt), "--gpu-architecture=compute_%s", arch);
	const char *opts[1];
	opts[0] = opt;
	r = compile(prog, 1, opts);
	size_t lsz = 0;
	if (logSize(prog, &lsz) == 0 && lsz > 0) {
		char *tmp = (char *)malloc(lsz + 1);
		if (tmp) {
			if (getLog(prog, tmp) == 0) {
				tmp[lsz] = 0;
				if (logBuf && logCap > 0) {
					strncpy(logBuf, tmp, logCap - 1);
					logBuf[logCap - 1] = 0;
				}
			}
			free(tmp);
		}
	}
	if (r == 0) {
		size_t psz = 0;
		r = ptxSize(prog, &psz);
		if (r == 0 && psz > 0) {
			char *buf = (char *)malloc(psz + 1);
			if (!buf) {
				r = -2002;
			} else {
				r = getPtx(prog, buf);
				if (r == 0) {
					buf[psz] = 0;
					*outPtx = buf;
					*outLen = psz;
				} else {
					free(buf);
				}
			}
		} else if (r == 0) {
			r = -2003;
		}
	}
	destroy(&prog);
	cu_dlclose(lib);
	return r;
}
*/
import "C"

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	randomx "git.gammaspectra.live/P2Pool/go-randomx/v5"
	"github.com/esrrhs/gohome/loggo"
	"golang.org/x/crypto/blake2b"
)

//go:embed kawpow_cuda.cu
var kawpowSource []byte

//go:embed kawpow_cuda.ptx
var kawpowPTX []byte

//go:embed cn_cuda.cu
var cnSource []byte

//go:embed cn_cuda.ptx
var cnPTX []byte

//go:embed argon2_cuda.cu
var argon2Source []byte

//go:embed argon2_cuda.ptx
var argon2PTX []byte

//go:embed astrobwt_cuda.cu
var astrobwtSource []byte

//go:embed astrobwt_cuda.ptx
var astrobwtPTX []byte

//go:embed verushash_cuda.cu
var verushashSource []byte

//go:embed verushash_cuda.ptx
var verushashPTX []byte

//go:embed yespower_cuda.cu
var yespowerSource []byte

//go:embed yespower_cuda.ptx
var yespowerPTX []byte

//go:embed ghostrider_cuda.cu
var ghostriderSource []byte

//go:embed ghostrider_cuda.ptx
var ghostriderPTX []byte

//go:embed randomx_cuda.cu
var randomxSource []byte

//go:embed randomx_cuda.ptx
var randomxPTX []byte

var (
	gpuMu                sync.Mutex
	gpuState             *cudaState
	gpuOn                atomic.Bool
	gpuCNReadyOn         atomic.Bool
	gpuArgon2ReadyOn     atomic.Bool
	gpuAstroBWTReadyOn   atomic.Bool
	gpuVerusReadyOn      atomic.Bool
	gpuYespowerReadyOn   atomic.Bool
	gpuGhostRiderReadyOn atomic.Bool
	gpuRandomXReadyOn    atomic.Bool
)

type cudaState struct {
	dev          int
	name         string
	major        int
	minor        int
	ctx          unsafe.Pointer
	module       unsafe.Pointer
	fnBuildDAG   unsafe.Pointer
	fnHash       unsafe.Pointer
	moduleSource string

	epoch      uint32
	hasEpoch   bool
	cachePtr   uint64
	cacheBytes uint64
	l1Ptr      uint64
	l1Bytes    uint64
	dagPtr     uint64
	dagBytes   uint64
	dagItems   uint32
	dagRecip   uint32
	dagIncr    uint32
	dagShift   uint32

	failedEpoch uint32
	hasFailed   bool
	failedErr   error

	outBufPtr uint64
	outCap    int

	progDevPtr uint64
	progNumber uint32
	hasProgram bool

	cnModule      unsafe.Pointer
	fnCNGPU       unsafe.Pointer
	fnCNCCX       unsafe.Pointer
	fnCNVariant   unsafe.Pointer
	cnSource      string
	cnBatch       int
	cnTablesPtr   uint64
	cnBlobPtr     uint64
	cnRandProgPtr uint64
	cnRandHeight  uint64
	cnRandSet     bool
	cnScratch     uint64
	cnScratchCap  uint64
	cnStates      uint64
	cnStatesCap   int
	cnHost        []byte
	cnFailed      bool
	cnErr         error

	argon2Module unsafe.Pointer
	fnArgon2     unsafe.Pointer
	argon2Source string
	argon2Failed bool
	argon2Err    error

	astroModule unsafe.Pointer
	fnAstro     unsafe.Pointer
	astroSource string
	astroFailed bool
	astroErr    error

	verusModule unsafe.Pointer
	fnVerus     unsafe.Pointer
	verusSource string
	verusTEPtr  uint64
	verusRCPtr  uint64
	verusFailed bool
	verusErr    error

	yespowerModule  unsafe.Pointer
	fnYespower      unsafe.Pointer
	yespowerSource  string
	yespowerPersPtr uint64
	yespowerFailed  bool
	yespowerErr     error

	grModule  unsafe.Pointer
	fnGRCore  unsafe.Pointer
	grSource  string
	grRing    uint64
	grRingCap int
	grFailed  bool
	grErr     error

	rxModule       unsafe.Pointer
	fnRX           unsafe.Pointer
	rxSource       string
	rxConstsPtr    uint64
	rxFailed       bool
	rxErr          error
	rxKey          string
	rxDatasetPtr   uint64
	rxDatasetBytes uint64
	rxPin          *rxEntry
	rxOccBlocks    int
	cnOccBlocks    int

	smCount   int
	occBlocks int
	freeMiB   uint64
	totalMiB  uint64
}

// GPUAvailable reports whether the CUDA backend is enabled and ready.
func GPUAvailable() bool { return gpuOn.Load() }

// GPUDefault reports whether -gpu defaults to on. The cuda build turns the GPU
// on automatically when a device is present; the default build stays on CPU.
func GPUDefault() bool { return true }

// SetGPU enables or disables the CUDA backend on the given device. Enabling it
// loads the CUDA driver and compiles or loads the KawPow kernels; DAGs are
// built lazily on the first job of each epoch.
func SetGPU(enabled bool, device int) error {
	if !enabled {
		gpuOn.Store(false)
		return nil
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	if gpuState != nil {
		gpuOn.Store(true)
		return nil
	}
	st, err := cudaInit(device)
	if err != nil {
		return err
	}
	gpuState = st
	gpuOn.Store(true)
	return nil
}

func cudaErr(op string, code int) error {
	return fmt.Errorf("%s: CUDA error %d (%s)", op, code, C.GoString(C.cuda_error_string(C.int(code))))
}

func cudaInit(device int) (*cudaState, error) {
	if code := int(C.cuda_api_init()); code != 0 {
		return nil, fmt.Errorf("load CUDA driver library failed (code %d)", code)
	}
	var count C.int
	if code := int(C.cuda_device_count(&count)); code != 0 {
		return nil, cudaErr("cuInit", code)
	}
	if count <= 0 {
		return nil, errors.New("no CUDA device found")
	}
	if device < 0 || device >= int(count) {
		return nil, fmt.Errorf("CUDA device %d out of range (found %d devices)", device, count)
	}
	var major, minor C.int
	var total C.ulonglong
	nameBuf := make([]byte, 256)
	if code := int(C.cuda_device_info(C.int(device), (*C.char)(unsafe.Pointer(&nameBuf[0])), C.int(len(nameBuf)), &major, &minor, &total)); code != 0 {
		return nil, cudaErr("cuDeviceGet", code)
	}
	name := C.GoString((*C.char)(unsafe.Pointer(&nameBuf[0])))
	var ctx unsafe.Pointer
	if code := int(C.cuda_context_create(C.int(device), &ctx)); code != 0 {
		return nil, cudaErr("cuCtxCreate", code)
	}
	st := &cudaState{
		dev:   device,
		name:  name,
		major: int(major),
		minor: int(minor),
		ctx:   ctx,
	}
	if err := st.loadModule(); err != nil {
		st.destroy()
		return nil, err
	}
	if err := st.loadCNModule(); err != nil {
		loggo.Warn("CUDA CryptoNight kernels unavailable: %v", err)
	}
	if err := st.allocBuffers(); err != nil {
		st.destroy()
		return nil, err
	}
	var free, totalMem C.ulonglong
	if code := int(C.cuda_mem_info(&free, &totalMem)); code != 0 {
		st.destroy()
		return nil, cudaErr("cuMemGetInfo", code)
	}
	st.freeMiB = uint64(free) >> 20
	st.totalMiB = uint64(totalMem) >> 20
	st.smCount = st.deviceAttr(16)
	var blocks C.int
	if code := int(C.cuda_occupancy(st.fnHash, 256, 0, &blocks)); code == 0 {
		st.occBlocks = int(blocks)
	}
	st.rxOccBlocks = rxOccupancyBlocks(st.deviceAttr(81), st.deviceAttr(82), st.deviceAttr(39), st.deviceAttr(106))
	st.cnOccBlocks = cnOccupancyBlocks(st.deviceAttr(81), st.deviceAttr(82), st.deviceAttr(39), st.deviceAttr(106))
	if st.fnCNGPU != nil || st.fnCNVariant != nil {
		st.cnBatch = cnBatchForMem(st.freeMiB, 2<<20, st.smCount, st.cnOccBlocks)
		if st.cnBatch > 0 {
			gpuCNReadyOn.Store(true)
		}
	}
	gpuArgon2ReadyOn.Store(true)
	gpuAstroBWTReadyOn.Store(true)
	gpuVerusReadyOn.Store(true)
	gpuYespowerReadyOn.Store(true)
	gpuGhostRiderReadyOn.Store(true)
	gpuRandomXReadyOn.Store(true)
	loggo.Info("CUDA GPU ready: %s", st.info())
	return st, nil
}

// CryptoNight kernel launch geometry: 64-thread blocks, 9280 bytes of static
// shared memory for the AES tables and at most 230 registers per thread
// (rounded up to 240 for the occupancy estimate).
const (
	cnBlockThreads   = 64
	cnSharedPerBlock = 9280
	cnKernelRegs     = 240
)

// cnOccupancyBlocks estimates how many CryptoNight blocks fit on one SM from
// the device limits. Shared memory holds the AES tables and registers limit
// the GPU kernel to four blocks on compute 6.1.
func cnOccupancyBlocks(sharedPerSM, regsPerSM, threadsPerSM, blocksPerSM int) int {
	if sharedPerSM <= 0 || regsPerSM <= 0 || threadsPerSM <= 0 {
		return 1
	}
	if blocksPerSM <= 0 {
		blocksPerSM = 32
	}
	occ := sharedPerSM / cnSharedPerBlock
	if v := regsPerSM / (cnKernelRegs * cnBlockThreads); v < occ {
		occ = v
	}
	if v := threadsPerSM / cnBlockThreads; v < occ {
		occ = v
	}
	if blocksPerSM < occ {
		occ = blocksPerSM
	}
	if occ < 1 {
		occ = 1
	}
	return occ
}

// cnBatchForMem picks the CryptoNight batch size (hashes per launch, each
// with memBytes of scratchpad) that fits next to a 1 GiB safety margin and
// the number of threads the kernel can keep resident.
func cnBatchForMem(freeMiB uint64, memBytes int, smCount int, occBlocks int) int {
	if memBytes <= 0 || freeMiB <= 1024 {
		return 0
	}
	avail := (freeMiB - 1024) << 20
	maxThreads := int(avail / uint64(memBytes))
	if smCount > 0 && occBlocks > 0 {
		if residentCap := occBlocks * smCount * cnBlockThreads; maxThreads > residentCap {
			maxThreads = residentCap
		}
	}
	if maxThreads > gpuBatchCount {
		maxThreads = gpuBatchCount
	}
	blocks := maxThreads / cnBlockThreads
	if blocks < 1 {
		return 0
	}
	if smCount > 1 {
		// More resident threads raise throughput, while extra blocks on the
		// busiest SM slow every thread down. Compare the fullest grid with a
		// grid balanced across SMs and keep the better modeled estimate.
		best := blocks
		if balanced := (blocks / smCount) * smCount; balanced > 0 && balanced != blocks {
			if cnBatchScore(balanced, smCount) > cnBatchScore(blocks, smCount) {
				best = balanced
			}
		}
		blocks = best
	}
	return blocks * cnBlockThreads
}

// cnBatchScore models relative throughput for blocks resident on smCount SMs:
// total threads divided by the per-thread slowdown on the busiest SM.
func cnBatchScore(blocks, smCount int) float64 {
	perSM := ((blocks + smCount - 1) / smCount) * cnBlockThreads
	return float64(blocks) / math.Pow(float64(perSM), 0.3)
}

func (st *cudaState) info() string {
	cn := "CN unavailable"
	if (st.fnCNGPU != nil || st.fnCNVariant != nil) && st.cnBatch > 0 {
		cn = fmt.Sprintf("CN %s batch %d", st.cnSource, st.cnBatch)
	}
	return fmt.Sprintf("%s compute %d.%d, %d SMs, %d blocks/SM for kawpow_hash, %d MiB free of %d MiB, %s, %s",
		st.name, st.major, st.minor, st.smCount, st.occBlocks, st.freeMiB, st.totalMiB, st.moduleSource, cn)
}

// GPUInfo describes the active GPU and kernel occupancy, or says the CUDA
// backend is not built in.
func GPUInfo() string {
	gpuMu.Lock()
	defer gpuMu.Unlock()
	if gpuState == nil {
		return "CUDA GPU not initialized"
	}
	return gpuState.info()
}

func (st *cudaState) deviceAttr(attr int) int {
	var v C.int
	if code := int(C.cuda_device_attr(C.int(st.dev), C.int(attr), &v)); code != 0 {
		return 0
	}
	return int(v)
}

func (st *cudaState) loadModule() error {
	arch := fmt.Sprintf("%d%d", st.major, st.minor)
	var ptx []byte
	source := ""
	if os.Getenv("CPUMINER_CUDA_NO_NVRTC") == "" {
		for _, lib := range nvrtcLibraryCandidates() {
			p, logMsg, code := nvrtcCompile(lib, kawpowSource, arch)
			if code == 0 && len(p) > 0 {
				ptx = p
				source = fmt.Sprintf("NVRTC %s compute_%s", filepath.Base(lib), arch)
				break
			}
			loggo.Debug("CUDA NVRTC %s compute_%s failed (code %d): %s", lib, arch, code, strings.TrimSpace(logMsg))
		}
	}
	if len(ptx) == 0 {
		ptx = kawpowPTX
		source = "embedded PTX"
	}
	buf := append(append([]byte{}, ptx...), 0)
	var module unsafe.Pointer
	if code := int(C.cuda_module_load(unsafe.Pointer(&buf[0]), &module)); code != 0 {
		return fmt.Errorf("load CUDA module from %s: %v", source, cudaErr("cuModuleLoadDataEx", code))
	}
	st.module = module
	st.moduleSource = source
	nameBuild := C.CString("kawpow_build_dag")
	var fnBuild unsafe.Pointer
	code := int(C.cuda_module_function(module, nameBuild, &fnBuild))
	C.free(unsafe.Pointer(nameBuild))
	if code != 0 {
		return fmt.Errorf("find kernel kawpow_build_dag: %v", cudaErr("cuModuleGetFunction", code))
	}
	nameHash := C.CString("kawpow_hash")
	var fnHash unsafe.Pointer
	code = int(C.cuda_module_function(module, nameHash, &fnHash))
	C.free(unsafe.Pointer(nameHash))
	if code != 0 {
		return fmt.Errorf("find kernel kawpow_hash: %v", cudaErr("cuModuleGetFunction", code))
	}
	nameProg := C.CString("KP_PROG")
	var progDev, progSize C.ulonglong
	code = int(C.cuda_module_global(module, nameProg, &progDev, &progSize))
	C.free(unsafe.Pointer(nameProg))
	if code != 0 {
		return fmt.Errorf("find CUDA program symbol: %v", cudaErr("cuModuleGetGlobal", code))
	}
	if uint64(progSize) < uint64(kpProgWords*4) {
		return fmt.Errorf("CUDA program symbol too small: %d < %d", uint64(progSize), kpProgWords*4)
	}
	st.fnBuildDAG = fnBuild
	st.fnHash = fnHash
	st.progDevPtr = uint64(progDev)
	return nil
}

func (st *cudaState) loadCNModule() error {
	arch := fmt.Sprintf("%d%d", st.major, st.minor)
	var ptx []byte
	source := ""
	if os.Getenv("CPUMINER_CUDA_NO_NVRTC") == "" {
		for _, lib := range nvrtcLibraryCandidates() {
			p, logMsg, code := nvrtcCompile(lib, cnSource, arch)
			if code == 0 && len(p) > 0 {
				ptx = p
				source = fmt.Sprintf("NVRTC %s compute_%s", filepath.Base(lib), arch)
				break
			}
			loggo.Debug("CUDA CN NVRTC %s compute_%s failed (code %d): %s", lib, arch, code, strings.TrimSpace(logMsg))
		}
	}
	if len(ptx) == 0 {
		ptx = cnPTX
		source = "embedded PTX"
	}
	buf := append(append([]byte{}, ptx...), 0)
	var module unsafe.Pointer
	if code := int(C.cuda_module_load(unsafe.Pointer(&buf[0]), &module)); code != 0 {
		return fmt.Errorf("load CN CUDA module from %s: %v", source, cudaErr("cuModuleLoadDataEx", code))
	}
	st.cnModule = module
	st.cnSource = source
	getFn := func(name string) (unsafe.Pointer, error) {
		cName := C.CString(name)
		defer C.free(unsafe.Pointer(cName))
		var fn unsafe.Pointer
		if code := int(C.cuda_module_function(module, cName, &fn)); code != 0 {
			return nil, fmt.Errorf("find kernel %s: %v", name, cudaErr("cuModuleGetFunction", code))
		}
		return fn, nil
	}
	fnGPU, err := getFn("cn_gpu_hash")
	if err != nil {
		return err
	}
	fnCCX, err := getFn("cn_ccx_hash")
	if err != nil {
		return err
	}
	fnVariant, err := getFn("cn_variant_hash")
	if err != nil {
		return err
	}
	tab := cnBuildTables()
	var tables C.ulonglong
	if code := int(C.cuda_mem_alloc(&tables, C.ulonglong(len(tab)*4))); code != 0 {
		return cudaErr("cuMemAlloc cn tables", code)
	}
	if code := int(C.cuda_memcpy_htod(tables, unsafe.Pointer(&tab[0]), C.ulonglong(len(tab)*4))); code != 0 {
		C.cuda_mem_free(tables)
		return cudaErr("cuMemcpyHtoD cn tables", code)
	}
	var blob C.ulonglong
	if code := int(C.cuda_mem_alloc(&blob, C.ulonglong(4096))); code != 0 {
		C.cuda_mem_free(tables)
		return cudaErr("cuMemAlloc cn blob", code)
	}
	var randProg C.ulonglong
	if code := int(C.cuda_mem_alloc(&randProg, C.ulonglong(2*(70+1)*4))); code != 0 {
		C.cuda_mem_free(blob)
		C.cuda_mem_free(tables)
		return cudaErr("cuMemAlloc cn rand program", code)
	}
	st.fnCNGPU = fnGPU
	st.fnCNCCX = fnCCX
	st.fnCNVariant = fnVariant
	occ := 0
	for _, fn := range []unsafe.Pointer{fnGPU, fnCCX, fnVariant} {
		var b C.int
		if code := int(C.cuda_occupancy(fn, cnBlockThreads, 0, &b)); code == 0 && b > 0 {
			if occ == 0 || int(b) < occ {
				occ = int(b)
			}
		}
	}
	if occ > 0 {
		st.cnOccBlocks = occ
	}
	st.cnBatch = cnBatchForMem(st.freeMiB, 2<<20, st.smCount, st.cnOccBlocks)
	st.cnTablesPtr = uint64(tables)
	st.cnBlobPtr = uint64(blob)
	st.cnRandProgPtr = uint64(randProg)
	return nil
}

func (st *cudaState) allocBuffers() error {
	padded := (gpuBatchCount + 15) &^ 15
	// Hashes occupy the first padded*32 bytes, mixes the next padded*32, so
	// one DtoH copy returns both.
	outBytes := uint64(padded) * 64
	var ptr C.ulonglong
	if code := int(C.cuda_mem_alloc(&ptr, C.ulonglong(outBytes))); code != 0 {
		return cudaErr("cuMemAlloc out", code)
	}
	st.outBufPtr = uint64(ptr)
	st.hasProgram = false
	st.outCap = padded
	return nil
}

func (st *cudaState) freeBuffers() {
	if st.outBufPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.outBufPtr))
		st.outBufPtr = 0
	}
	st.hasProgram = false
	st.outCap = 0
}

func (st *cudaState) freeEpoch() {
	if st.cachePtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.cachePtr))
		st.cachePtr = 0
	}
	if st.l1Ptr != 0 {
		C.cuda_mem_free(C.ulonglong(st.l1Ptr))
		st.l1Ptr = 0
	}
	if st.dagPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.dagPtr))
		st.dagPtr = 0
	}
	st.cacheBytes = 0
	st.l1Bytes = 0
	st.dagBytes = 0
	st.dagItems = 0
	st.hasEpoch = false
}

func (st *cudaState) freeCN() {
	if st.cnScratch != 0 {
		C.cuda_mem_free(C.ulonglong(st.cnScratch))
		st.cnScratch = 0
		st.cnScratchCap = 0
	}
	if st.cnStates != 0 {
		C.cuda_mem_free(C.ulonglong(st.cnStates))
		st.cnStates = 0
		st.cnStatesCap = 0
	}
	if st.cnTablesPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.cnTablesPtr))
		st.cnTablesPtr = 0
	}
	if st.cnBlobPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.cnBlobPtr))
		st.cnBlobPtr = 0
	}
	if st.cnRandProgPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.cnRandProgPtr))
		st.cnRandProgPtr = 0
	}
	st.cnRandSet = false
	st.cnHost = nil
	if st.verusTEPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.verusTEPtr))
		st.verusTEPtr = 0
	}
	if st.verusRCPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.verusRCPtr))
		st.verusRCPtr = 0
	}
	if st.yespowerPersPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.yespowerPersPtr))
		st.yespowerPersPtr = 0
	}
	if st.grRing != 0 {
		C.cuda_mem_free(C.ulonglong(st.grRing))
		st.grRing = 0
		st.grRingCap = 0
	}
	if st.rxConstsPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.rxConstsPtr))
		st.rxConstsPtr = 0
	}
	if st.rxDatasetPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.rxDatasetPtr))
		st.rxDatasetPtr = 0
	}
	if st.rxPin != nil {
		rxPool.release(st.rxPin)
		st.rxPin = nil
	}
	st.rxKey = ""
	st.rxDatasetBytes = 0
	gpuCNReadyOn.Store(false)
	gpuArgon2ReadyOn.Store(false)
	gpuAstroBWTReadyOn.Store(false)
	gpuVerusReadyOn.Store(false)
	gpuYespowerReadyOn.Store(false)
	gpuGhostRiderReadyOn.Store(false)
	gpuRandomXReadyOn.Store(false)
}

func (st *cudaState) destroy() {
	st.freeEpoch()
	st.freeBuffers()
	st.freeCN()
	if st.ctx != nil {
		C.cuda_context_destroy(st.ctx)
		st.ctx = nil
	}
}

func (st *cudaState) ensureEpoch(epoch uint32) error {
	if st.hasEpoch && st.epoch == epoch {
		return nil
	}
	if st.hasFailed && st.failedEpoch == epoch {
		return st.failedErr
	}
	st.freeEpoch()
	if err := st.buildEpoch(epoch); err != nil {
		st.hasFailed = true
		st.failedEpoch = epoch
		st.failedErr = err
		loggo.Warn("CUDA KawPow disabled for epoch %d: %v (falling back to CPU)", epoch, err)
		return err
	}
	return nil
}

func (st *cudaState) buildEpoch(epoch uint32) error {
	start := time.Now()
	cacheBytes := kpCacheSize(epoch)
	dagItems := uint32(kpDagSize(epoch) / 256)
	dagBytes := uint64(dagItems) * 256
	l1Bytes := uint64(kpL1Words) * 4
	const margin = 64 << 20

	var free, total C.ulonglong
	if code := int(C.cuda_mem_info(&free, &total)); code != 0 {
		return cudaErr("cuMemGetInfo", code)
	}
	need := dagBytes + cacheBytes + l1Bytes + margin
	if uint64(free) < need {
		return fmt.Errorf("need %d MiB (DAG %d MiB + cache %d MiB + 64 MiB margin), free %d MiB",
			need>>20, dagBytes>>20, cacheBytes>>20, uint64(free)>>20)
	}

	l := kpGetLight(epoch)
	if uint64(len(l.cache))*4 != cacheBytes || uint64(len(l.l1))*4 != l1Bytes {
		return fmt.Errorf("unexpected light cache layout for epoch %d", epoch)
	}

	var cachePtr, l1Ptr, dagPtr C.ulonglong
	cleanup := func() {
		if dagPtr != 0 {
			C.cuda_mem_free(dagPtr)
		}
		if l1Ptr != 0 {
			C.cuda_mem_free(l1Ptr)
		}
		if cachePtr != 0 {
			C.cuda_mem_free(cachePtr)
		}
	}
	if code := int(C.cuda_mem_alloc(&cachePtr, C.ulonglong(cacheBytes))); code != 0 {
		return cudaErr("cuMemAlloc cache", code)
	}
	if code := int(C.cuda_mem_alloc(&l1Ptr, C.ulonglong(l1Bytes))); code != 0 {
		cleanup()
		return cudaErr("cuMemAlloc l1", code)
	}
	if code := int(C.cuda_mem_alloc(&dagPtr, C.ulonglong(dagBytes))); code != 0 {
		cleanup()
		return cudaErr("cuMemAlloc dag", code)
	}
	if code := int(C.cuda_memcpy_htod(cachePtr, unsafe.Pointer(&l.cache[0]), C.ulonglong(cacheBytes))); code != 0 {
		cleanup()
		return cudaErr("cuMemcpyHtoD cache", code)
	}
	if code := int(C.cuda_memcpy_htod(l1Ptr, unsafe.Pointer(&l.l1[0]), C.ulonglong(l1Bytes))); code != 0 {
		cleanup()
		return cudaErr("cuMemcpyHtoD l1", code)
	}
	grid := (l.dagItems + 255) / 256
	if code := int(C.cuda_launch_build_dag(st.fnBuildDAG, C.uint(grid), C.uint(256),
		cachePtr, dagPtr, C.uint(l.numParents), C.uint(l.reciprocal), C.uint(l.increment),
		C.uint(l.shift), C.uint(l.dagItems))); code != 0 {
		cleanup()
		return cudaErr("cuLaunchKernel kawpow_build_dag", code)
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		cleanup()
		return cudaErr("cuCtxSynchronize kawpow_build_dag", code)
	}

	st.cachePtr = uint64(cachePtr)
	st.cacheBytes = cacheBytes
	st.l1Ptr = uint64(l1Ptr)
	st.l1Bytes = l1Bytes
	st.dagPtr = uint64(dagPtr)
	st.dagBytes = dagBytes
	st.dagItems = l.dagItems
	st.dagRecip, st.dagIncr, st.dagShift = kpFastModData(l.dagItems)
	st.epoch = epoch
	st.hasEpoch = true
	loggo.Info("CUDA KawPow epoch %d DAG ready: %d MiB in %v", epoch, dagBytes>>20, time.Since(start))
	return nil
}

func (st *cudaState) hashBatch(blob []byte, height uint32, count int, out []byte) error {
	padded := (count + 15) &^ 15
	if padded > st.outCap {
		return fmt.Errorf("batch %d exceeds capacity %d", padded, st.outCap)
	}
	if len(out) < padded*64 {
		return fmt.Errorf("output buffer %d < %d", len(out), padded*64)
	}
	h0 := binary.LittleEndian.Uint32(blob[0:4])
	h1 := binary.LittleEndian.Uint32(blob[4:8])
	h2 := binary.LittleEndian.Uint32(blob[8:12])
	h3 := binary.LittleEndian.Uint32(blob[12:16])
	h4 := binary.LittleEndian.Uint32(blob[16:20])
	h5 := binary.LittleEndian.Uint32(blob[20:24])
	h6 := binary.LittleEndian.Uint32(blob[24:28])
	h7 := binary.LittleEndian.Uint32(blob[28:32])
	nonce0 := binary.LittleEndian.Uint32(blob[32:36])
	nonce1 := binary.LittleEndian.Uint32(blob[36:40])
	progNumber := height / kpPeriodLength
	if !st.hasProgram || st.progNumber != progNumber {
		prog := kpBuildProgram(height)
		if code := int(C.cuda_memcpy_htod(C.ulonglong(st.progDevPtr), unsafe.Pointer(&prog[0]), C.ulonglong(kpProgWords*4))); code != 0 {
			return cudaErr("cuMemcpyHtoD program", code)
		}
		st.progNumber = progNumber
		st.hasProgram = true
	}
	grid := padded / 16
	if code := int(C.cuda_launch_kawpow(st.fnHash, C.uint(grid), C.uint(256),
		C.uint(h0), C.uint(h1), C.uint(h2), C.uint(h3),
		C.uint(h4), C.uint(h5), C.uint(h6), C.uint(h7),
		C.uint(nonce0), C.uint(nonce1),
		C.ulonglong(st.dagPtr), C.ulonglong(st.l1Ptr),
		C.uint(st.dagItems), C.uint(st.dagRecip), C.uint(st.dagIncr), C.uint(st.dagShift),
		C.ulonglong(st.outBufPtr), C.uint(padded))); code != 0 {
		return cudaErr("cuLaunchKernel kawpow_hash", code)
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		return cudaErr("cuCtxSynchronize kawpow_hash", code)
	}
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&out[0]), C.ulonglong(st.outBufPtr), C.ulonglong(padded*64))); code != 0 {
		return cudaErr("cuMemcpyDtoH out", code)
	}
	return nil
}

func gpuKawPowBatch(blob []byte, height uint64, count int, out []byte) bool {
	if !gpuOn.Load() || len(blob) < 40 || count <= 0 || count > gpuBatchCount {
		return false
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	st := gpuState
	if st == nil {
		return false
	}
	epoch := uint32(height / kpEpochLength)
	if err := st.ensureEpoch(epoch); err != nil {
		return false
	}
	if err := st.hashBatch(blob, uint32(height), count, out); err != nil {
		st.hasFailed = true
		st.failedEpoch = epoch
		st.failedErr = err
		loggo.Warn("CUDA KawPow hash failed for epoch %d: %v (falling back to CPU)", epoch, err)
		return false
	}
	return true
}

func gpuCNReady() bool { return gpuCNReadyOn.Load() }

// gpuCNBatchFor returns the nonce count per GPU batch for a CryptoNight
// algorithm, sized so its scratchpads fit next to a 1 GiB safety margin.
func gpuCNBatchFor(algo string) int {
	if !gpuCNReadyOn.Load() {
		return 0
	}
	p, ok := cnGPUParamsFor(algo)
	if !ok {
		return 0
	}
	gpuMu.Lock()
	st := gpuState
	var freeMiB uint64
	smCount := 0
	occBlocks := 0
	if st != nil {
		freeMiB = st.freeMiB
		smCount = st.smCount
		occBlocks = st.cnOccBlocks
	}
	gpuMu.Unlock()
	if st == nil {
		return 0
	}
	return cnBatchForMem(freeMiB, p.memBytes, smCount, occBlocks)
}

// releaseScratch frees the shared scratchpad buffer.
func (st *cudaState) releaseScratch() {
	if st.cnScratch != 0 {
		C.cuda_mem_free(C.ulonglong(st.cnScratch))
		st.cnScratch = 0
		st.cnScratchCap = 0
	}
}

// ensureScratch makes sure the shared GPU scratchpad buffer holds at least
// needBytes. CryptoNight, Argon2 and later kernels reuse it with their own
// layouts, so switching algorithms does not keep several large buffers alive.
func (st *cudaState) ensureScratch(needBytes uint64) error {
	if st.cnScratch != 0 && st.cnScratchCap >= needBytes {
		return nil
	}
	st.releaseScratch()
	var free, total C.ulonglong
	if code := int(C.cuda_mem_info(&free, &total)); code != 0 {
		return cudaErr("cuMemGetInfo", code)
	}
	if uint64(free) < needBytes+(64<<20) {
		return fmt.Errorf("need %d MiB of GPU scratchpad, free %d MiB",
			needBytes>>20, uint64(free)>>20)
	}
	var scratch C.ulonglong
	if code := int(C.cuda_mem_alloc(&scratch, C.ulonglong(needBytes))); code != 0 {
		return cudaErr("cuMemAlloc scratch", code)
	}
	st.cnScratch = uint64(scratch)
	st.cnScratchCap = needBytes
	return nil
}

func (st *cudaState) ensureCNBuffers(memBytes, batch int) error {
	if batch <= 0 {
		return errors.New("CryptoNight CUDA batch size is zero")
	}
	needScratch := uint64(batch) * uint64(memBytes)
	if st.cnStatesCap < batch || st.cnStates == 0 {
		if st.cnStates != 0 {
			C.cuda_mem_free(C.ulonglong(st.cnStates))
			st.cnStates = 0
			st.cnStatesCap = 0
		}
		const maxCNBatch = 4096
		statesFor := batch
		if statesFor < maxCNBatch {
			statesFor = maxCNBatch
		}
		stateBytes := uint64(statesFor) * 25 * 8
		var states C.ulonglong
		if code := int(C.cuda_mem_alloc(&states, C.ulonglong(stateBytes))); code != 0 {
			return cudaErr("cuMemAlloc cn states", code)
		}
		st.cnStates = uint64(states)
		st.cnStatesCap = statesFor
	}
	if err := st.ensureScratch(needScratch); err != nil {
		return err
	}
	return nil
}

func (st *cudaState) cnHashBatch(blob []byte, algo string, height uint64, count int, nonceOffset int, out []byte) error {
	if len(blob) == 0 || len(blob) > 4096 {
		return fmt.Errorf("cn blob length %d out of range", len(blob))
	}
	p, generic := cnGPUParamsFor(algo)
	if !generic {
		return fmt.Errorf("no CUDA kernel for %s", algo)
	}
	batch := cnBatchForMem(st.freeMiB, p.memBytes, st.smCount, st.cnOccBlocks)
	if count <= 0 || count > batch {
		return fmt.Errorf("cn batch %d out of range (max %d)", count, batch)
	}
	if len(out) < count*32 {
		return fmt.Errorf("cn output buffer %d < %d", len(out), count*32)
	}
	if err := st.ensureCNBuffers(p.memBytes, count); err != nil {
		return err
	}
	if code := int(C.cuda_memcpy_htod(C.ulonglong(st.cnBlobPtr), unsafe.Pointer(&blob[0]), C.ulonglong(len(blob)))); code != 0 {
		return cudaErr("cuMemcpyHtoD cn blob", code)
	}
	nonceBase := uint32(0)
	cOff := -1
	if nonceOffset >= 0 {
		if nonceOffset+4 > len(blob) {
			return fmt.Errorf("cn nonce offset %d out of blob %d", nonceOffset, len(blob))
		}
		nonceBase = binary.LittleEndian.Uint32(blob[nonceOffset:])
		cOff = nonceOffset
	}
	const block = 64
	grid := (count + block - 1) / block
	isGeneric := algo != cnGPUAlgo && algo != cnCCXAlgo
	var fn unsafe.Pointer
	switch algo {
	case cnGPUAlgo:
		fn = st.fnCNGPU
	case cnCCXAlgo:
		fn = st.fnCNCCX
	default:
		fn = st.fnCNVariant
	}
	if fn == nil {
		return fmt.Errorf("CUDA kernel for %s not loaded", algo)
	}
	if isGeneric {
		progPtr := uint64(0)
		if p.randMath {
			if !st.cnRandSet || st.cnRandHeight != height {
				prog := cnV4RandomMathInit(height)
				if code := int(C.cuda_memcpy_htod(C.ulonglong(st.cnRandProgPtr), unsafe.Pointer(&prog[0]), C.ulonglong(len(prog)*4))); code != 0 {
					return cudaErr("cuMemcpyHtoD cn rand program", code)
				}
				st.cnRandHeight = height
				st.cnRandSet = true
			}
			progPtr = st.cnRandProgPtr
		}
		if code := int(C.cuda_launch_cn_variant(fn, C.uint(grid), C.uint(block),
			C.ulonglong(st.cnBlobPtr), C.uint(len(blob)), C.int(cOff), C.uint(nonceBase),
			C.uint(count), C.uint(p.flags()), C.uint(p.iterations), C.uint(p.maskBytes),
			C.uint(p.memBytes/8), C.ulonglong(progPtr), C.ulonglong(st.cnTablesPtr),
			C.ulonglong(st.cnScratch), C.ulonglong(st.cnStates), C.int(0))); code != 0 {
			return cudaErr("cuLaunchKernel "+algo, code)
		}
	} else {
		if code := int(C.cuda_launch_cn(fn, C.uint(grid), C.uint(block),
			C.ulonglong(st.cnBlobPtr), C.uint(len(blob)), C.int(cOff), C.uint(nonceBase),
			C.uint(count), C.ulonglong(st.cnTablesPtr), C.ulonglong(st.cnScratch),
			C.ulonglong(st.cnStates))); code != 0 {
			return cudaErr("cuLaunchKernel "+algo, code)
		}
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		return cudaErr("cuCtxSynchronize "+algo, code)
	}
	stateBytes := count * 25 * 8
	if cap(st.cnHost) < stateBytes {
		st.cnHost = make([]byte, stateBytes)
	} else {
		st.cnHost = st.cnHost[:stateBytes]
	}
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&st.cnHost[0]), C.ulonglong(st.cnStates), C.ulonglong(stateBytes))); code != 0 {
		return cudaErr("cuMemcpyDtoH cn states", code)
	}
	var state [25]uint64
	for i := 0; i < count; i++ {
		raw := st.cnHost[i*200 : (i+1)*200]
		for j := 0; j < 25; j++ {
			state[j] = binary.LittleEndian.Uint64(raw[j*8:])
		}
		if algo == cnGPUAlgo {
			// cn/gpu returns the first four state words directly.
			for j := 0; j < 4; j++ {
				binary.LittleEndian.PutUint64(out[i*32+j*8:], state[j])
			}
			continue
		}
		sum := cnFinalHash(&state)
		copy(out[i*32:(i+1)*32], sum)
	}
	return nil
}

func gpuCNBatchHash(blob []byte, algo string, height uint64, count int, nonceOffset int, out []byte) bool {
	if !gpuOn.Load() || !gpuCNReadyOn.Load() {
		return false
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	st := gpuState
	if st == nil || st.cnFailed {
		return false
	}
	if err := st.cnHashBatch(blob, algo, height, count, nonceOffset, out); err != nil {
		st.cnFailed = true
		st.cnErr = err
		gpuCNReadyOn.Store(false)
		loggo.Warn("CUDA CryptoNight disabled: %v (falling back to CPU)", err)
		return false
	}
	return true
}

func gpuArgon2Ready() bool { return gpuArgon2ReadyOn.Load() }

func argon2BatchForMem(freeMiB uint64, memoryKiB uint32) int {
	for _, batch := range []int{8192, 4096, 2048, 1024, 512, 256} {
		needMiB := (uint64(batch)*uint64(memoryKiB) + 1023) >> 10
		if freeMiB >= needMiB+1024 {
			return batch
		}
	}
	return 0
}

// gpuArgon2Batch returns the nonce count per GPU batch for an Argon2
// algorithm, sized so its memory blocks fit next to a 1 GiB safety margin.
func gpuArgon2Batch(algo string) int {
	if !gpuArgon2ReadyOn.Load() {
		return 0
	}
	p, ok := argon2Variants[algo]
	if !ok {
		return 0
	}
	gpuMu.Lock()
	st := gpuState
	var freeMiB uint64
	if st != nil {
		freeMiB = st.freeMiB
	}
	gpuMu.Unlock()
	if st == nil {
		return 0
	}
	return argon2BatchForMem(freeMiB, p.memory)
}

func (st *cudaState) loadArgon2Module() error {
	arch := fmt.Sprintf("%d%d", st.major, st.minor)
	var ptx []byte
	source := ""
	if os.Getenv("CPUMINER_CUDA_NO_NVRTC") == "" {
		for _, lib := range nvrtcLibraryCandidates() {
			p, logMsg, code := nvrtcCompile(lib, argon2Source, arch)
			if code == 0 && len(p) > 0 {
				ptx = p
				source = fmt.Sprintf("NVRTC %s compute_%s", filepath.Base(lib), arch)
				break
			}
			loggo.Debug("CUDA Argon2 NVRTC %s compute_%s failed (code %d): %s", lib, arch, code, strings.TrimSpace(logMsg))
		}
	}
	if len(ptx) == 0 {
		ptx = argon2PTX
		source = "embedded PTX"
	}
	buf := append(append([]byte{}, ptx...), 0)
	var module unsafe.Pointer
	if code := int(C.cuda_module_load(unsafe.Pointer(&buf[0]), &module)); code != 0 {
		return fmt.Errorf("load Argon2 CUDA module from %s: %v", source, cudaErr("cuModuleLoadDataEx", code))
	}
	cName := C.CString("argon2_hash")
	defer C.free(unsafe.Pointer(cName))
	var fn unsafe.Pointer
	if code := int(C.cuda_module_function(module, cName, &fn)); code != 0 {
		return fmt.Errorf("find kernel argon2_hash: %v", cudaErr("cuModuleGetFunction", code))
	}
	st.argon2Module = module
	st.fnArgon2 = fn
	st.argon2Source = source
	return nil
}

func (st *cudaState) argon2HashBatch(blob []byte, algo string, count int, nonceOffset int, out []byte) error {
	if len(blob) == 0 || len(blob) > 4096 {
		return fmt.Errorf("argon2 blob length %d out of range", len(blob))
	}
	p, ok := argon2Variants[algo]
	if !ok {
		return fmt.Errorf("no CUDA kernel for %s", algo)
	}
	batch := argon2BatchForMem(st.freeMiB, p.memory)
	if count <= 0 || count > batch {
		return fmt.Errorf("argon2 batch %d out of range (max %d)", count, batch)
	}
	if len(out) < count*32 {
		return fmt.Errorf("argon2 output buffer %d < %d", len(out), count*32)
	}
	if st.fnArgon2 == nil {
		if err := st.loadArgon2Module(); err != nil {
			return err
		}
	}
	if err := st.ensureScratch(uint64(count) * uint64(p.memory) * 1024); err != nil {
		return err
	}
	if code := int(C.cuda_memcpy_htod(C.ulonglong(st.cnBlobPtr), unsafe.Pointer(&blob[0]), C.ulonglong(len(blob)))); code != 0 {
		return cudaErr("cuMemcpyHtoD argon2 blob", code)
	}
	nonceBase := uint32(0)
	cOff := -1
	if nonceOffset >= 0 {
		if nonceOffset+4 > len(blob) {
			return fmt.Errorf("argon2 nonce offset %d out of blob %d", nonceOffset, len(blob))
		}
		nonceBase = binary.LittleEndian.Uint32(blob[nonceOffset:])
		cOff = nonceOffset
	}
	const block = 32
	grid := (count + block - 1) / block
	if code := int(C.cuda_launch_argon2(st.fnArgon2, C.uint(grid), C.uint(block),
		C.ulonglong(st.cnBlobPtr), C.uint(len(blob)), C.int(cOff), C.uint(nonceBase),
		C.uint(count), C.uint(p.time), C.uint(p.memory), C.ulonglong(st.cnScratch),
		C.ulonglong(st.outBufPtr))); code != 0 {
		return cudaErr("cuLaunchKernel argon2_hash", code)
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		return cudaErr("cuCtxSynchronize argon2_hash", code)
	}
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&out[0]), C.ulonglong(st.outBufPtr), C.ulonglong(count*32))); code != 0 {
		return cudaErr("cuMemcpyDtoH argon2 out", code)
	}
	return nil
}

func gpuArgon2BatchHash(blob []byte, algo string, count int, nonceOffset int, out []byte) bool {
	if !gpuOn.Load() || !gpuArgon2ReadyOn.Load() {
		return false
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	st := gpuState
	if st == nil || st.argon2Failed {
		return false
	}
	if err := st.argon2HashBatch(blob, algo, count, nonceOffset, out); err != nil {
		st.argon2Failed = true
		st.argon2Err = err
		gpuArgon2ReadyOn.Store(false)
		loggo.Warn("CUDA Argon2 disabled: %v (falling back to CPU)", err)
		return false
	}
	return true
}

func gpuAstroBWTReady() bool { return gpuAstroBWTReadyOn.Load() }

// astrobwtScratchPerHash is AB_SCRATCH_BYTES from astrobwt_cuda.cu: the stage
// buffer plus two index arrays for the largest possible stage 2.
const astrobwtScratchPerHash = 10762752

func astrobwtBatchForMem(freeMiB uint64) int {
	for _, batch := range []int{512, 256, 128, 64, 32, 16, 8, 4, 2, 1} {
		needMiB := (uint64(batch)*astrobwtScratchPerHash + (1 << 20) - 1) >> 20
		if freeMiB >= needMiB+1024 {
			return batch
		}
	}
	return 0
}

func gpuAstroBWTBatch() int {
	if !gpuAstroBWTReadyOn.Load() {
		return 0
	}
	gpuMu.Lock()
	st := gpuState
	var freeMiB uint64
	if st != nil {
		freeMiB = st.freeMiB
	}
	gpuMu.Unlock()
	if st == nil {
		return 0
	}
	return astrobwtBatchForMem(freeMiB)
}

func (st *cudaState) loadAstroBWTModule() error {
	arch := fmt.Sprintf("%d%d", st.major, st.minor)
	var ptx []byte
	source := ""
	if os.Getenv("CPUMINER_CUDA_NO_NVRTC") == "" {
		for _, lib := range nvrtcLibraryCandidates() {
			p, logMsg, code := nvrtcCompile(lib, astrobwtSource, arch)
			if code == 0 && len(p) > 0 {
				ptx = p
				source = fmt.Sprintf("NVRTC %s compute_%s", filepath.Base(lib), arch)
				break
			}
			loggo.Debug("CUDA AstroBWT NVRTC %s compute_%s failed (code %d): %s", lib, arch, code, strings.TrimSpace(logMsg))
		}
	}
	if len(ptx) == 0 {
		ptx = astrobwtPTX
		source = "embedded PTX"
	}
	buf := append(append([]byte{}, ptx...), 0)
	var module unsafe.Pointer
	if code := int(C.cuda_module_load(unsafe.Pointer(&buf[0]), &module)); code != 0 {
		return fmt.Errorf("load AstroBWT CUDA module from %s: %v", source, cudaErr("cuModuleLoadDataEx", code))
	}
	cName := C.CString("astrobwt_hash")
	defer C.free(unsafe.Pointer(cName))
	var fn unsafe.Pointer
	if code := int(C.cuda_module_function(module, cName, &fn)); code != 0 {
		return fmt.Errorf("find kernel astrobwt_hash: %v", cudaErr("cuModuleGetFunction", code))
	}
	st.astroModule = module
	st.fnAstro = fn
	st.astroSource = source
	return nil
}

func (st *cudaState) astroHashBatch(blob []byte, count int, nonceOffset int, out []byte) error {
	if len(blob) == 0 || len(blob) > 4096 {
		return fmt.Errorf("astrobwt blob length %d out of range", len(blob))
	}
	batch := astrobwtBatchForMem(st.freeMiB)
	if count <= 0 || count > batch {
		return fmt.Errorf("astrobwt batch %d out of range (max %d)", count, batch)
	}
	if len(out) < count*32 {
		return fmt.Errorf("astrobwt output buffer %d < %d", len(out), count*32)
	}
	if st.fnAstro == nil {
		if err := st.loadAstroBWTModule(); err != nil {
			return err
		}
	}
	if err := st.ensureScratch(uint64(count) * astrobwtScratchPerHash); err != nil {
		return err
	}
	if code := int(C.cuda_memcpy_htod(C.ulonglong(st.cnBlobPtr), unsafe.Pointer(&blob[0]), C.ulonglong(len(blob)))); code != 0 {
		return cudaErr("cuMemcpyHtoD astrobwt blob", code)
	}
	nonceBase := uint32(0)
	cOff := -1
	if nonceOffset >= 0 {
		if nonceOffset+4 > len(blob) {
			return fmt.Errorf("astrobwt nonce offset %d out of blob %d", nonceOffset, len(blob))
		}
		nonceBase = binary.LittleEndian.Uint32(blob[nonceOffset:])
		cOff = nonceOffset
	}
	if code := int(C.cuda_launch_astrobwt(st.fnAstro, C.uint(count), C.uint(256),
		C.ulonglong(st.cnBlobPtr), C.uint(len(blob)), C.int(cOff), C.uint(nonceBase),
		C.uint(count), C.ulonglong(st.cnScratch), C.ulonglong(st.outBufPtr))); code != 0 {
		return cudaErr("cuLaunchKernel astrobwt_hash", code)
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		return cudaErr("cuCtxSynchronize astrobwt_hash", code)
	}
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&out[0]), C.ulonglong(st.outBufPtr), C.ulonglong(count*32))); code != 0 {
		return cudaErr("cuMemcpyDtoH astrobwt out", code)
	}
	return nil
}

func gpuAstroBWTBatchHash(blob []byte, count int, nonceOffset int, out []byte) bool {
	if !gpuOn.Load() || !gpuAstroBWTReadyOn.Load() {
		return false
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	st := gpuState
	if st == nil || st.astroFailed {
		return false
	}
	if err := st.astroHashBatch(blob, count, nonceOffset, out); err != nil {
		st.astroFailed = true
		st.astroErr = err
		gpuAstroBWTReadyOn.Store(false)
		loggo.Warn("CUDA AstroBWT disabled: %v (falling back to CPU)", err)
		return false
	}
	return true
}

// gpuVerusReady reports whether the VerusHash CUDA kernel can be used.
func gpuVerusReady() bool { return gpuVerusReadyOn.Load() }

// verusScratchPerHash is VH_SCRATCH_BYTES from verushash_cuda.cu: the 8832-byte
// CLHash key plus 640 bytes of keyed Haraka round constants per hash.
const verusScratchPerHash = 9472

func verusBatchForMem(freeMiB uint64) int {
	for _, batch := range []int{4096, 2048, 1024, 512, 256} {
		needMiB := (uint64(batch)*verusScratchPerHash + (1 << 20) - 1) >> 20
		if freeMiB >= needMiB+1024 {
			return batch
		}
	}
	return 0
}

// gpuVerusBatch returns the nonce count per GPU batch for VerusHash, sized so
// the per-hash key workspaces fit next to a 1 GiB safety margin.
func gpuVerusBatch() int {
	if !gpuVerusReadyOn.Load() {
		return 0
	}
	gpuMu.Lock()
	st := gpuState
	var freeMiB uint64
	if st != nil {
		freeMiB = st.freeMiB
	}
	gpuMu.Unlock()
	if st == nil {
		return 0
	}
	return verusBatchForMem(freeMiB)
}

func (st *cudaState) loadVerusModule() error {
	arch := fmt.Sprintf("%d%d", st.major, st.minor)
	var ptx []byte
	source := ""
	if os.Getenv("CPUMINER_CUDA_NO_NVRTC") == "" {
		for _, lib := range nvrtcLibraryCandidates() {
			p, logMsg, code := nvrtcCompile(lib, verushashSource, arch)
			if code == 0 && len(p) > 0 {
				ptx = p
				source = fmt.Sprintf("NVRTC %s compute_%s", filepath.Base(lib), arch)
				break
			}
			loggo.Debug("CUDA VerusHash NVRTC %s compute_%s failed (code %d): %s", lib, arch, code, strings.TrimSpace(logMsg))
		}
	}
	if len(ptx) == 0 {
		ptx = verushashPTX
		source = "embedded PTX"
	}
	buf := append(append([]byte{}, ptx...), 0)
	var module unsafe.Pointer
	if code := int(C.cuda_module_load(unsafe.Pointer(&buf[0]), &module)); code != 0 {
		return fmt.Errorf("load VerusHash CUDA module from %s: %v", source, cudaErr("cuModuleLoadDataEx", code))
	}
	cName := C.CString("verushash_hash")
	defer C.free(unsafe.Pointer(cName))
	var fn unsafe.Pointer
	if code := int(C.cuda_module_function(module, cName, &fn)); code != 0 {
		return fmt.Errorf("find kernel verushash_hash: %v", cudaErr("cuModuleGetFunction", code))
	}
	tab := cnBuildTables()[:1024]
	var te C.ulonglong
	if code := int(C.cuda_mem_alloc(&te, C.ulonglong(len(tab)*4))); code != 0 {
		return cudaErr("cuMemAlloc verushash tables", code)
	}
	if code := int(C.cuda_memcpy_htod(te, unsafe.Pointer(&tab[0]), C.ulonglong(len(tab)*4))); code != 0 {
		C.cuda_mem_free(te)
		return cudaErr("cuMemcpyHtoD verushash tables", code)
	}
	rc := make([]byte, 0, len(harakaRC)*16)
	for i := range harakaRC {
		rc = append(rc, harakaRC[i][:]...)
	}
	var rcp C.ulonglong
	if code := int(C.cuda_mem_alloc(&rcp, C.ulonglong(len(rc)))); code != 0 {
		C.cuda_mem_free(te)
		return cudaErr("cuMemAlloc verushash rc", code)
	}
	if code := int(C.cuda_memcpy_htod(rcp, unsafe.Pointer(&rc[0]), C.ulonglong(len(rc)))); code != 0 {
		C.cuda_mem_free(te)
		C.cuda_mem_free(rcp)
		return cudaErr("cuMemcpyHtoD verushash rc", code)
	}
	st.verusModule = module
	st.fnVerus = fn
	st.verusSource = source
	st.verusTEPtr = uint64(te)
	st.verusRCPtr = uint64(rcp)
	return nil
}

func (st *cudaState) verusHashBatch(blob []byte, count int, nonceOffset int, v23 bool, out []byte) error {
	if len(blob) == 0 || len(blob) > 4096 {
		return fmt.Errorf("verushash blob length %d out of range", len(blob))
	}
	batch := verusBatchForMem(st.freeMiB)
	if count <= 0 || count > batch {
		return fmt.Errorf("verushash batch %d out of range (max %d)", count, batch)
	}
	if len(out) < count*32 {
		return fmt.Errorf("verushash output buffer %d < %d", len(out), count*32)
	}
	if st.fnVerus == nil {
		if err := st.loadVerusModule(); err != nil {
			return err
		}
	}
	if err := st.ensureScratch(uint64(count) * verusScratchPerHash); err != nil {
		return err
	}
	if code := int(C.cuda_memcpy_htod(C.ulonglong(st.cnBlobPtr), unsafe.Pointer(&blob[0]), C.ulonglong(len(blob)))); code != 0 {
		return cudaErr("cuMemcpyHtoD verushash blob", code)
	}
	nonceBase := uint32(0)
	cOff := -1
	if nonceOffset >= 0 {
		if nonceOffset+4 > len(blob) {
			return fmt.Errorf("verushash nonce offset %d out of blob %d", nonceOffset, len(blob))
		}
		nonceBase = binary.LittleEndian.Uint32(blob[nonceOffset:])
		cOff = nonceOffset
	}
	const block = 64
	grid := (count + block - 1) / block
	v23i := 0
	if v23 {
		v23i = 1
	}
	if code := int(C.cuda_launch_verushash(st.fnVerus, C.uint(grid), C.uint(block),
		C.ulonglong(st.cnBlobPtr), C.uint(len(blob)), C.int(cOff), C.uint(nonceBase),
		C.uint(count), C.int(v23i), C.ulonglong(st.verusTEPtr), C.ulonglong(st.verusRCPtr),
		C.ulonglong(st.cnScratch), C.ulonglong(st.outBufPtr))); code != 0 {
		return cudaErr("cuLaunchKernel verushash_hash", code)
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		return cudaErr("cuCtxSynchronize verushash_hash", code)
	}
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&out[0]), C.ulonglong(st.outBufPtr), C.ulonglong(count*32))); code != 0 {
		return cudaErr("cuMemcpyDtoH verushash out", code)
	}
	return nil
}

func gpuVerusBatchHash(blob []byte, count int, nonceOffset int, out []byte) bool {
	if !gpuOn.Load() || !gpuVerusReadyOn.Load() {
		return false
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	st := gpuState
	if st == nil || st.verusFailed {
		return false
	}
	prepared, v23 := verusPrepareBlob(blob)
	if err := st.verusHashBatch(prepared, count, nonceOffset, v23, out); err != nil {
		st.verusFailed = true
		st.verusErr = err
		gpuVerusReadyOn.Store(false)
		loggo.Warn("CUDA VerusHash disabled: %v (falling back to CPU)", err)
		return false
	}
	return true
}

// gpuYespowerReady reports whether the yespower/yescrypt CUDA kernel can be used.
func gpuYespowerReady() bool { return gpuYespowerReadyOn.Load() }

// yespowerScratchBytes is the per-hash workspace of yespower_hash: the S-box
// slices, the b and x blocks (128*r bytes each) and the N*r*128-byte V array.
func yespowerScratchBytes(v yespowerVariant) uint64 {
	sliceBytes := uint64(1024) * 4
	slices := 2
	if v.version != yespower05 {
		sliceBytes = uint64(8192) * 4
		slices = 3
	}
	bBytes := uint64(128) * uint64(v.r)
	return uint64(slices)*sliceBytes + 2*bBytes + uint64(v.n)*bBytes
}

func yespowerBatchForMem(freeMiB uint64, v yespowerVariant) int {
	perHash := yespowerScratchBytes(v)
	if perHash == 0 {
		return 0
	}
	const marginMiB = uint64(1024)
	if freeMiB <= marginMiB {
		return 0
	}
	avail := (freeMiB - marginMiB) << 20
	batch := avail / perHash
	if batch > 4096 {
		batch = 4096
	}
	return int(batch)
}

// gpuYespowerBatch returns the nonce count per GPU batch for a yespower or
// yescrypt variant, sized so its per-hash workspaces fit next to a 1.5 GiB
// safety margin.
func gpuYespowerBatch(algo string) int {
	if !gpuYespowerReadyOn.Load() {
		return 0
	}
	v, ok := yespowerVariants[algo]
	if !ok {
		return 0
	}
	gpuMu.Lock()
	st := gpuState
	var freeMiB uint64
	if st != nil {
		freeMiB = st.freeMiB
	}
	gpuMu.Unlock()
	if st == nil {
		return 0
	}
	return yespowerBatchForMem(freeMiB, v)
}

func (st *cudaState) loadYespowerModule() error {
	arch := fmt.Sprintf("%d%d", st.major, st.minor)
	var ptx []byte
	source := ""
	if os.Getenv("CPUMINER_CUDA_NO_NVRTC") == "" {
		for _, lib := range nvrtcLibraryCandidates() {
			p, logMsg, code := nvrtcCompile(lib, yespowerSource, arch)
			if code == 0 && len(p) > 0 {
				ptx = p
				source = fmt.Sprintf("NVRTC %s compute_%s", filepath.Base(lib), arch)
				break
			}
			loggo.Debug("CUDA yespower NVRTC %s compute_%s failed (code %d): %s", lib, arch, code, strings.TrimSpace(logMsg))
		}
	}
	if len(ptx) == 0 {
		ptx = yespowerPTX
		source = "embedded PTX"
	}
	buf := append(append([]byte{}, ptx...), 0)
	var module unsafe.Pointer
	if code := int(C.cuda_module_load(unsafe.Pointer(&buf[0]), &module)); code != 0 {
		return fmt.Errorf("load yespower CUDA module from %s: %v", source, cudaErr("cuModuleLoadDataEx", code))
	}
	cName := C.CString("yespower_hash")
	defer C.free(unsafe.Pointer(cName))
	var fn unsafe.Pointer
	if code := int(C.cuda_module_function(module, cName, &fn)); code != 0 {
		return fmt.Errorf("find kernel yespower_hash: %v", cudaErr("cuModuleGetFunction", code))
	}
	var pers C.ulonglong
	if code := int(C.cuda_mem_alloc(&pers, C.ulonglong(256))); code != 0 {
		return cudaErr("cuMemAlloc yespower pers", code)
	}
	st.yespowerModule = module
	st.fnYespower = fn
	st.yespowerSource = source
	st.yespowerPersPtr = uint64(pers)
	return nil
}

func (st *cudaState) yespowerHashBatch(blob []byte, algo string, count int, nonceOffset int, out []byte) error {
	if len(blob) == 0 || len(blob) > 4096 {
		return fmt.Errorf("yespower blob length %d out of range", len(blob))
	}
	v, ok := yespowerVariants[algo]
	if !ok {
		return fmt.Errorf("no CUDA kernel for %s", algo)
	}
	batch := yespowerBatchForMem(st.freeMiB, v)
	if count <= 0 || count > batch {
		return fmt.Errorf("yespower batch %d out of range (max %d)", count, batch)
	}
	if len(out) < count*32 {
		return fmt.Errorf("yespower output buffer %d < %d", len(out), count*32)
	}
	if st.fnYespower == nil {
		if err := st.loadYespowerModule(); err != nil {
			return err
		}
	}
	if err := st.ensureScratch(uint64(count) * yespowerScratchBytes(v)); err != nil {
		return err
	}
	if code := int(C.cuda_memcpy_htod(C.ulonglong(st.cnBlobPtr), unsafe.Pointer(&blob[0]), C.ulonglong(len(blob)))); code != 0 {
		return cudaErr("cuMemcpyHtoD yespower blob", code)
	}
	if len(v.pers) > 0 {
		if code := int(C.cuda_memcpy_htod(C.ulonglong(st.yespowerPersPtr), unsafe.Pointer(&v.pers[0]), C.ulonglong(len(v.pers)))); code != 0 {
			return cudaErr("cuMemcpyHtoD yespower pers", code)
		}
	}
	nonceBase := uint32(0)
	cOff := -1
	if nonceOffset >= 0 {
		if nonceOffset+4 > len(blob) {
			return fmt.Errorf("yespower nonce offset %d out of blob %d", nonceOffset, len(blob))
		}
		nonceBase = binary.LittleEndian.Uint32(blob[nonceOffset:])
		cOff = nonceOffset
	}
	persFromInput := 0
	if v.persFromInput {
		persFromInput = 1
	}
	block := 32
	if count < 480 {
		block = 16
	}
	grid := (count + block - 1) / block
	if code := int(C.cuda_launch_yespower(st.fnYespower, C.uint(grid), C.uint(block),
		C.ulonglong(st.cnBlobPtr), C.uint(len(blob)), C.int(cOff), C.uint(nonceBase),
		C.uint(count), C.ulonglong(st.yespowerPersPtr), C.uint(len(v.pers)),
		C.int(persFromInput), C.int(v.version), C.uint(v.n), C.uint(v.r),
		C.ulonglong(st.cnScratch), C.ulonglong(st.outBufPtr))); code != 0 {
		return cudaErr("cuLaunchKernel yespower_hash", code)
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		return cudaErr("cuCtxSynchronize yespower_hash", code)
	}
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&out[0]), C.ulonglong(st.outBufPtr), C.ulonglong(count*32))); code != 0 {
		return cudaErr("cuMemcpyDtoH yespower out", code)
	}
	return nil
}

func gpuYespowerBatchHash(blob []byte, algo string, count int, nonceOffset int, out []byte) bool {
	if !gpuOn.Load() || !gpuYespowerReadyOn.Load() {
		return false
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	st := gpuState
	if st == nil || st.yespowerFailed {
		return false
	}
	if err := st.yespowerHashBatch(blob, algo, count, nonceOffset, out); err != nil {
		st.yespowerFailed = true
		st.yespowerErr = err
		gpuYespowerReadyOn.Store(false)
		loggo.Warn("CUDA yespower disabled: %v (falling back to CPU)", err)
		return false
	}
	return true
}

// gpuGhostRiderReady reports whether the GhostRider CUDA kernels can be used.
func gpuGhostRiderReady() bool { return gpuGhostRiderReadyOn.Load() }

// grCNMemBytes is the largest GhostRider CryptoNight scratchpad (cn/gr-fast).
const grCNMemBytes = 2 << 20

func ghostriderBatchForMem(freeMiB uint64) int {
	for _, batch := range []int{1024, 512, 256, 128, 64, 32, 16, 8, 4, 2, 1} {
		needMiB := uint64(batch) * uint64(grCNMemBytes>>20)
		if freeMiB >= needMiB+1024 {
			return batch
		}
	}
	return 0
}

// gpuGhostRiderBatch returns the nonce count per GPU batch for GhostRider,
// sized for the largest CryptoNight scratchpad plus the ring buffer.
func gpuGhostRiderBatch() int {
	if !gpuGhostRiderReadyOn.Load() {
		return 0
	}
	gpuMu.Lock()
	st := gpuState
	var freeMiB uint64
	if st != nil {
		freeMiB = st.freeMiB
	}
	gpuMu.Unlock()
	if st == nil {
		return 0
	}
	return ghostriderBatchForMem(freeMiB)
}

func (st *cudaState) loadGhostRiderModule() error {
	arch := fmt.Sprintf("%d%d", st.major, st.minor)
	var ptx []byte
	source := ""
	if os.Getenv("CPUMINER_CUDA_NO_NVRTC") == "" {
		for _, lib := range nvrtcLibraryCandidates() {
			p, logMsg, code := nvrtcCompile(lib, ghostriderSource, arch)
			if code == 0 && len(p) > 0 {
				ptx = p
				source = fmt.Sprintf("NVRTC %s compute_%s", filepath.Base(lib), arch)
				break
			}
			loggo.Debug("CUDA GhostRider NVRTC %s compute_%s failed (code %d): %s", lib, arch, code, strings.TrimSpace(logMsg))
		}
	}
	if len(ptx) == 0 {
		ptx = ghostriderPTX
		source = "embedded PTX"
	}
	buf := append(append([]byte{}, ptx...), 0)
	var module unsafe.Pointer
	if code := int(C.cuda_module_load(unsafe.Pointer(&buf[0]), &module)); code != 0 {
		return fmt.Errorf("load GhostRider CUDA module from %s: %v", source, cudaErr("cuModuleLoadDataEx", code))
	}
	cName := C.CString("ghostrider_core")
	defer C.free(unsafe.Pointer(cName))
	var fn unsafe.Pointer
	if code := int(C.cuda_module_function(module, cName, &fn)); code != 0 {
		return fmt.Errorf("find kernel ghostrider_core: %v", cudaErr("cuModuleGetFunction", code))
	}
	st.grModule = module
	st.fnGRCore = fn
	st.grSource = source
	return nil
}

// cnPerSlotRound runs one GhostRider CryptoNight round over count separate
// 64-byte inputs stored in ring[inSlot] and writes the 32-byte results (zero
// padded to 64 bytes) into ring[outSlot].
func (st *cudaState) cnPerSlotRound(ring uint64, inSlot, outSlot int, algo string, count int) error {
	p, generic := cnGPUParamsFor(algo)
	if !generic || st.fnCNVariant == nil {
		return fmt.Errorf("CUDA kernel for %s not loaded", algo)
	}
	const block = 64
	grid := (count + block - 1) / block
	blobPtr := ring + uint64(inSlot)*uint64(count)*64
	if code := int(C.cuda_launch_cn_variant(st.fnCNVariant, C.uint(grid), C.uint(block),
		C.ulonglong(blobPtr), C.uint(64), C.int(-1), C.uint(0),
		C.uint(count), C.uint(p.flags()), C.uint(p.iterations), C.uint(p.maskBytes),
		C.uint(p.memBytes/8), C.ulonglong(0), C.ulonglong(st.cnTablesPtr),
		C.ulonglong(st.cnScratch), C.ulonglong(st.cnStates), C.int(1))); code != 0 {
		return cudaErr("cuLaunchKernel "+algo, code)
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		return cudaErr("cuCtxSynchronize "+algo, code)
	}
	stateBytes := count * 25 * 8
	if cap(st.cnHost) < stateBytes {
		st.cnHost = make([]byte, stateBytes)
	} else {
		st.cnHost = st.cnHost[:stateBytes]
	}
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&st.cnHost[0]), C.ulonglong(st.cnStates), C.ulonglong(stateBytes))); code != 0 {
		return cudaErr("cuMemcpyDtoH cn states", code)
	}
	hostRing := make([]byte, count*64)
	var state [25]uint64
	for i := 0; i < count; i++ {
		raw := st.cnHost[i*200 : (i+1)*200]
		for j := 0; j < 25; j++ {
			state[j] = binary.LittleEndian.Uint64(raw[j*8:])
		}
		sum := cnFinalHash(&state)
		copy(hostRing[i*64:i*64+32], sum)
	}
	dst := ring + uint64(outSlot)*uint64(count)*64
	if code := int(C.cuda_memcpy_htod(C.ulonglong(dst), unsafe.Pointer(&hostRing[0]), C.ulonglong(len(hostRing)))); code != 0 {
		return cudaErr("cuMemcpyHtoD gr ring", code)
	}
	return nil
}

func (st *cudaState) ghostriderHashBatch(blob []byte, count int, nonceOffset int, out []byte) error {
	if len(blob) != 80 {
		return fmt.Errorf("ghostrider blob length %d != 80", len(blob))
	}
	batch := ghostriderBatchForMem(st.freeMiB)
	if count <= 0 || count > batch {
		return fmt.Errorf("ghostrider batch %d out of range (max %d)", count, batch)
	}
	if len(out) < count*32 {
		return fmt.Errorf("ghostrider output buffer %d < %d", len(out), count*32)
	}
	if st.fnGRCore == nil {
		if err := st.loadGhostRiderModule(); err != nil {
			return err
		}
	}
	if err := st.ensureCNBuffers(grCNMemBytes, count); err != nil {
		return err
	}
	if st.fnCNVariant == nil {
		return errors.New("CUDA CryptoNight variant kernel not loaded")
	}
	if st.grRingCap < count {
		if st.grRing != 0 {
			C.cuda_mem_free(C.ulonglong(st.grRing))
			st.grRing = 0
			st.grRingCap = 0
		}
		var ring C.ulonglong
		if code := int(C.cuda_mem_alloc(&ring, C.ulonglong(count*18*64))); code != 0 {
			return cudaErr("cuMemAlloc gr ring", code)
		}
		st.grRing = uint64(ring)
		st.grRingCap = count
	}
	if code := int(C.cuda_memcpy_htod(C.ulonglong(st.cnBlobPtr), unsafe.Pointer(&blob[0]), C.ulonglong(80))); code != 0 {
		return cudaErr("cuMemcpyHtoD gr blob", code)
	}
	nonceBase := uint32(0)
	cOff := -1
	if nonceOffset >= 0 {
		if nonceOffset+4 > len(blob) {
			return fmt.Errorf("ghostrider nonce offset %d out of blob %d", nonceOffset, len(blob))
		}
		nonceBase = binary.LittleEndian.Uint32(blob[nonceOffset:])
		cOff = nonceOffset
	}
	cnSel, coreSel := grSelect(blob[4:36])
	var corePacked uint64
	for i := 0; i < 15; i++ {
		corePacked |= uint64(coreSel[i]) << uint(4*i)
	}
	launchCore := func(phase int) error {
		const block = 64
		grid := (count + block - 1) / block
		if code := int(C.cuda_launch_ghostrider_core(st.fnGRCore, C.uint(grid), C.uint(block),
			C.ulonglong(st.cnBlobPtr), C.uint(80), C.int(cOff), C.uint(nonceBase),
			C.uint(count), C.int(phase), C.ulonglong(corePacked), C.ulonglong(st.grRing))); code != 0 {
			return cudaErr("cuLaunchKernel ghostrider_core", code)
		}
		return nil
	}
	if err := launchCore(0); err != nil {
		return err
	}
	if err := st.cnPerSlotRound(st.grRing, 4, 5, grCNAlgos[cnSel[0]], count); err != nil {
		return err
	}
	if err := launchCore(1); err != nil {
		return err
	}
	if err := st.cnPerSlotRound(st.grRing, 10, 11, grCNAlgos[cnSel[1]], count); err != nil {
		return err
	}
	if err := launchCore(2); err != nil {
		return err
	}
	if err := st.cnPerSlotRound(st.grRing, 16, 17, grCNAlgos[cnSel[2]], count); err != nil {
		return err
	}
	final := make([]byte, count*64)
	dst := st.grRing + uint64(17)*uint64(count)*64
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&final[0]), C.ulonglong(dst), C.ulonglong(len(final)))); code != 0 {
		return cudaErr("cuMemcpyDtoH gr ring", code)
	}
	for i := 0; i < count; i++ {
		copy(out[i*32:(i+1)*32], final[i*64:i*64+32])
	}
	return nil
}

func gpuGhostRiderBatchHash(blob []byte, count int, nonceOffset int, out []byte) bool {
	if !gpuOn.Load() || !gpuGhostRiderReadyOn.Load() {
		return false
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	st := gpuState
	if st == nil || st.grFailed {
		return false
	}
	if err := st.ghostriderHashBatch(blob, count, nonceOffset, out); err != nil {
		st.grFailed = true
		st.grErr = err
		gpuGhostRiderReadyOn.Store(false)
		loggo.Warn("CUDA GhostRider disabled: %v (falling back to CPU)", err)
		return false
	}
	return true
}

// gpuRandomXReady reports whether the RandomX CUDA kernel can be used.
func gpuRandomXReady() bool { return gpuRandomXReadyOn.Load() }

// rxAESMul multiplies two GF(2) polynomials modulo the AES polynomial.
func rxAESMul(b, c uint32) uint32 {
	i, j := b, c
	var s uint32
	for k := uint32(1); k < 0x100 && j != 0; k <<= 1 {
		if j&k != 0 {
			s ^= i
			j ^= k
		}
		i <<= 1
		if i&0x100 != 0 {
			i ^= 0x11b
		}
	}
	return s
}

// rxAESLUTs builds the same encryption and decryption T-tables go-randomx's
// soft AES uses.
func rxAESLUTs() (enc, dec [1024]uint32) {
	var sbox0, sbox1 [256]byte
	var p, q uint8 = 1, 1
	for {
		if p&0x80 != 0 {
			p ^= (p << 1) ^ 0x1b
		} else {
			p ^= p << 1
		}
		q ^= q << 1
		q ^= q << 2
		q ^= q << 4
		if q&0x80 != 0 {
			q ^= 0x09
		}
		xformed := q ^ bits.RotateLeft8(q, 1) ^ bits.RotateLeft8(q, 2) ^
			bits.RotateLeft8(q, 3) ^ bits.RotateLeft8(q, 4)
		sbox0[p] = xformed ^ 0x63
		if p == 1 {
			break
		}
	}
	sbox0[0] = 0x63
	for i, v := range sbox0 {
		sbox1[v] = byte(i)
	}
	for i := 0; i < 256; i++ {
		s := uint32(sbox0[i])
		s2 := rxAESMul(s, 2)
		s3 := rxAESMul(s, 3)
		w := s2 | s<<8 | s<<16 | s3<<24
		for j := 0; j < 4; j++ {
			enc[j*256+i] = w
			w = bits.RotateLeft32(w, 8)
		}
	}
	for i := 0; i < 256; i++ {
		s := uint32(sbox1[i])
		s9 := rxAESMul(s, 0x9)
		sb := rxAESMul(s, 0xb)
		sd := rxAESMul(s, 0xd)
		se := rxAESMul(s, 0xe)
		w := se | s9<<8 | sd<<16 | sb<<24
		for j := 0; j < 4; j++ {
			dec[j*256+i] = w
			w = bits.RotateLeft32(w, 8)
		}
	}
	return enc, dec
}

func rxKey4x16(input string) [16]uint32 {
	d := blake2b.Sum512([]byte(input))
	var out [16]uint32
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(d[i*4:])
	}
	return out
}

func rxKey2x16(input string) [8]uint32 {
	d := blake2b.Sum256([]byte(input))
	var out [8]uint32
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(d[i*4:])
	}
	return out
}

func rxFreqIndex(freqs []randomx.VMProgramFrequency) []byte {
	out := make([]byte, 256)
	idx := 0
	for _, e := range freqs {
		for k := 0; k < int(e.Frequency); k++ {
			if idx >= len(out) {
				panic("randomx frequency table overflow")
			}
			out[idx] = byte(e.Op)
			idx++
		}
	}
	if idx != len(out) {
		panic("randomx frequency table not filled")
	}
	return out
}

// rxBuildConsts lays out the read-only table blob uploaded once for the
// RandomX CUDA kernel: AES LUTs, AES keys and the V1/WOW frequency tables.
func rxBuildConsts() []byte {
	const constsBytes = 9120
	buf := make([]byte, constsBytes)
	put := func(off int, v uint32) {
		binary.LittleEndian.PutUint32(buf[off:], v)
	}
	enc, dec := rxAESLUTs()
	for i := 0; i < 1024; i++ {
		put(i*4, enc[i])
		put((1024+i)*4, dec[i])
	}
	gen1 := rxKey4x16("RandomX AesGenerator1R keys")
	hash1State := rxKey4x16("RandomX AesHash1R state")
	hash1XKeys := rxKey2x16("RandomX AesHash1R xkeys")
	gen4a := rxKey4x16("RandomX AesGenerator4R keys 0-3")
	gen4b := rxKey4x16("RandomX AesGenerator4R keys 4-7")
	gen4Old := rxKey4x16("RandomX AesGenerator4R keys")
	for i := 0; i < 16; i++ {
		put((2048+i)*4, gen1[i])
		put((2064+i)*4, hash1State[i])
	}
	for i := 0; i < 8; i++ {
		put((2080+i)*4, hash1XKeys[i])
	}
	for k := 0; k < 4; k++ {
		for j := 0; j < 4; j++ {
			put((2088+k*8+j)*4, gen4a[k*4+j])
			put((2088+k*8+4+j)*4, gen4b[k*4+j])
			put((2120+k*8+j)*4, gen4Old[k*4+j])
			put((2120+k*8+4+j)*4, gen4Old[k*4+j])
		}
	}
	copy(buf[8608:8864], rxFreqIndex(randomx.ProgramFrequencyV1))
	copy(buf[8864:9120], rxFreqIndex(randomx.ProgramFrequencyWOW))
	return buf
}

func rxSlotStride(l3, progSize uint32) uint64 {
	return uint64(l3) + uint64(progSize)*16 + 2176
}

// rxDatasetMiB is the full RandomX dataset size (2 GiB base plus 33554368 bytes).
const rxDatasetMiB = 2081

// RandomX kernel launch geometry. Each thread keeps its 256-byte register file
// in shared memory at a 264-byte stride, so a 32-thread block needs 8448 bytes
// of dynamic shared memory.
const (
	rxBlockThreads   = 32
	rxRegStride      = 264
	rxSharedPerBlock = rxBlockThreads * rxRegStride
	rxKernelRegs     = 128
)

// rxOccupancyBlocks estimates how many RandomX blocks fit on one SM from the
// device limits. ptxas reports 128 registers and no static shared memory for
// the kernel, so shared memory is normally the limiting factor.
func rxOccupancyBlocks(sharedPerSM, regsPerSM, threadsPerSM, blocksPerSM int) int {
	if sharedPerSM <= 0 || regsPerSM <= 0 || threadsPerSM <= 0 {
		return 1
	}
	if blocksPerSM <= 0 {
		blocksPerSM = 32
	}
	occ := sharedPerSM / rxSharedPerBlock
	if v := regsPerSM / (rxKernelRegs * rxBlockThreads); v < occ {
		occ = v
	}
	if v := threadsPerSM / rxBlockThreads; v < occ {
		occ = v
	}
	if blocksPerSM < occ {
		occ = blocksPerSM
	}
	if occ < 1 {
		occ = 1
	}
	return occ
}

// rxBatchForMem picks the RandomX batch size that fits next to the full
// dataset and a 480 MiB safety margin, capped by the number of threads the
// kernel can keep resident on the GPU. The batch is rounded down to a multiple
// of the 32-thread block so the worker's nonce reserve is filled completely.
func rxBatchForMem(freeMiB uint64, slotStride uint64, residentCap int) int {
	const marginMiB = 480
	if slotStride == 0 || freeMiB <= rxDatasetMiB+marginMiB {
		return 0
	}
	avail := (freeMiB - rxDatasetMiB - marginMiB) << 20
	maxThreads := int(avail / slotStride)
	if residentCap > 0 && maxThreads > residentCap {
		maxThreads = residentCap
	}
	if maxThreads > gpuBatchCount {
		maxThreads = gpuBatchCount
	}
	batch := maxThreads / rxBlockThreads * rxBlockThreads
	if batch > gpuBatchCount {
		batch = gpuBatchCount
	}
	return batch
}

// gpuRandomXBatch returns the nonce count per GPU batch for a RandomX
// variant, sized so its scratchpads fit next to the 2 GiB dataset and all
// threads stay resident.
func gpuRandomXBatch(algo string) int {
	if !gpuRandomXReadyOn.Load() {
		return 0
	}
	cfg, ok := rxConfigs[algo]
	if !ok {
		return 0
	}
	gpuMu.Lock()
	st := gpuState
	var freeMiB uint64
	residentCap := 0
	if st != nil {
		freeMiB = st.freeMiB
		residentCap = st.rxOccBlocks * st.smCount * rxBlockThreads
	}
	gpuMu.Unlock()
	if st == nil {
		return 0
	}
	slotStride := rxSlotStride(uint32(cfg.ScratchpadL3), uint32(cfg.ProgramSize))
	return rxBatchForMem(freeMiB, slotStride, residentCap)
}

// rxGPUSupported reports whether cfg matches the fixed options compiled into
// the RandomX CUDA kernel.
func rxGPUSupported(cfg randomx.VMConfig) bool {
	return cfg.JumpBits == 8 && cfg.JumpOffset == 8 &&
		cfg.StoreL3Condition == 14 && cfg.ProgramRoundMask == 0 &&
		cfg.ProgramSize == 256 &&
		!cfg.ProgramWidePrefetch && !cfg.ProgramAESMix
}

func (st *cudaState) loadRandomXModule() error {
	arch := fmt.Sprintf("%d%d", st.major, st.minor)
	var ptx []byte
	source := ""
	if os.Getenv("CPUMINER_CUDA_NO_NVRTC") == "" {
		for _, lib := range nvrtcLibraryCandidates() {
			p, logMsg, code := nvrtcCompile(lib, randomxSource, arch)
			if code == 0 && len(p) > 0 {
				ptx = p
				source = fmt.Sprintf("NVRTC %s compute_%s", filepath.Base(lib), arch)
				break
			}
			loggo.Debug("CUDA RandomX NVRTC %s compute_%s failed (code %d): %s", lib, arch, code, strings.TrimSpace(logMsg))
		}
	}
	if len(ptx) == 0 {
		ptx = randomxPTX
		source = "embedded PTX"
	}
	buf := append(append([]byte{}, ptx...), 0)
	var module unsafe.Pointer
	if code := int(C.cuda_module_load(unsafe.Pointer(&buf[0]), &module)); code != 0 {
		return fmt.Errorf("load RandomX CUDA module from %s: %v", source, cudaErr("cuModuleLoadDataEx", code))
	}
	cName := C.CString("randomx_hash")
	defer C.free(unsafe.Pointer(cName))
	var fn unsafe.Pointer
	if code := int(C.cuda_module_function(module, cName, &fn)); code != 0 {
		return fmt.Errorf("find kernel randomx_hash: %v", cudaErr("cuModuleGetFunction", code))
	}
	var occ C.int
	if code := int(C.cuda_occupancy(fn, rxBlockThreads, rxSharedPerBlock, &occ)); code == 0 && occ > 0 {
		st.rxOccBlocks = int(occ)
	}
	consts := rxBuildConsts()
	var ptr C.ulonglong
	if code := int(C.cuda_mem_alloc(&ptr, C.ulonglong(len(consts)))); code != 0 {
		return cudaErr("cuMemAlloc rx consts", code)
	}
	if code := int(C.cuda_memcpy_htod(ptr, unsafe.Pointer(&consts[0]), C.ulonglong(len(consts)))); code != 0 {
		C.cuda_mem_free(ptr)
		return cudaErr("cuMemcpyHtoD rx consts", code)
	}
	st.rxModule = module
	st.fnRX = fn
	st.rxSource = source
	st.rxConstsPtr = uint64(ptr)
	return nil
}

func (st *cudaState) freeRandomXDataset() {
	if st.rxDatasetPtr != 0 {
		C.cuda_mem_free(C.ulonglong(st.rxDatasetPtr))
		st.rxDatasetPtr = 0
	}
	if st.rxPin != nil {
		rxPool.release(st.rxPin)
		st.rxPin = nil
	}
	st.rxKey = ""
	st.rxDatasetBytes = 0
}

func (st *cudaState) ensureRandomXDataset(algo string, seed []byte) error {
	key := rxKey(algo, seed, false)
	if st.rxKey == key && st.rxDatasetPtr != 0 {
		return nil
	}
	st.freeRandomXDataset()
	// Release the shared scratchpad and any KawPow DAG so the 2 GiB dataset
	// fits in device memory.
	if st.cnScratch != 0 {
		C.cuda_mem_free(C.ulonglong(st.cnScratch))
		st.cnScratch = 0
		st.cnScratchCap = 0
	}
	st.freeEpoch()
	entry, data, err := rxPool.pinFull(algo, seed)
	if err != nil {
		return err
	}
	var ptr C.ulonglong
	if code := int(C.cuda_mem_alloc(&ptr, C.ulonglong(len(data)))); code != 0 {
		rxPool.release(entry)
		return cudaErr("cuMemAlloc rx dataset", code)
	}
	if code := int(C.cuda_memcpy_htod(ptr, unsafe.Pointer(&data[0]), C.ulonglong(len(data)))); code != 0 {
		C.cuda_mem_free(ptr)
		rxPool.release(entry)
		return cudaErr("cuMemcpyHtoD rx dataset", code)
	}
	st.rxPin = entry
	st.rxDatasetPtr = uint64(ptr)
	st.rxDatasetBytes = uint64(len(data))
	st.rxKey = key
	return nil
}

func (st *cudaState) randomxHashBatch(blob []byte, algo string, seed []byte, count int, nonceOffset int, out []byte) error {
	if len(blob) == 0 || len(blob) > 4096 {
		return fmt.Errorf("randomx blob length %d out of range", len(blob))
	}
	cfg, ok := rxConfigs[algo]
	if !ok {
		return fmt.Errorf("no RandomX CUDA kernel for %s", algo)
	}
	if !rxGPUSupported(cfg) {
		return fmt.Errorf("RandomX config for %s is not supported by the CUDA kernel", algo)
	}
	if len(seed) == 0 {
		return errors.New("randomx requires a seed")
	}
	slotStride := rxSlotStride(uint32(cfg.ScratchpadL3), uint32(cfg.ProgramSize))
	residentCap := st.rxOccBlocks * st.smCount * rxBlockThreads
	batch := rxBatchForMem(st.freeMiB, slotStride, residentCap)
	if count <= 0 || count > batch {
		return fmt.Errorf("randomx batch %d out of range (max %d)", count, batch)
	}
	if len(out) < count*32 {
		return fmt.Errorf("randomx output buffer %d < %d", len(out), count*32)
	}
	if st.fnRX == nil {
		if err := st.loadRandomXModule(); err != nil {
			return err
		}
	}
	if err := st.ensureRandomXDataset(algo, seed); err != nil {
		return err
	}
	if err := st.ensureScratch(uint64(count) * slotStride); err != nil {
		return err
	}
	if code := int(C.cuda_memcpy_htod(C.ulonglong(st.cnBlobPtr), unsafe.Pointer(&blob[0]), C.ulonglong(len(blob)))); code != 0 {
		return cudaErr("cuMemcpyHtoD rx blob", code)
	}
	nonceBase := uint32(0)
	cOff := -1
	if nonceOffset >= 0 {
		if nonceOffset+4 > len(blob) {
			return fmt.Errorf("randomx nonce offset %d out of blob %d", nonceOffset, len(blob))
		}
		nonceBase = binary.LittleEndian.Uint32(blob[nonceOffset:])
		cOff = nonceOffset
	}
	wow := 0
	if algo == "rx/wow" {
		wow = 1
	}
	const block = rxBlockThreads
	grid := (count + block - 1) / block
	if code := int(C.cuda_launch_randomx(st.fnRX, C.uint(grid), C.uint(block),
		C.uint(rxSharedPerBlock),
		C.ulonglong(st.cnBlobPtr), C.uint(len(blob)), C.int(cOff), C.uint(nonceBase),
		C.uint(count), C.ulonglong(st.rxDatasetPtr),
		C.uint(cfg.ScratchpadL1), C.uint(cfg.ScratchpadL2), C.uint(cfg.ScratchpadL3),
		C.uint(cfg.DatasetBaseSize), C.uint(cfg.DatasetExtraSize),
		C.uint(cfg.ProgramCount), C.uint(cfg.ProgramIterations), C.uint(cfg.ProgramSize),
		C.int(wow), C.ulonglong(st.rxConstsPtr), C.ulonglong(st.cnScratch),
		C.ulonglong(st.outBufPtr))); code != 0 {
		return cudaErr("cuLaunchKernel randomx_hash", code)
	}
	if code := int(C.cuda_ctx_sync()); code != 0 {
		return cudaErr("cuCtxSynchronize randomx_hash", code)
	}
	if code := int(C.cuda_memcpy_dtoh(unsafe.Pointer(&out[0]), C.ulonglong(st.outBufPtr), C.ulonglong(count*32))); code != 0 {
		return cudaErr("cuMemcpyDtoH rx out", code)
	}
	return nil
}

func gpuRandomXBatchHash(blob []byte, algo string, seed []byte, count int, nonceOffset int, out []byte) bool {
	if !gpuOn.Load() || !gpuRandomXReadyOn.Load() || len(seed) == 0 {
		return false
	}
	gpuMu.Lock()
	defer gpuMu.Unlock()
	st := gpuState
	if st == nil || st.rxFailed {
		return false
	}
	if err := st.randomxHashBatch(blob, algo, seed, count, nonceOffset, out); err != nil {
		st.rxFailed = true
		st.rxErr = err
		gpuRandomXReadyOn.Store(false)
		loggo.Warn("CUDA RandomX disabled: %v (falling back to CPU)", err)
		return false
	}
	return true
}

func nvrtcCompile(libPath string, src []byte, arch string) ([]byte, string, int) {
	cLib := C.CString(libPath)
	defer C.free(unsafe.Pointer(cLib))
	cSrc := C.CString(string(src))
	defer C.free(unsafe.Pointer(cSrc))
	cArch := C.CString(arch)
	defer C.free(unsafe.Pointer(cArch))
	var outPtx *C.char
	var outLen C.size_t
	logBuf := make([]byte, 4096)
	restorePath := func() {}
	if runtime.GOOS == "windows" {
		// NVRTC loads nvrtc-builtins64_*.dll by name, so its directory has to be
		// on PATH while it compiles.
		dir := filepath.Dir(libPath)
		oldPath := os.Getenv("PATH")
		_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+oldPath)
		restorePath = func() { _ = os.Setenv("PATH", oldPath) }
	}
	code := int(C.cuda_nvrtc_compile(cLib, cSrc, cArch, &outPtx, &outLen,
		(*C.char)(unsafe.Pointer(&logBuf[0])), C.size_t(len(logBuf))))
	restorePath()
	logMsg := C.GoString((*C.char)(unsafe.Pointer(&logBuf[0])))
	if code != 0 || outPtx == nil {
		return nil, logMsg, code
	}
	ptx := C.GoBytes(unsafe.Pointer(outPtx), C.int(outLen))
	C.free(unsafe.Pointer(outPtx))
	return ptx, logMsg, 0
}

func nvrtcLibraryCandidates() []string {
	if p := os.Getenv("CPUMINER_NVRTC"); p != "" {
		return []string{p}
	}
	var cands []string
	seen := make(map[string]bool)
	addDir := func(dir string) {
		if dir == "" {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			lower := strings.ToLower(e.Name())
			match := false
			if runtime.GOOS == "windows" {
				match = strings.HasPrefix(lower, "nvrtc64_") && strings.HasSuffix(lower, ".dll") && !strings.Contains(lower, ".alt.")
			} else {
				match = strings.HasPrefix(lower, "libnvrtc.so")
			}
			if !match {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if !seen[p] {
				seen[p] = true
				cands = append(cands, p)
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		addDir(filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		addDir(wd)
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		addDir(dir)
	}
	if runtime.GOOS == "windows" {
		addDir(filepath.Join(os.Getenv("SystemRoot"), "System32"))
		if cudaPath := os.Getenv("CUDA_PATH"); cudaPath != "" {
			addDir(filepath.Join(cudaPath, "bin"))
			addDir(filepath.Join(cudaPath, "bin", "x64"))
		}
		root := `C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA`
		if entries, err := os.ReadDir(root); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				addDir(filepath.Join(root, e.Name(), "bin"))
				addDir(filepath.Join(root, e.Name(), "bin", "x64"))
			}
		}
	} else {
		for _, dir := range []string{
			"/usr/local/cuda/lib64", "/usr/local/cuda/lib",
			"/usr/lib/x86_64-linux-gnu", "/usr/lib/aarch64-linux-gnu",
			"/usr/lib64", "/usr/lib",
		} {
			addDir(dir)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(cands)))
	return cands
}
