package main

import (
	"strings"

	"github.com/esrrhs/go-cpuminer/hash"
)

const (
	INVALID        = iota
	CN_0           // "cn/0"             CryptoNight (original).
	CN_1           // "cn/1"             CryptoNight variant 1 also known as Monero7 and CryptoNightV7.
	CN_2           // "cn/2"             CryptoNight variant 2.
	CN_R           // "cn/r"             CryptoNightR (Monero's variant 4).
	CN_FAST        // "cn/fast"          CryptoNight variant 1 with half iterations.
	CN_HALF        // "cn/half"          CryptoNight variant 2 with half iterations (Masari/Torque).
	CN_XAO         // "cn/xao"           CryptoNight variant 0 (modified Alloy only).
	CN_RTO         // "cn/rto"           CryptoNight variant 1 (modified Arto only).
	CN_RWZ         // "cn/rwz"           CryptoNight variant 2 with 3/4 iterations and reversed shuffle operation (Graft).
	CN_ZLS         // "cn/zls"           CryptoNight variant 2 with 3/4 iterations (Zelerius).
	CN_DOUBLE      // "cn/double"        CryptoNight variant 2 with double iterations (X-CASH).
	CN_LITE_0      // "cn-lite/0"        CryptoNight-Lite variant 0.
	CN_LITE_1      // "cn-lite/1"        CryptoNight-Lite variant 1.
	CN_HEAVY_0     // "cn-heavy/0"       CryptoNight-Heavy (4 MB).
	CN_HEAVY_TUBE  // "cn-heavy/tube"    CryptoNight-Heavy (modified TUBE only).
	CN_HEAVY_XHV   // "cn-heavy/xhv"     CryptoNight-Heavy (modified Haven Protocol only).
	CN_PICO_0      // "cn-pico"          CryptoNight-Pico
	CN_PICO_TLO    // "cn-pico/tlo"      CryptoNight-Pico (TLO)
	CN_CCX         // "cn/ccx"           Conceal (CCX)
	CN_GPU         // "cn/gpu"           CryptoNight-GPU (Conceal, Ryo)
	CN_UPX2        // "cn/upx2"          uPlexa (UPX2)
	CN_DARK        // "cn/gr-dark"          GhostRider dark
	CN_DARK_LITE   // "cn/gr-dark-lite"     GhostRider dark-lite
	CN_FAST_GR     // "cn/gr-fast"          GhostRider fast
	CN_LITE_GR     // "cn/gr-lite"          GhostRider lite
	CN_TURTLE      // "cn/gr-turtle"        GhostRider turtle
	CN_TURTLE_LITE // "cn/gr-turtle-lite"   GhostRider turtle-lite
	RX_0           // "rx/0"             RandomX (reference configuration).
	RX_WOW         // "rx/wow"           RandomWOW (Wownero).
	RX_ARQ         // "rx/arq"           RandomARQ (Arqma).
	RX_SFX         // "rx/sfx"           RandomSFX (Safex Cash).
	RX_KEVA        // "rx/keva"          RandomKEVA (Keva).
	AR2_CHUKWA     // "argon2/chukwa"    Argon2id (Chukwa).
	AR2_CHUKWA_V2  // "argon2/chukwav2"  Argon2id (Chukwa v2).
	AR2_WRKZ       // "argon2/wrkz"      Argon2id (WRKZ)
	ASTROBWT_DERO  // "astrobwt"         AstroBWT (Dero)
	YESPOWER       // "yespower"         yespower 1.0, N=2048, r=32
	YESPOWER_CRY   // "yespower-cryply"  yespower 0.5, N=4096, r=16 (Cryply)
	YESPOWER_JAG   // "yespower-jagar"   yespower 0.5, N=4096, r=24 (Jagaricoin)
	YESPOWER_WAVI  // "yespower-wavi"    yespower 0.5, N=4096, r=32 (WaviBanana)
	YESPOWER_BSTY  // "yespower-bsty"    yespower 0.5, N=2048, r=8 (input as personalization)
	YESPOWER_SUGAR // "yespower-sugar"  yespower 1.0, N=2048, r=32 (Sugarchain)
	YESPOWER_TIDE  // "yespower-tide"   yespower 1.0, N=2048, r=8 (Tidecoin)
	YESPOWER_R16   // "yespower-r16"    yespower 1.0, N=4096, r=16 (Yenten)
	YESCRYPT       // "yescrypt"        yescrypt 0.5, N=2048, r=8 (no client key)
	YESCRYPT_R8    // "yescryptr8"      yescrypt 0.5, N=2048, r=8, "Client Key"
	YESCRYPT_R16   // "yescryptr16"     yescrypt 0.5, N=4096, r=16, "Client Key"
	YESCRYPT_R32   // "yescryptr32"     yescrypt 0.5, N=4096, r=32, "WaviBanana"
	GR             // "gr"              GhostRider (Raptoreum)
	KAWPOW_RVN     // "kawpow/rvn"       KawPow (RVN)
	VERUSHASH      // "verushash"        VerusHash 2.2 (Verus, VRSC)
	MAX
)

