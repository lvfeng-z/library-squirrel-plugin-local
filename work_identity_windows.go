//go:build windows

// 本地作品身份计算的 Windows 实现：经已打开文件句柄 GetFinalPathNameByHandleW
// 解析实际路径（FILE_NAME_NORMALIZED + VOLUME_NAME_GUID）——本地卷以卷 GUID 形态
// 返回、网络路径以 UNC 形态返回；盘符形态的返回或句柄解析失败时按盘符类型降级
// 裁决（GetDriveTypeW + WNetGetUniversalNameW 完成映射盘到 UNC 的转换）。转换与
// 权限错误一律报告（错误链含源路径，见 resolveLocalWorkID 的包装），不生成盘符/
// 哈希备用 ID（技术方案1）。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// GetFinalPathNameByHandleW 的 dwFlags 取值：规范化文件名 + 卷以 GUID 形态返回。
const (
	workIdentityFileNameNormalized = 0x00 // FILE_NAME_NORMALIZED
	workIdentityVolumeNameGUID     = 0x01 // VOLUME_NAME_GUID
)

// GetDriveTypeW 返回值（本实现关心的三态；其余本地类型同样给不出卷身份）。
const (
	workIdentityDriveUnknown   = 0 // DRIVE_UNKNOWN：盘符类型未知
	workIdentityDriveNoRootDir = 1 // DRIVE_NO_ROOT_DIR：根目录不存在
	workIdentityDriveRemote    = 4 // DRIVE_REMOTE：网络映射盘
)

// WNetGetUniversalNameW 的 InfoLevel：UNIVERSAL_NAME_INFO_LEVEL。
const workIdentityUniversalNameInfoLevel = 1

// ERROR_MORE_DATA：WNet 缓冲不足的返回码。
const workIdentityErrorMoreData = 234

var (
	procGetFinalPathNameByHandle = syscall.NewLazyDLL("kernel32.dll").NewProc("GetFinalPathNameByHandleW")
	procGetDriveType             = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW")
	procWNetGetUniversalName     = syscall.NewLazyDLL("mpr.dll").NewProc("WNetGetUniversalNameW")
)

// localWorkIdentityFields Windows 本地身份解析的字段面：来源类型与身份字段
// （卷来源=卷 GUID＋卷内实际路径；网络来源=规范化远程路径）。本地作品 ID 与
// 实际身份比较键共用本解析，保证两键同源。
//  1. 打开源文件取句柄，GetFinalPathNameByHandleW 解析实际路径——卷 GUID 形态
//     （\\?\Volume{GUID}\卷内路径）→ 卷来源；UNC 形态 → 网络来源；
//  2. 盘符形态返回（映射盘等异常形态）或句柄解析失败：按盘符类型降级裁决——
//     网络映射盘经 WNetGetUniversalNameW 转换为 UNC 后与显式 UNC 共用规范化
//     规则，其余类型收敛为「无法识别」；
//  3. 失败路径一律报错（上层包装携带源路径），不产生盘符/哈希备用形态。
func localWorkIdentityFields(fullPath string) (origin string, fields []string, err error) {
	f, err := os.Open(fullPath)
	if err != nil {
		return "", nil, fmt.Errorf("打开源文件失败: %w", err)
	}
	defer f.Close()
	final, finalErr := finalPathByHandle(f.Fd())
	if finalErr == nil {
		if guid, inVolume, ok := splitVolumeGUIDPath(final); ok {
			return workIdentityOriginVolume, []string{guid, inVolume}, nil
		}
		if unc, ok := normalizeUNCPath(final); ok {
			return workIdentityOriginUNC, []string{unc}, nil
		}
		// 盘符形态返回（映射盘等异常形态）：以解析路径降级裁决
		return identityFieldsFromDriveLetterPath(final)
	}
	// 句柄解析失败：以源路径降级裁决——网络映射盘转 UNC；本地卷 GUID 查询失败
	// 在此收敛为「无法识别」，不用盘符造备用形态
	return identityFieldsFromDriveLetterPath(fullPath)
}

// localWorkIdentityOf Windows 本地作品身份（身份字段面的摘要出口）。
func localWorkIdentityOf(fullPath string) (string, error) {
	origin, fields, err := localWorkIdentityFields(fullPath)
	if err != nil {
		return "", err
	}
	return workIdentityDigest(origin, fields...), nil
}

