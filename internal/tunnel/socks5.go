package tunnel

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	socks5Version       = 0x05
	socks5AuthNone      = 0x00
	socks5AuthNoMethods = 0xFF
	socks5CmdConnect    = 0x01
	socks5AtypIPv4      = 0x01
	socks5AtypDomain    = 0x03
	socks5AtypIPv6      = 0x04

	socks5RepSuccess       = 0x00
	socks5RepGeneralFail   = 0x01
	socks5RepHostUnreach   = 0x04
	socks5RepRefused       = 0x05
	socks5RepCmdNotSupport = 0x07
)

func writeSocks5Reply(conn net.Conn, rep byte) {
	// VER REP RSV ATYP BND.ADDR BND.PORT；绑定地址固定为 0.0.0.0:0
	_ = binary.Write(conn, binary.BigEndian, []byte{
		socks5Version, rep, 0x00, socks5AtypIPv4,
		0, 0, 0, 0,
		0, 0,
	})
}

// serveSOCKS5 处理单个 SOCKS5 客户端连接，仅支持无认证 + CONNECT。
func serveSOCKS5(client net.Conn, dialer Dialer) {
	_ = client.SetDeadline(timeNowPlusHandshake())

	// 握手
	header := make([]byte, 2)
	if _, err := io.ReadFull(client, header); err != nil {
		return
	}
	if header[0] != socks5Version {
		return
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(client, methods); err != nil {
		return
	}
	supported := false
	for _, method := range methods {
		if method == socks5AuthNone {
			supported = true
			break
		}
	}
	if !supported {
		_ = binary.Write(client, binary.BigEndian, []byte{socks5Version, socks5AuthNoMethods})
		return
	}
	if _, err := client.Write([]byte{socks5Version, socks5AuthNone}); err != nil {
		return
	}

	// 请求
	request := make([]byte, 4)
	if _, err := io.ReadFull(client, request); err != nil {
		return
	}
	if request[0] != socks5Version {
		return
	}
	if request[1] != socks5CmdConnect {
		writeSocks5Reply(client, socks5RepCmdNotSupport)
		return
	}

	host, err := readSocks5Target(client, request[3])
	if err != nil {
		writeSocks5Reply(client, socks5RepGeneralFail)
		return
	}
	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(client, portBytes); err != nil {
		return
	}
	port := int(binary.BigEndian.Uint16(portBytes))
	if port == 0 {
		writeSocks5Reply(client, socks5RepGeneralFail)
		return
	}

	upstream, err := dialer.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		writeSocks5Reply(client, classifyDialError(err))
		return
	}
	defer upstream.Close()

	writeSocks5Reply(client, socks5RepSuccess)
	_ = client.SetDeadline(time.Time{})
	pipe(client, upstream)
}

func readSocks5Target(client net.Conn, atyp byte) (string, error) {
	switch atyp {
	case socks5AtypIPv4:
		addr := make([]byte, 4)
		if _, err := io.ReadFull(client, addr); err != nil {
			return "", err
		}
		return net.IP(addr).String(), nil
	case socks5AtypIPv6:
		addr := make([]byte, 16)
		if _, err := io.ReadFull(client, addr); err != nil {
			return "", err
		}
		return net.IP(addr).String(), nil
	case socks5AtypDomain:
		length := make([]byte, 1)
		if _, err := io.ReadFull(client, length); err != nil {
			return "", err
		}
		domain := make([]byte, int(length[0]))
		if _, err := io.ReadFull(client, domain); err != nil {
			return "", err
		}
		if len(domain) == 0 {
			return "", fmt.Errorf("域名为空")
		}
		return string(domain), nil
	default:
		return "", fmt.Errorf("不支持的地址类型: %d", atyp)
	}
}

func classifyDialError(err error) byte {
	message := err.Error()
	switch {
	case containsAny(message, "refused", "拒绝"):
		return socks5RepRefused
	case containsAny(message, "no such host", "unreachable", "不可达", "找不到"):
		return socks5RepHostUnreach
	default:
		return socks5RepGeneralFail
	}
}

func containsAny(text string, patterns ...string) bool {
	for _, pattern := range patterns {
		if strings.Contains(text, pattern) {
			return true
		}
	}
	return false
}

// timeNowPlusHandshake 给握手阶段一个有限时限，避免半开连接长期占用。
func timeNowPlusHandshake() time.Time {
	return time.Now().Add(30 * time.Second)
}