const (
	UNKNOWN = iota
	CN
	CN_LITE
	CN_HEAVY
	CN_PICO
	RANDOM_X
	ARGON2
	ASTROBWT
	YESPOWER_FAMILY
	GHOSTRIDER
	KAWPOW
	VERUS_HASH
)

type AlgoName struct {
	name      string
	shortName string
	id        int
}

var algorithm_names = []AlgoName{
	{"cryptonight/0", "cn/0", CN_0},
	{"cryptonight", "cn", CN_0},
	{"cryptonight/1", "cn/1", CN_1},
	{"cryptonight-monerov7", "", CN_1},
	{"cryptonight_v7", "", CN_1},
	{"cryptonight/2", "cn/2", CN_2},
	{"cryptonight-monerov8", "", CN_2},
	{"cryptonight_v8", "", CN_2},
	{"cryptonight/r", "cn/r", CN_R},
	{"cryptonight_r", "", CN_R},
	{"cn/fast", "cn/fast", CN_FAST},
	{"cryptonight/fast", "cn/fast", CN_FAST},
	{"cryptonight/msr", "cn/msr", CN_FAST},
	{"cryptonight/half", "cn/half", CN_HALF},
	{"cryptonight/xao", "cn/xao", CN_XAO},
	{"cryptonight_alloy", "", CN_XAO},
	{"cryptonight/rto", "cn/rto", CN_RTO},
	{"cryptonight/rwz", "cn/rwz", CN_RWZ},
	{"cryptonight/zls", "cn/zls", CN_ZLS},
	{"cryptonight/double", "cn/double", CN_DOUBLE},
	{"cryptonight-lite/0", "cn-lite/0", CN_LITE_0},
	{"cryptonight-lite/1", "cn-lite/1", CN_LITE_1},
	{"cryptonight-lite", "cn-lite", CN_LITE_1},
	{"cryptonight-light", "cn-light", CN_LITE_1},
	{"cryptonight_lite", "", CN_LITE_1},
	{"cryptonight-aeonv7", "", CN_LITE_1},
	{"cryptonight_lite_v7", "", CN_LITE_1},
	{"cryptonight-heavy/0", "cn-heavy/0", CN_HEAVY_0},
	{"cryptonight-heavy", "cn-heavy", CN_HEAVY_0},
	{"cryptonight_heavy", "", CN_HEAVY_0},
	{"cryptonight-heavy/xhv", "cn-heavy/xhv", CN_HEAVY_XHV},
	{"cryptonight_haven", "", CN_HEAVY_XHV},
	{"cryptonight-heavy/tube", "cn-heavy/tube", CN_HEAVY_TUBE},
	{"cryptonight-bittube2", "", CN_HEAVY_TUBE},
	{"cryptonight-pico", "cn-pico", CN_PICO_0},
	{"cryptonight-pico/trtl", "cn-pico/trtl", CN_PICO_0},
	{"cryptonight-turtle", "cn-trtl", CN_PICO_0},
	{"cryptonight-ultralite", "cn-ultralite", CN_PICO_0},
	{"cryptonight_turtle", "cn_turtle", CN_PICO_0},
	{"cryptonight-pico/tlo", "cn-pico/tlo", CN_PICO_TLO},
	{"cryptonight/ultra", "cn/ultra", CN_PICO_TLO},
	{"cryptonight-talleo", "cn-talleo", CN_PICO_TLO},
	{"cryptonight_talleo", "cn_talleo", CN_PICO_TLO},
	{"randomx/0", "rx/0", RX_0},
	{"randomx/test", "rx/test", RX_0},
	{"RandomX", "rx", RX_0},
	{"randomx/wow", "rx/wow", RX_WOW},
	{"RandomWOW", "", RX_WOW},
	{"randomx/arq", "rx/arq", RX_ARQ},
	{"RandomARQ", "", RX_ARQ},
	{"randomx/sfx", "rx/sfx", RX_SFX},
	{"RandomSFX", "", RX_SFX},
	{"randomx/keva", "rx/keva", RX_KEVA},
	{"RandomKEVA", "", RX_KEVA},
	{"argon2/chukwa", "", AR2_CHUKWA},
	{"chukwa", "", AR2_CHUKWA},
	{"argon2/chukwav2", "", AR2_CHUKWA_V2},
	{"chukwav2", "", AR2_CHUKWA_V2},
	{"argon2/wrkz", "", AR2_WRKZ},
	{"astrobwt", "", ASTROBWT_DERO},
	{"astrobwt/dero", "", ASTROBWT_DERO},
	{"yespower", "", YESPOWER},
	{"yespower-cryply", "yespower-cry", YESPOWER_CRY},
	{"yespower-jagar", "yespower-jagar", YESPOWER_JAG},
	{"yespower-wavi", "yespower-wavi", YESPOWER_WAVI},
	{"yespower-bsty", "yespower-bsty", YESPOWER_BSTY},
	{"yespower-sugar", "yespower-sugar", YESPOWER_SUGAR},
	{"yespower-tide", "yespower-tide", YESPOWER_TIDE},
	{"yespower-r16", "yespower-r16", YESPOWER_R16},
	{"yescrypt", "", YESCRYPT},
	{"yescryptr8", "", YESCRYPT_R8},
	{"yescrypt/r8", "", YESCRYPT_R8},
	{"yescryptr16", "", YESCRYPT_R16},
	{"yescrypt/r16", "", YESCRYPT_R16},
	{"yescryptr32", "", YESCRYPT_R32},
	{"yescrypt/r32", "", YESCRYPT_R32},
	{"yescryptr8g", "", YESPOWER_BSTY},
	{"gr", "gr", GR},
	{"ghostrider", "gr", GR},
	{"kawpow", "", KAWPOW_RVN},
	{"kawpow/rvn", "", KAWPOW_RVN},
	{"verushash", "verus", VERUSHASH},
	{"verus", "verus", VERUSHASH},
	{"vrsc", "", VERUSHASH},
	{"verushash2.2", "", VERUSHASH},
	{"cryptonight/ccx", "cn/ccx", CN_CCX},
	{"cryptonight/conceal", "cn/conceal", CN_CCX},
	{"cn/gpu", "cn/gpu", CN_GPU},
	{"cryptonight-gpu", "", CN_GPU},
	{"cn/upx2", "cn/upx2", CN_UPX2},
	{"cn/gr-dark", "cn/gr-dark", CN_DARK},
	{"cn/gr-dark-lite", "cn/gr-dark-lite", CN_DARK_LITE},
	{"cn/gr-fast", "cn/gr-fast", CN_FAST_GR},
	{"cn/gr-lite", "cn/gr-lite", CN_LITE_GR},
	{"cn/gr-turtle", "cn/gr-turtle", CN_TURTLE},
	{"cn/gr-turtle-lite", "cn/gr-turtle-lite", CN_TURTLE_LITE},
	{"cryptonight/upx2", "", CN_UPX2},
	{"cn-extremelite/upx2", "", CN_UPX2},
	{"cryptonight-upx/2", "", CN_UPX2},
}