// identityFieldsFromDriveLetterPath 盘符路径的身份字段裁决：DRIVE_REMOTE →
// WNetGetUniversalNameW 转换为 UNC（与显式 UNC 共用规范化规则）；其余盘符类型
// （含未知/无根目录）=卷身份无法识别，报错携带原因（上层包装补源路径）。
func identityFieldsFromDriveLetterPath(path string) (origin string, fields []string, err error) {
	dt := driveTypeOfPath(path)
	if dt == workIdentityDriveRemote {
		unc, err := universalNameOfPath(path)
		if err != nil {
			return "", nil, fmt.Errorf("映射网络路径转换为 UNC 失败: %w", err)
		}
		canon, ok := normalizeUNCPath(unc)
		if !ok {
			return "", nil, fmt.Errorf("映射网络路径转换结果非 UNC 形态: %q", unc)
		}
		return workIdentityOriginUNC, []string{canon}, nil
	}
	return "", nil, fmt.Errorf("源路径盘符类型 %d（非网络映射盘），卷 GUID 身份不可用", dt)
}

// finalPathByHandle GetFinalPathNameByHandleW：句柄 → 实际路径（规范化文件名、
// 卷以 GUID 形态）。缓冲不足按返回的所需长度（含终止 NUL）扩容重试；查询失败
// 返回错误（错误码见 %v）。
func finalPathByHandle(handle uintptr) (string, error) {
	buf := make([]uint16, 512)
	for {
		n, _, callErr := procGetFinalPathNameByHandle.Call(
			handle,
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(workIdentityVolumeNameGUID|workIdentityFileNameNormalized),
		)
		if n == 0 {
			return "", fmt.Errorf("GetFinalPathNameByHandleW 失败: %v", callErr)
		}
		if int(n) < len(buf) {
			return syscall.UTF16ToString(buf[:n]), nil // 成功时 n 不含终止 NUL
		}
		buf = make([]uint16, n) // 重试：返回值=所需长度（含 NUL）
	}
}

// driveTypeOfPath GetDriveTypeW：路径根目录的盘类型。
func driveTypeOfPath(path string) uint32 {
	vol := filepath.VolumeName(path)
	if vol == "" {
		return workIdentityDriveNoRootDir
	}
	ptr, err := syscall.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return workIdentityDriveUnknown
	}
	r1, _, _ := procGetDriveType.Call(uintptr(unsafe.Pointer(ptr)))
	return uint32(r1)
}

// universalNameInfo UNIVERSAL_NAME_INFO：远程名指针（指向调用缓冲区内的
// NUL 结尾 UTF-16 串）。
type universalNameInfo struct {
	UniversalName uintptr
}

// universalNameOfPath WNetGetUniversalNameW：映射盘路径 → UNC 远程路径
// （\\server\share\rest）。缓冲不足按返回的所需大小扩容重试；转换失败（未连接/
// 无网络/权限不足等）返回错误。
func universalNameOfPath(path string) (string, error) {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 512)
	for {
		size := uint32(len(buf))
		r1, _, callErr := procWNetGetUniversalName.Call(
			uintptr(unsafe.Pointer(ptr)),
			workIdentityUniversalNameInfoLevel,
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&size)),
		)
		if r1 == 0 {
			if errno, _ := callErr.(syscall.Errno); errno == workIdentityErrorMoreData {
				// 按返回的所需大小保守扩容（无论口径为字符或字节，均不小于所需）
				buf = make([]uint16, max(int(size), len(buf)*2))
				continue
			}
			return "", fmt.Errorf("WNetGetUniversalNameW 失败: %v", callErr)
		}
		info := (*universalNameInfo)(unsafe.Pointer(&buf[0]))
		base := uintptr(unsafe.Pointer(&buf[0]))
		elem := unsafe.Sizeof(buf[0])
		if info.UniversalName < base || info.UniversalName >= base+uintptr(len(buf))*elem {
			return "", fmt.Errorf("WNetGetUniversalNameW 远程名指针越界")
		}
		start := int((info.UniversalName - base) / elem)
		return syscall.UTF16ToString(buf[start:]), nil
	}
}
