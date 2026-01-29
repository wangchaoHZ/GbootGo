package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

const (
	ServerPort = 5000
	BufferSize = 256
	AckMsg     = "ACK"
	CrcOkMsg   = "CRC_OK"
)

func main() {
	// 获取命令行参数
	args := os.Args

	// 参数校验：必须是 程序名 + IP + 文件路径 (共3个参数)
	if len(args) != 3 {
		printUsage(args[0])
		return
	}

	targetIP := args[1]
	firmwarePath := args[2]

	// 1. 简单的 IP 格式校验
	if net.ParseIP(targetIP) == nil {
		fmt.Printf("[错误] 无效的 IP 地址: %s\n", targetIP)
		return
	}

	// 2. 检查并读取固件文件
	fmt.Printf("正在读取固件文件: %s\n", firmwarePath)
	firmwareData, err := os.ReadFile(firmwarePath)
	if err != nil {
		fmt.Printf("[错误] 读取文件失败: %v\n", err)
		return
	}

	// 3. 计算 CRC32
	fmt.Println("正在计算 CRC32...")
	checkSum := crc32.ChecksumIEEE(firmwareData)
	fmt.Printf("目标 IP: %s\n固件大小: %d bytes\nCRC32: 0x%08X\n", targetIP, len(firmwareData), checkSum)

	// 4. 执行发送逻辑
	targetAddr := fmt.Sprintf("%s:%d", targetIP, ServerPort)
	err = sendFirmware(targetAddr, firmwareData, checkSum)
	if err != nil {
		fmt.Printf("\n[失败] 升级过程中止: %v\n", err)
		os.Exit(1) // 返回非零状态码，方便脚本判断
	} else {
		fmt.Println("\n[成功] 固件升级完成！")
	}
}

// 打印使用说明
func printUsage(programName string) {
	exeName := filepath.Base(programName)
	fmt.Printf("用法错误。\n")
	fmt.Printf("格式: %s <目标IP> <固件文件路径>\n", exeName)
	fmt.Printf("示例: %s 192.168.1.50 firmware.bin\n", exeName)
}

// --- 以下核心发送逻辑保持不变 ---

func sendFirmware(address string, data []byte, crcVal uint32) error {
	fmt.Printf("正在连接设备: %s ...\n", address)

	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		return fmt.Errorf("无法连接到服务器: %w", err)
	}
	defer conn.Close()

	fileSize := len(data)

	// 1. 发送文件大小 (BigEndian)
	err = binary.Write(conn, binary.BigEndian, int32(fileSize))
	if err != nil {
		return fmt.Errorf("发送文件大小失败: %w", err)
	}

	// 2. 分块发送并等待 ACK
	totalSent := 0
	buffer := make([]byte, len(AckMsg))

	for i := 0; i < fileSize; i += BufferSize {
		chunkSize := BufferSize
		if fileSize-i < BufferSize {
			chunkSize = fileSize - i
		}

		_, err = conn.Write(data[i : i+chunkSize])
		if err != nil {
			return fmt.Errorf("发送数据块失败: %w", err)
		}

		_, err = io.ReadFull(conn, buffer)
		if err != nil {
			return fmt.Errorf("读取 ACK 失败: %w", err)
		}

		if string(buffer) != AckMsg {
			return fmt.Errorf("ACK 校验错误，收到: %s", string(buffer))
		}

		totalSent += chunkSize
		printProgress(totalSent, fileSize)
	}
	fmt.Println()

	// 3. 发送 CRC32
	fmt.Println("正在发送 CRC32 校验码...")
	err = binary.Write(conn, binary.BigEndian, uint32(crcVal))
	if err != nil {
		return fmt.Errorf("发送 CRC32 失败: %w", err)
	}

	// 4. 等待 CRC_OK
	respBuffer := make([]byte, len(CrcOkMsg))
	_, err = io.ReadFull(conn, respBuffer)
	if err != nil {
		return fmt.Errorf("读取最终响应失败: %w", err)
	}

	if string(respBuffer) == CrcOkMsg {
		return nil
	} else {
		return fmt.Errorf("设备返回 CRC 校验失败: %s", string(respBuffer))
	}
}

func printProgress(current, total int) {
	percent := float64(current) / float64(total) * 100
	fmt.Printf("\r传输进度: %.2f%% (%d/%d)", percent, current, total)
}