type Algorithm struct {
	id int
}

func NewAlgorithm(algo string) *Algorithm {
	for _, item := range algorithm_names {
		if strings.EqualFold(algo, item.name) || (item.shortName != "" && strings.EqualFold(algo, item.shortName)) {
			return &Algorithm{item.id}
		}
	}
	return &Algorithm{INVALID}
}

func (a *Algorithm) family() int {
	switch a.id {
	case CN_0, CN_1, CN_2, CN_R, CN_FAST, CN_HALF, CN_XAO, CN_RTO, CN_RWZ, CN_ZLS, CN_DOUBLE, CN_CCX, CN_GPU, CN_UPX2:
		return CN
	case CN_LITE_0, CN_LITE_1:
		return CN_LITE
	case CN_HEAVY_0, CN_HEAVY_TUBE, CN_HEAVY_XHV:
		return CN_HEAVY
	case CN_PICO_0, CN_PICO_TLO:
		return CN_PICO
	case RX_0, RX_WOW, RX_ARQ, RX_SFX, RX_KEVA:
		return RANDOM_X
	case AR2_CHUKWA, AR2_CHUKWA_V2, AR2_WRKZ:
		return ARGON2
	case ASTROBWT_DERO:
		return ASTROBWT
	case YESPOWER, YESPOWER_CRY, YESPOWER_JAG, YESPOWER_WAVI, YESPOWER_BSTY, YESPOWER_SUGAR, YESPOWER_TIDE, YESPOWER_R16:
		return YESPOWER_FAMILY
	case YESCRYPT, YESCRYPT_R8, YESCRYPT_R16, YESCRYPT_R32:
		return YESPOWER_FAMILY
	case GR:
		return GHOSTRIDER
	case KAWPOW_RVN:
		return KAWPOW
	case VERUSHASH:
		return VERUS_HASH
	default:
		return UNKNOWN
	}
}

