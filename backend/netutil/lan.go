package netutil

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
)

// LANAddress 描述一个可用于访问本机服务的局域网地址。
type LANAddress struct {
	Interface string `json:"interface"`
	IP        string `json:"ip"`
	URL       string `json:"url"`
	Private   bool   `json:"private"`
	score     int
}

var virtualHints = []string{
	"vethernet", "vmware", "virtualbox", "hyper-v", "hyperv", "docker",
	"wsl", "tailscale", "zerotier", "loopback", "bluetooth", "vpn",
	"tap-", "tun", "npcap", "meta",
}

var physicalHints = []string{
	"wlan", "wi-fi", "wifi", "ethernet", "以太网", "无线", "本地连接",
}

// Addresses 枚举本机可用于局域网访问的 IPv4 地址，并按「真实网卡优先」排序。
func Addresses(port string) []LANAddress {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []LANAddress{}
	}

	items := make([]LANAddress, 0, 8)
	seen := make(map[string]struct{}, 8)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch value := addr.(type) {
			case *net.IPNet:
				ip = value.IP
			case *net.IPAddr:
				ip = value.IP
			default:
				continue
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil {
				continue
			}
			key := ip4.String()
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			items = append(items, LANAddress{
				Interface: iface.Name,
				IP:        key,
				URL:       "http://" + net.JoinHostPort(key, port),
				Private:   ip4.IsPrivate(),
				score:     rank(iface.Name, ip4),
			})
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].score != items[j].score {
			return items[i].score > items[j].score
		}
		return items[i].IP < items[j].IP
	})
	return items
}

// rank 给地址打分：真实网卡优先，其次 192.168 / 10 网段。
func rank(name string, ip net.IP) int {
	lower := strings.ToLower(name)
	score := 0

	for _, hint := range virtualHints {
		if strings.Contains(lower, hint) {
			score -= 100
			break
		}
	}
	for _, hint := range physicalHints {
		if strings.Contains(lower, hint) {
			score += 50
			break
		}
	}
	if ip4 := ip.To4(); ip4 != nil {
		switch {
		case ip4[0] == 192 && ip4[1] == 168:
			score += 20
		case ip4[0] == 10:
			score += 15
		case ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31:
			score += 5
		}
	}
	return score
}

// PrimaryURL 返回首选的局域网访问地址。
func PrimaryURL(port string) string {
	items := Addresses(port)
	if len(items) > 0 {
		return items[0].URL
	}
	return fmt.Sprintf("http://127.0.0.1:%s", port)
}

// IsPort 判断字符串是否为合法端口。
func IsPort(value string) bool {
	port, err := strconv.Atoi(value)
	if err != nil {
		return false
	}
	return port > 0 && port < 65536
}