// diffFactor is the divisor these pools apply to the share difficulty. The
// yescrypt/yespower coins define their proof of work target with a 2^16 factor,
// so pools send a difficulty 65536 times the usual Bitcoin value. cpuminer-opt
// does the same division (opt_target_factor in its yescrypt and yespower
// gates), and a live yescryptr16 job from fnnc.pool-pay.com sends exactly
// 2000/65536 for a 2000-hash share.
func (a *Algorithm) diffFactor() float64 {
	if a.family() == YESPOWER_FAMILY {
		return 65536
	}
	return 1
}

func (a *Algorithm) name() string {
	for _, item := range algorithm_names {
		if item.id == a.id {
			return item.name
		}
	}
	return "invalid"
}

func (a *Algorithm) shortName() string {
	for _, item := range algorithm_names {
		if item.id == a.id {
			return item.shortName
		}
	}
	return "invalid"
}

func (a *Algorithm) hashName() string {
	switch a.id {
	case CN_0:
		return "cn/0"
	case CN_1:
		return "cn/1"
	case CN_2:
		return "cn/2"
	case CN_R:
		return "cn/r"
	case CN_FAST:
		return "cn/fast"
	case CN_HALF:
		return "cn/half"
	case CN_XAO:
		return "cn/xao"
	case CN_RTO:
		return "cn/rto"
	case CN_RWZ:
		return "cn/rwz"
	case CN_ZLS:
		return "cn/zls"
	case CN_DOUBLE:
		return "cn/double"
	case CN_LITE_0:
		return "cn-lite/0"
	case CN_LITE_1:
		return "cn-lite/1"
	case CN_HEAVY_0:
		return "cn-heavy/0"
	case CN_HEAVY_TUBE:
		return "cn-heavy/tube"
	case CN_HEAVY_XHV:
		return "cn-heavy/xhv"
	case CN_PICO_0:
		return "cn-pico"
	case CN_PICO_TLO:
		return "cn-pico/tlo"
	case CN_CCX:
		return "cn/ccx"
	case CN_GPU:
		return "cn/gpu"
	case CN_UPX2:
		return "cn/upx2"
	case CN_DARK:
		return "cn/gr-dark"
	case CN_DARK_LITE:
		return "cn/gr-dark-lite"
	case CN_FAST_GR:
		return "cn/gr-fast"
	case CN_LITE_GR:
		return "cn/gr-lite"
	case CN_TURTLE:
		return "cn/gr-turtle"
	case CN_TURTLE_LITE:
		return "cn/gr-turtle-lite"
	case RX_0:
		return "rx/0"
	case RX_WOW:
		return "rx/wow"
	case RX_ARQ:
		return "rx/arq"
	case RX_SFX:
		return "rx/sfx"
	case RX_KEVA:
		return "rx/keva"
	case AR2_CHUKWA:
		return "argon2/chukwa"
	case AR2_CHUKWA_V2:
		return "argon2/chukwav2"
	case AR2_WRKZ:
		return "argon2/wrkz"
	case ASTROBWT_DERO:
		return "astrobwt"
	case YESPOWER:
		return "yespower"
	case YESPOWER_CRY:
		return "yespower-cryply"
	case YESPOWER_JAG:
		return "yespower-jagar"
	case YESPOWER_WAVI:
		return "yespower-wavi"
	case YESPOWER_BSTY:
		return "yespower-bsty"
	case YESPOWER_SUGAR:
		return "yespower-sugar"
	case YESPOWER_TIDE:
		return "yespower-tide"
	case YESPOWER_R16:
		return "yespower-r16"
	case YESCRYPT:
		return "yescrypt"
	case YESCRYPT_R8:
		return "yescryptr8"
	case YESCRYPT_R16:
		return "yescryptr16"
	case YESCRYPT_R32:
		return "yescryptr32"
	case GR:
		return "gr"
	case KAWPOW_RVN:
		return "kawpow/rvn"
	case VERUSHASH:
		return "verushash"
	default:
		return ""
	}
}

func (a *Algorithm) supportAlgoName() string {
	name := a.hashName()
	if name == "" || !hash.Supported(name) {
		return ""
	}
	return name
}
